// Package calls implements the appointment-reminder call flow:
// create call (Twilio) -> SIP to OpenAI -> accept with scenario -> sideband
// collects a structured outcome -> result stored as JSON line.
package calls

import "time"

type Status string

const (
	StatusQueued     Status = "queued" // created, Twilio call requested
	StatusRinging    Status = "ringing"
	StatusInProgress Status = "in_progress" // AI is talking
	StatusDone       Status = "done"
	StatusFailed     Status = "failed"
)

// Outcome values the AI may report (see scenario tool schema) plus system values.
const (
	OutcomeConfirmed           = "confirmed"
	OutcomeCannotAttend        = "cannot_attend"
	OutcomeRescheduleRequested = "reschedule_requested"
	OutcomeCallbackRequested   = "callback_requested"
	OutcomeNeedsStaff          = "needs_staff"
	OutcomeWrongPerson         = "wrong_person"
	OutcomeVoicemail           = "voicemail"
	OutcomeOther               = "other"

	// Set by the system, never by the AI.
	OutcomeNoAnswer = "no_answer"
	OutcomeBusy     = "busy"
	OutcomeFailed   = "failed"
	OutcomeNoResult = "no_result" // call ended before the AI reported an outcome
)

var aiOutcomes = []string{
	OutcomeConfirmed, OutcomeCannotAttend, OutcomeRescheduleRequested,
	OutcomeCallbackRequested, OutcomeNeedsStaff, OutcomeWrongPerson,
	OutcomeVoicemail, OutcomeOther,
}

// Request is what the practice (for now: the operator via curl) submits.
type Request struct {
	To            string    `json:"to"`             // E.164, must be +49...
	PatientName   string    `json:"patient_name"`   // e.g. "Max Mustermann"
	PracticeName  string    `json:"practice_name"`  // e.g. "Arztpraxis Müller"
	AppointmentAt time.Time `json:"appointment_at"` // RFC 3339
}

type Result struct {
	Outcome         string `json:"outcome"`
	PatientVerified bool   `json:"patient_verified"`
	CallbackWish    string `json:"callback_wish,omitempty"`
	Summary         string `json:"summary,omitempty"` // short German note for staff
}

type TranscriptLine struct {
	Role string    `json:"role"` // "assistant" | "patient"
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

type Call struct {
	ID            string           `json:"id"`
	Request       Request          `json:"request"`
	Status        Status           `json:"status"`
	TwilioCallSID string           `json:"twilio_call_sid,omitempty"`
	OpenAICallID  string           `json:"openai_call_id,omitempty"`
	Result        *Result          `json:"result,omitempty"`
	Transcript    []TranscriptLine `json:"transcript,omitempty"`
	Error         string           `json:"error,omitempty"`
	CreatedAt     time.Time        `json:"created_at"`
	AnsweredAt    *time.Time       `json:"answered_at,omitempty"`
	EndedAt       *time.Time       `json:"ended_at,omitempty"`
}
