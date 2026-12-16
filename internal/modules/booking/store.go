package booking

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Booking of one intro call. Only business contact details, no patient data.
type Booking struct {
	ID        string    `json:"id"`
	Host      string    `json:"host"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	Name      string    `json:"name"`
	Practice  string    `json:"practice"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone,omitempty"`
	Note      string    `json:"note,omitempty"`
	Lang      string    `json:"lang"`                // language of the website (and e-mails)
	CallLang  string    `json:"call_lang,omitempty"` // language of the call
	CreatedAt time.Time `json:"created_at"`
}

// ErrSlotTaken means somebody else booked the slot first.
var ErrSlotTaken = errors.New("slot already booked")

// Store keeps bookings in memory and in a JSON-lines file (rewritten
// atomically), so the service survives restarts. One instance only.
type Store struct {
	mu       sync.Mutex
	path     string
	bookings []Booking
}

// OpenStore loads the file (a missing file is an empty store).
func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	f, err := os.Open(path) //nolint:gosec // path comes from the operator's configuration
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var b Booking
		if err := json.Unmarshal(sc.Bytes(), &b); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if b.Host == "" {
			b.Host = defaultHost // written before there were several hosts
		}
		s.bookings = append(s.bookings, b)
	}
	return s, sc.Err()
}

// defaultHost owns bookings stored before hosts existed.
const defaultHost = "hanna"

// Taken returns the start times (unix seconds) of the host's booked slots.
func (s *Store) Taken(host string) map[int64]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[int64]bool{}
	for _, b := range s.bookings {
		if b.Host == host {
			out[b.Start.Unix()] = true
		}
	}
	return out
}

// Add stores b unless its slot is taken. It sets ID and CreatedAt.
func (s *Store) Add(b Booking, now time.Time) (Booking, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.bookings {
		if x.Host == b.Host && x.Start.Equal(b.Start) {
			return Booking{}, ErrSlotTaken
		}
	}
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		return Booking{}, err
	}
	b.ID, b.CreatedAt = hex.EncodeToString(id), now.UTC()
	next := append(append([]Booking(nil), s.bookings...), b)
	if err := s.write(next); err != nil {
		return Booking{}, err
	}
	s.bookings = next
	return b, nil
}

// Purge deletes bookings whose slot ended more than retention ago.
func (s *Store) Purge(now time.Time, retention time.Duration) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keep := s.bookings[:0:0]
	for _, b := range s.bookings {
		if now.Sub(b.End) <= retention {
			keep = append(keep, b)
		}
	}
	removed := len(s.bookings) - len(keep)
	if removed == 0 {
		return 0, nil
	}
	if err := s.write(keep); err != nil {
		return 0, err
	}
	s.bookings = keep
	return removed, nil
}

// write replaces the file atomically (temp file + fsync + rename).
func (s *Store) write(all []Booking) error {
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".bookings-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after a successful rename
	w := bufio.NewWriter(tmp)
	enc := json.NewEncoder(w)
	for _, b := range all {
		if err := enc.Encode(b); err != nil {
			tmp.Close() //nolint:errcheck,gosec // already failing
			return err
		}
	}
	if err := w.Flush(); err != nil {
		tmp.Close() //nolint:errcheck,gosec // already failing
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close() //nolint:errcheck,gosec // already failing
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close() //nolint:errcheck,gosec // already failing
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
