package calls

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Store keeps calls in memory and appends finished calls to a JSON Lines file.
// Prototype only: replaced by PostgreSQL in phase 3.
type Store struct {
	mu      sync.Mutex
	calls   map[string]*Call
	results string
}

func NewStore(resultsFile string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(resultsFile), 0o750); err != nil {
		return nil, err
	}
	return &Store{calls: map[string]*Call{}, results: resultsFile}, nil
}

func (s *Store) Put(c *Call) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls[c.ID] = c
}

// Get returns a copy of the call.
func (s *Store) Get(id string) (Call, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.calls[id]
	if !ok {
		return Call{}, false
	}
	cp := *c
	cp.Transcript = append([]TranscriptLine(nil), c.Transcript...)
	return cp, true
}

// Update runs fn under the lock. It returns false if the call is unknown.
func (s *Store) Update(id string, fn func(c *Call)) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.calls[id]
	if ok {
		fn(c)
	}
	return ok
}

// AppendResult writes the call as one JSON line to the results file.
func (s *Store) AppendResult(c Call) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(s.results, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}
