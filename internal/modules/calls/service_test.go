package calls

import (
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/tyeca/arzthelfer/internal/config"
)

func testService(t *testing.T) *Service {
	t.Helper()
	loc, _ := time.LoadLocation("Europe/Berlin")
	store, err := NewStore(filepath.Join(t.TempDir(), "calls.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		OpenAIProjectID: "proj_abc",
		OpenAISIPHost:   "sip-eu.api.openai.com",
		TwilioSIPEdge:   "frankfurt",
		AllowedNumbers:  []string{"+491701234567"},
		CallHourFrom:    8,
		CallHourTo:      20,
		Location:        loc,
	}
	return NewService(cfg, store, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestValidate(t *testing.T) {
	s := testService(t)
	noon := time.Date(2026, 12, 15, 12, 0, 0, 0, s.cfg.Location)
	ok := Request{To: "+491701234567", PatientName: "Max", PracticeName: "Praxis", AppointmentAt: noon.Add(24 * time.Hour)}

	if err := s.validate(ok, noon); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
	msg := Request{To: "+491701234567", Scenario: ScenarioMessage, PatientName: "Hanna", Message: "Hallo"}
	if err := s.validate(msg, noon); err != nil {
		t.Fatalf("valid message request rejected: %v", err)
	}
	cases := map[string]struct {
		mut  func(r *Request)
		now  time.Time
		want error
	}{
		"austria":      {func(r *Request) { r.To = "+43123456789" }, noon, ErrNotGerman},
		"national 0":   {func(r *Request) { r.To = "01701234567" }, noon, ErrNotGerman},
		"not allowed":  {func(r *Request) { r.To = "+491709999999" }, noon, ErrNotAllowed},
		"no name":      {func(r *Request) { r.PatientName = " " }, noon, ErrInvalidRequest},
		"night":        {func(r *Request) {}, noon.Add(10 * time.Hour), ErrOutsideHours},
		"bad scenario": {func(r *Request) { r.Scenario = "x" }, noon, ErrInvalidRequest},
		"msg no text":  {func(r *Request) { r.Scenario = ScenarioMessage }, noon, ErrInvalidRequest},
	}
	for name, tc := range cases {
		r := ok
		tc.mut(&r)
		if err := s.validate(r, tc.now); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
	}
}

func TestSIPURI(t *testing.T) {
	s := testService(t)
	if got, want := s.sipURI("ref1"), "sip:proj_abc@sip-eu.api.openai.com;transport=tls;edge=frankfurt?X-Call-Ref=ref1"; got != want {
		t.Fatalf("got %s", got)
	}
	s.cfg.TwilioSIPSecure = true
	s.cfg.TwilioSIPEdge = ""
	if got, want := s.sipURI("ref1"), "sip:proj_abc@sip-eu.api.openai.com;transport=tls;secure=true?X-Call-Ref=ref1"; got != want {
		t.Fatalf("got %s", got)
	}
}

func TestFinishKeepsAIOutcome(t *testing.T) {
	s := testService(t)
	s.store.Put(&Call{ID: "c1", Status: StatusInProgress, Result: &Result{Outcome: OutcomeConfirmed}})
	s.finish("c1", StatusDone, &Result{Outcome: OutcomeNoResult}, "")
	s.finish("c1", StatusFailed, &Result{Outcome: OutcomeFailed}, "late")

	c, _ := s.store.Get("c1")
	if c.Result.Outcome != OutcomeConfirmed || c.Status != StatusDone || c.Error != "" {
		t.Fatalf("unexpected final state: %+v", c)
	}
}

func TestParseResponseDone(t *testing.T) {
	d := parseResponseDone([]byte(`{"response":{"status":"completed","output":[{"type":"function_call"}]}}`))
	if !d.hasToolCall || d.status != "completed" {
		t.Fatalf("got %+v", d)
	}
	d = parseResponseDone([]byte(`{"response":{"status":"cancelled","output":[{"type":"message"}]}}`))
	if d.hasToolCall || d.status != "cancelled" {
		t.Fatalf("got %+v", d)
	}
}

func TestNoNewCallsAfterShutdown(t *testing.T) {
	s := testService(t)
	if err := s.Shutdown(t.Context()); err != nil {
		t.Fatalf("shutdown with no active calls: %v", err)
	}
	if _, err := s.Start(t.Context(), Request{To: "+491701234567"}); !errors.Is(err, ErrShuttingDown) {
		t.Fatalf("Start after Shutdown: got %v, want ErrShuttingDown", err)
	}
}
