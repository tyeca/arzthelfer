package booking

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"

	"github.com/tyeca/arzthelfer/internal/platform/httpserver"
)

// Service serves the booking API under /booking.
type Service struct {
	cfg    Config
	store  *Store
	mailer Mailer // nil: mail disabled
	log    *slog.Logger
	now    func() time.Time
	wg     sync.WaitGroup
}

// NewService wires the parts together.
func NewService(cfg Config, store *Store, mailer Mailer, log *slog.Logger) *Service {
	return &Service{cfg: cfg, store: store, mailer: mailer, log: log, now: time.Now}
}

// Routes mounts GET /booking/slots and POST /booking/bookings.
func (s *Service) Routes(r chi.Router) {
	key := func(r *http.Request) (string, error) { return httpserver.ClientIP(r), nil }
	tooMany := httprate.WithLimitHandler(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too_many_requests"})
	})
	r.With(httprate.LimitBy(120, time.Minute, key, tooMany)).Get("/booking/slots", s.handleSlots)
	r.With(httprate.LimitBy(10, time.Hour, key, tooMany)).Post("/booking/bookings", s.handleBook)
}

// Wait blocks until queued e-mails are sent or ctx ends (graceful shutdown).
func (s *Service) Wait(ctx context.Context) {
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// Purge removes old bookings (call daily).
func (s *Service) Purge() {
	n, err := s.store.Purge(s.now(), s.cfg.Retention)
	if err != nil {
		s.log.Error("booking purge", "err", err)
	} else if n > 0 {
		s.log.Info("booking purge", "removed", n)
	}
}

type slotsResponse struct {
	Host        string              `json:"host"`
	Timezone    string              `json:"timezone"`
	SlotMinutes int                 `json:"slot_minutes"`
	Month       string              `json:"month"`
	First       string              `json:"first"` // first and last bookable day (for month navigation)
	Last        string              `json:"last"`
	Days        map[string][]string `json:"days"`
}

func (s *Service) handleSlots(w http.ResponseWriter, r *http.Request) {
	host, ok := s.cfg.Host(r.URL.Query().Get("host"))
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_host"})
		return
	}
	now := s.now().In(s.cfg.Location)
	month := r.URL.Query().Get("month")
	if month == "" {
		month = now.Format("2006-01")
	}
	m, err := time.ParseInLocation("2006-01", month, s.cfg.Location)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_month"})
		return
	}
	resp := slotsResponse{
		Host:        host.ID,
		Timezone:    s.cfg.Location.String(),
		SlotMinutes: int(s.cfg.SlotLength / time.Minute),
		Month:       m.Format("2006-01"),
		First:       now.Add(s.cfg.MinNotice).Format(time.DateOnly),
		Last:        now.Add(s.cfg.Horizon).Format(time.DateOnly),
		Days:        map[string][]string{},
	}
	taken := s.store.Taken(host.ID)
	for d := m; d.Month() == m.Month(); d = d.AddDate(0, 0, 1) {
		for _, t := range s.cfg.Slots(d, now, taken) {
			k := d.Format(time.DateOnly)
			resp.Days[k] = append(resp.Days[k], t.Format("15:04"))
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, resp)
}

