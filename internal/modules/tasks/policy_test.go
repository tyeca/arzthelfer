package tasks

import (
	"testing"
	"time"

	"github.com/tyeca/arzthelfer/internal/modules/scenarios"
)

func TestDecide(t *testing.T) {
	s := scenarios.Settings{RetryMinutes: []int{30, 120}}
	cases := []struct {
		outcome   string
		attempts  int
		permanent bool
		want      Decision
	}{
		{"confirmed", 1, false, Decision{Status: StatusCompleted}},
		{"message_delivered", 1, false, Decision{Status: StatusCompleted}},
		{"reschedule_requested", 1, false, Decision{Status: StatusCompleted, NeedsStaff: true, StaffReason: "reschedule_requested"}},
		{"language_barrier", 1, false, Decision{Status: StatusCompleted, NeedsStaff: true, StaffReason: "language_barrier"}},
		{"wrong_person", 1, false, Decision{Status: StatusCompleted, NeedsStaff: true, StaffReason: "wrong_person"}},
		{"do_not_call", 1, false, Decision{Status: StatusCompleted, NeedsStaff: true, StaffReason: "do_not_call", RevokeConsent: true}},
		{"no_answer", 1, false, Decision{Status: StatusPending, RetryIn: 30 * time.Minute}},
		{"voicemail", 2, false, Decision{Status: StatusPending, RetryIn: 120 * time.Minute}},
		{"busy", 3, false, Decision{Status: StatusFailed, NeedsStaff: true, StaffReason: "unreachable"}},
		{"failed", 1, true, Decision{Status: StatusFailed, NeedsStaff: true, StaffReason: "dial_failed"}},
		{"no_consent", 0, false, Decision{Status: StatusFailed, NeedsStaff: true, StaffReason: "no_consent"}},
		{"max_attempts_reached", 3, false, Decision{Status: StatusFailed, NeedsStaff: true, StaffReason: "unreachable"}},
	}
	for _, c := range cases {
		if got := Decide(c.outcome, c.attempts, 3, s, c.permanent); got != c.want {
			t.Errorf("%s (attempt %d): got %+v, want %+v", c.outcome, c.attempts, got, c.want)
		}
	}
}

func TestRetryDelayRepeatsLast(t *testing.T) {
	s := scenarios.Settings{RetryMinutes: []int{10, 20}}
	if d := s.RetryDelay(5); d != 20*time.Minute {
		t.Fatalf("got %v", d)
	}
	if d := (scenarios.Settings{}).RetryDelay(1); d != 30*time.Minute {
		t.Fatalf("default: got %v", d)
	}
}
