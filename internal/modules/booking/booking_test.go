package booking

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tyeca/arzthelfer/internal/platform/env"
)

func testConfig(t *testing.T) Config {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	return Config{
		Location:     loc,
		Weekdays:     map[time.Weekday]bool{1: true, 2: true, 3: true, 4: true, 5: true},
		DayStart:     9 * time.Hour,
		DayEnd:       17 * time.Hour,
		SlotLength:   30 * time.Minute,
		MinNotice:    12 * time.Hour,
		Horizon:      30 * 24 * time.Hour,
		BlockedDates: map[string]bool{"2026-12-22": true},
		Holidays:     true,
		Retention:    30 * 24 * time.Hour,
		DataFile:     filepath.Join(t.TempDir(), "bookings.jsonl"),
		SiteOrigins:  []string{"https://arzthelfer.com"},
		Hosts: []Host{
			{ID: "hanna", Name: "Hanna Bergen", Email: "hanna@arzthelfer.com", Langs: []string{"de"}},
			{ID: "alex", Name: "Alex Muster", Email: "alex@arzthelfer.com", Langs: []string{"ru", "en"}},
		},
	}
}

func day(c Config, s string) time.Time {
	t, _ := time.ParseInLocation(time.DateOnly, s, c.Location)
	return t
}

func TestSlots(t *testing.T) {
	c := testConfig(t)
	now := time.Date(2026, 12, 16, 22, 0, 0, 0, c.Location) // Wednesday evening
	if got := len(c.Slots(day(c, "2026-12-17"), now, nil)); got != 14 {
		t.Fatalf("thursday: %d slots, want 14 (10:00 after 12h notice ... 16:30)", got)
	}
	for _, d := range []string{"2026-12-19", "2026-12-20", "2026-12-22", "2026-12-25", "2026-12-16", "2027-02-01"} {
		if s := c.Slots(day(c, d), now, nil); len(s) != 0 {
			t.Errorf("%s: want no slots (weekend/blocked/holiday/past/beyond horizon), got %v", d, s)
		}
	}
	taken := map[int64]bool{time.Date(2026, 12, 18, 9, 0, 0, 0, c.Location).Unix(): true}
	s := c.Slots(day(c, "2026-12-18"), now, taken)
	if s[0].Format("15:04") != "09:30" {
		t.Errorf("taken slot still offered: %v", s[0])
	}
	if !c.IsSlot(time.Date(2026, 12, 18, 9, 0, 0, 0, c.Location), now) || c.IsSlot(time.Date(2026, 12, 18, 9, 10, 0, 0, c.Location), now) {
		t.Error("IsSlot")
	}
}

func TestGermanHoliday(t *testing.T) {
	loc := time.UTC
	for _, d := range []string{"2027-03-26", "2027-03-29", "2027-05-06", "2027-05-17", "2027-10-03", "2026-04-06"} {
		x, _ := time.ParseInLocation(time.DateOnly, d, loc)
		if !GermanHoliday(x) {
			t.Errorf("%s should be a holiday", d)
		}
	}
	x, _ := time.ParseInLocation(time.DateOnly, "2027-03-30", loc)
	if GermanHoliday(x) {
		t.Error("2027-03-30 is no holiday")
	}
}

func TestStoreNoDoubleBookingAndPurge(t *testing.T) {
	c := testConfig(t)
	st, err := OpenStore(c.DataFile)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := st.Add(Booking{Host: "hanna", Start: start, End: start.Add(30 * time.Minute), Name: "x"}, start); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d bookings for one slot", ok)
	}
	again, err := OpenStore(c.DataFile)
	if err != nil || len(again.Taken("hanna")) != 1 || len(again.Taken("alex")) != 0 {
		t.Fatalf("reload: %v %v", again.Taken("hanna"), err)
	}
	if _, err := again.Add(Booking{Host: "alex", Start: start, End: start.Add(30 * time.Minute)}, start); err != nil {
		t.Fatalf("other host, same time: %v", err)
	}
	if n, _ := again.Purge(start.Add(31*24*time.Hour), c.Retention); n != 2 {
		t.Fatalf("purge removed %d", n)
	}
}

type fakeMailer struct {
	mu   sync.Mutex
	msgs []Message
}

func (f *fakeMailer) Send(_ context.Context, m Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, m)
	return nil
}

