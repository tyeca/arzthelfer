package tasks

import (
	"time"

	"github.com/tyeca/arzthelfer/internal/modules/scenarios"
)

// Task statuses.
const (
	StatusPending    = "pending"
	StatusQueued     = "queued"
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
	StatusFailed     = "failed"
	StatusCancelled  = "cancelled"
)

// Decision is what happens to a task after an attempt ended.
type Decision struct {
	Status        string        // next task status
	RetryIn       time.Duration // for StatusPending: pause before the next attempt
	NeedsStaff    bool
	StaffReason   string
	RevokeConsent bool // the patient asked not to be called again
}

// Decide applies the call rules to the outcome of attempt number attempts
// (1-based) of a task that allows maxAttempts.
//
//   - A conversation with a clear result ends the task. Anything the practice
//     has to act on (new appointment, callback, questions, wrong number,
//     language barrier) is handed to the staff queue (needs_staff).
//   - Not reached (no answer, busy, voicemail, dropped, technical error) is
//     retried after the scenario's pause until maxAttempts; then the staff
//     queue takes over ("unreachable").
//   - "Please don't call me again" revokes the consent: no further calls.
func Decide(outcome string, attempts, maxAttempts int, s scenarios.Settings, permanentFailure bool) Decision {
	done := func(staffReason string) Decision {
		return Decision{Status: StatusCompleted, NeedsStaff: staffReason != "", StaffReason: staffReason}
	}
	switch outcome {
	case scenarios.OutcomeConfirmed, scenarios.OutcomeMessageDelivered:
		return done("")
	case scenarios.OutcomeCannotAttend, scenarios.OutcomeRescheduleRequested, scenarios.OutcomeCallbackRequested,
		scenarios.OutcomeNeedsStaff, scenarios.OutcomeWrongPerson, scenarios.OutcomeLanguageBarrier, scenarios.OutcomeOther:
		return done(outcome)
	case scenarios.OutcomeDoNotCall:
		d := done("do_not_call")
		d.RevokeConsent = true
		return d
	case scenarios.OutcomeNoConsent, scenarios.OutcomeNumberNotAllowed, scenarios.OutcomeScenarioInactive:
		return Decision{Status: StatusFailed, NeedsStaff: true, StaffReason: outcome}
	}
	// Not reached.
	if permanentFailure {
		return Decision{Status: StatusFailed, NeedsStaff: true, StaffReason: "dial_failed"}
	}
	if attempts >= maxAttempts {
		return Decision{Status: StatusFailed, NeedsStaff: true, StaffReason: "unreachable"}
	}
	return Decision{Status: StatusPending, RetryIn: s.RetryDelay(attempts)}
}