type bookRequest struct {
	Host     string `json:"host"`      // host id; "" = first host
	CallLang string `json:"call_lang"` // language of the call, one of the host's; "" = host's first
	Start    string `json:"start"`     // local time "2026-12-17T09:00"
	Name     string `json:"name"`
	Practice string `json:"practice"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Note     string `json:"note"`
	Lang     string `json:"lang"`
	Privacy  bool   `json:"privacy"`
	Website  string `json:"website"` // honeypot: real people leave it empty
}

func (s *Service) allowedOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	for _, a := range s.cfg.SiteOrigins {
		if o == a {
			return true
		}
	}
	return false
}

func (s *Service) handleBook(w http.ResponseWriter, r *http.Request) {
	if !s.allowedOrigin(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "json_required"})
		return
	}
	var req bookRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	now := s.now()
	b, fields := s.validate(req, now)
	if len(fields) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid", "fields": fields})
		return
	}
	if req.Website != "" {
		// Bot: pretend success, store nothing.
		s.log.Info("booking honeypot hit", "ip", httpserver.ClientIP(r))
		writeJSON(w, http.StatusCreated, map[string]string{"start": b.Start.In(s.cfg.Location).Format("2006-01-02T15:04")})
		return
	}
	b, err := s.store.Add(b, now)
	if errors.Is(err, ErrSlotTaken) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "slot_taken"})
		return
	}
	if err != nil {
		s.log.Error("booking store", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	s.log.Info("booking created", "id", b.ID, "start", b.Start.Format(time.RFC3339))
	s.notify(b)
	writeJSON(w, http.StatusCreated, map[string]string{
		"id":    b.ID,
		"start": b.Start.In(s.cfg.Location).Format("2006-01-02T15:04"),
		"when":  When(b, s.cfg.Location),
	})
}

func (s *Service) validate(req bookRequest, now time.Time) (Booking, []string) {
	var bad []string
	clean := func(v string, maxLen int, field string, required bool) string {
		v = strings.TrimSpace(v)
		if (required && v == "") || utf8.RuneCountInString(v) > maxLen || !utf8.ValidString(v) {
			bad = append(bad, field)
		}
		return v
	}
	host, ok := s.cfg.Host(req.Host)
	if !ok {
		bad = append(bad, "host")
	}
	b := Booking{
		Host:     host.ID,
		Name:     noCRLF(clean(req.Name, 100, "name", true)),
		Practice: noCRLF(clean(req.Practice, 150, "practice", true)),
		Phone:    noCRLF(clean(req.Phone, 40, "phone", false)),
		Note:     clean(req.Note, 1000, "note", false),
		Lang:     "de",
	}
	if req.Lang == "en" {
		b.Lang = "en"
	}
	if ok {
		b.CallLang = host.Langs[0]
		if req.CallLang != "" {
			if !slices.Contains(host.Langs, req.CallLang) {
				bad = append(bad, "call_lang")
			}
			b.CallLang = req.CallLang
		}
	}
	if a, err := mail.ParseAddress(strings.TrimSpace(req.Email)); err != nil || a.Name != "" || len(a.Address) > 254 {
		bad = append(bad, "email")
	} else {
		b.Email = a.Address
	}
	if !req.Privacy {
		bad = append(bad, "privacy")
	}
	t, err := time.ParseInLocation("2006-01-02T15:04", req.Start, s.cfg.Location)
	if err != nil || !s.cfg.IsSlot(t, now) {
		bad = append(bad, "start")
	} else {
		b.Start, b.End = t.UTC(), t.Add(s.cfg.SlotLength).UTC()
	}
	return b, bad
}

// notify sends both e-mails in the background, so the page answers at once.
func (s *Service) notify(b Booking) {
	if s.mailer == nil {
		s.log.Warn("booking: SMTP not configured, no e-mails sent", "id", b.ID)
		return
	}
	now := s.now()
	host, _ := s.cfg.Host(b.Host)
	gs, gb, gsum, gdesc := guestMail(b, host, s.cfg.Location)
	hs, hb, hsum, hdesc := hostMail(b, s.cfg.Location)
	msgs := []Message{
		{To: b.Email, ToName: b.Name, ReplyTo: host.Email, Subject: gs, Body: gb, ICS: ICS(b, gsum, gdesc, host.Email, now)},
		{To: host.Email, ToName: host.Name, ReplyTo: b.Email, Subject: hs, Body: hb, ICS: ICS(b, hsum, hdesc, host.Email, now)},
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for i, m := range msgs {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			err := s.mailer.Send(ctx, m)
			cancel()
			if err != nil {
				// No addresses in the log: the id is enough to look the booking up.
				s.log.Error("booking mail failed", "id", b.ID, "to", []string{"guest", "host"}[i], "err", err)
			}
		}
	}()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