func TestHTTP(t *testing.T) {
	c := testConfig(t)
	st, _ := OpenStore(c.DataFile)
	fm := &fakeMailer{}
	svc := NewService(c, st, fm, slog.New(slog.NewTextHandler(io.Discard, nil)))
	svc.now = func() time.Time { return time.Date(2026, 12, 16, 22, 0, 0, 0, c.Location) }
	r := chi.NewRouter()
	svc.Routes(r)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/booking/slots?month=2026-12", nil))
	var sr slotsResponse
	if err := json.NewDecoder(rec.Body).Decode(&sr); err != nil || rec.Code != 200 {
		t.Fatalf("slots: %d %v", rec.Code, err)
	}
	if len(sr.Days["2026-12-17"]) != 14 || sr.Days["2026-12-19"] != nil || sr.First != "2026-12-17" {
		t.Fatalf("slots: %+v", sr)
	}

	post := func(origin string, body map[string]any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/booking/bookings", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	good := map[string]any{"start": "2026-12-17T10:00", "name": "Dr. Anna Test", "practice": "Praxis Test", "email": "anna@example.com", "lang": "de", "privacy": true}

	if rec := post("https://evil.example", good); rec.Code != http.StatusForbidden {
		t.Fatalf("foreign origin: %d", rec.Code)
	}
	bad := map[string]any{"start": "2026-12-17T10:10", "name": "", "practice": "P", "email": "nope", "privacy": false}
	rec = post("https://arzthelfer.com", bad)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"start"`) || !strings.Contains(rec.Body.String(), `"privacy"`) {
		t.Fatalf("validation: %d %s", rec.Code, rec.Body)
	}
	if rec := post("https://arzthelfer.com", good); rec.Code != http.StatusCreated {
		t.Fatalf("book: %d %s", rec.Code, rec.Body)
	}
	if rec := post("https://arzthelfer.com", good); rec.Code != http.StatusConflict {
		t.Fatalf("double booking: %d", rec.Code)
	}
	svc.Wait(context.Background())
	if len(fm.msgs) != 2 || fm.msgs[0].To != "anna@example.com" || fm.msgs[1].To != "hanna@arzthelfer.com" || fm.msgs[1].ReplyTo != "anna@example.com" || !strings.Contains(fm.msgs[0].Body, "Donnerstag, 17. Dezember 2026, 10:00–10:30 Uhr") || !strings.Contains(fm.msgs[0].Body, "Hanna Bergen, auf Deutsch") {
		t.Fatalf("mails: %+v", fm.msgs)
	}

	// Second host: the same time is free, Russian call, mail goes to that host.
	alex := map[string]any{"host": "alex", "call_lang": "ru", "start": "2026-12-17T10:00", "name": "Dr. Boris", "practice": "Praxis B", "email": "b@example.com", "lang": "en", "privacy": true}
	if rec := post("https://arzthelfer.com", alex); rec.Code != http.StatusCreated {
		t.Fatalf("second host: %d %s", rec.Code, rec.Body)
	}
	svc.Wait(context.Background())
	if fm.msgs[3].To != "alex@arzthelfer.com" || !strings.Contains(fm.msgs[2].Body, "Alex Muster, in Russian") {
		t.Fatalf("second host mails: %+v", fm.msgs[2:])
	}
	alex["call_lang"], alex["start"] = "de", "2026-12-17T11:00"
	if rec := post("https://arzthelfer.com", alex); rec.Code != 400 || !strings.Contains(rec.Body.String(), "call_lang") {
		t.Fatalf("language the host does not speak: %d %s", rec.Code, rec.Body)
	}
	alex["host"] = "nobody"
	if rec := post("https://arzthelfer.com", alex); rec.Code != 400 {
		t.Fatalf("unknown host: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/booking/slots?month=2026-12&host=alex", nil))
	if !strings.Contains(rec.Body.String(), `"host":"alex"`) || strings.Contains(rec.Body.String(), `"10:00"`) && !strings.Contains(rec.Body.String(), `"2026-12-17":["10:30"`) {
		t.Fatalf("alex slots: %s", rec.Body)
	}
}

func TestParseHosts(t *testing.T) {
	t.Setenv("BOOKING_HOSTS", "hanna=Hanna Bergen|hanna@arzthelfer.com|de; alex=Alex Muster|alex@arzthelfer.com|ru,en")
	r := &env.Reader{}
	hosts := parseHosts(r)
	if r.Err() != nil || len(hosts) != 2 || hosts[1].ID != "alex" || len(hosts[1].Langs) != 2 {
		t.Fatalf("%+v %v", hosts, r.Err())
	}
	t.Setenv("BOOKING_HOSTS", "Bad Id=x|nope|de")
	r = &env.Reader{}
	parseHosts(r)
	if r.Err() == nil {
		t.Fatal("bad spec accepted")
	}
}

func TestMessageHeadersAndICS(t *testing.T) {
	from, _ := mail.ParseAddress("Arzthelfer AI <kontakt@arzthelfer.com>")
	raw, err := buildMessage(from, Message{To: "a@example.com", ToName: "Evil\r\nBcc: x@example.com", Subject: "Hi\nBcc: y@example.com", Body: "b", ICS: "BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "\r\nBcc:") {
		t.Fatal("header injection")
	}
	b := Booking{ID: "abc", Start: time.Now(), End: time.Now().Add(30 * time.Minute)}
	ics := ICS(b, "Gespräch; mit, Komma", strings.Repeat("ä", 80), "k@arzthelfer.com", time.Now())
	for _, l := range strings.Split(ics, "\r\n") {
		if len(l) > 75 {
			t.Fatalf("line longer than 75 octets: %q", l)
		}
	}
	if !strings.Contains(ics, `Gespräch\; mit\, Komma`) {
		t.Fatal("ics escaping")
	}
}
