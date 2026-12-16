package scenarios

// Scenario kinds.
const (
	KindReminder     = "reminder"     // Terminerinnerung
	KindConfirmation = "confirmation" // Terminbestätigung
	KindCancellation = "cancellation" // Terminabsage durch die Praxis
	KindCallback     = "callback"     // Rückrufbitte der Praxis
	KindMessage      = "message"      // kurze persönliche Nachricht
)

// Kinds lists all scenario kinds.
var Kinds = []string{KindReminder, KindConfirmation, KindCancellation, KindCallback, KindMessage}

// Outcomes the assistant may report in a call.
const (
	OutcomeConfirmed           = "confirmed"
	OutcomeCannotAttend        = "cannot_attend"
	OutcomeRescheduleRequested = "reschedule_requested"
	OutcomeCallbackRequested   = "callback_requested"
	OutcomeNeedsStaff          = "needs_staff"
	OutcomeWrongPerson         = "wrong_person"
	OutcomeVoicemail           = "voicemail"
	OutcomeLanguageBarrier     = "language_barrier" // callee does not understand German
	OutcomeDoNotCall           = "do_not_call"      // callee asks not to be called again
	OutcomeMessageDelivered    = "message_delivered"
	OutcomeOther               = "other"
)

// Outcomes set by the system, never by the assistant.
const (
	OutcomeNoAnswer           = "no_answer"
	OutcomeBusy               = "busy"
	OutcomeFailed             = "failed"
	OutcomeNoResult           = "no_result" // call ended before the assistant reported an outcome
	OutcomeNoConsent          = "no_consent"
	OutcomeNumberNotAllowed   = "number_not_allowed"
	OutcomeConsentRevoked     = "consent_revoked"
	OutcomeScenarioInactive   = "scenario_inactive"
	OutcomeMaxAttemptsReached = "max_attempts_reached"
)

var common = []string{OutcomeNeedsStaff, OutcomeWrongPerson, OutcomeVoicemail, OutcomeLanguageBarrier, OutcomeDoNotCall, OutcomeOther}

// AllowedOutcomes returns the outcomes the assistant may report for a kind.
func AllowedOutcomes(kind string) []string {
	var own []string
	switch kind {
	case KindReminder, KindConfirmation:
		own = []string{OutcomeConfirmed, OutcomeCannotAttend, OutcomeRescheduleRequested, OutcomeCallbackRequested}
	case KindCancellation:
		own = []string{OutcomeConfirmed, OutcomeRescheduleRequested, OutcomeCallbackRequested}
	case KindCallback:
		own = []string{OutcomeCallbackRequested, OutcomeConfirmed}
	case KindMessage:
		own = []string{OutcomeMessageDelivered}
	}
	return append(own, common...)
}
