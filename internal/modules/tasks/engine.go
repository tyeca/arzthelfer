package tasks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tyeca/arzthelfer/internal/modules/auth"
	"github.com/tyeca/arzthelfer/internal/modules/patients"
	"github.com/tyeca/arzthelfer/internal/modules/scenarios"
	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/fieldcrypto"
)

// Encrypted columns.
const (
	ColContext        = "call_tasks.context"
	ColTaskCallback   = "call_tasks.callback_wish"
	ColResolutionNote = "call_tasks.resolution_note"
	ColSummary        = "call_attempts.summary"
	ColTranscript     = "call_attempts.transcript"
	ColCallback       = "call_attempts.callback_wish"
)

// Attempt statuses.
const (
	AttemptDialing    = "dialing"
	AttemptRinging    = "ringing"
	AttemptInProgress = "in_progress"
	AttemptCompleted  = "completed"
	AttemptNoAnswer   = "no_answer"
	AttemptBusy       = "busy"
	AttemptFailed     = "failed"
)

// Rules are the platform-wide safety rules on top of each practice's settings.
type Rules struct {
	AllowedNumbers  []string // numbers that may always be dialled (test phase, from .env)
	RestrictDialing bool     // test phase: dial only AllowedNumbers and the dial_allowlist table
	CallHourFrom    int      // global earliest local hour, e.g. 8
	CallHourTo      int      // global latest local hour (exclusive), e.g. 20
}

// Engine runs the life cycle of call tasks and attempts. The worker uses
// Begin; the api (webhooks, live call) uses the rest. All state is in
// PostgreSQL, so any api or worker replica can continue any call.
type Engine struct {
	DB    *pgxpool.Pool
	Keys  *fieldcrypto.Keyring
	Log   *slog.Logger
	Rules Rules
	Now   func() time.Time
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// TaskContext is the encrypted per-task data (scenario details).
type TaskContext struct {
	Message string `json:"message,omitempty"`
}

// DialPlan is one attempt the worker has to dial.
type DialPlan struct {
	TenantID  string
	TaskID    string
	AttemptID string
	AttemptNo int
	To        string // E.164
}

// Ref is the call reference passed through Twilio and SIP to OpenAI.
func (p DialPlan) Ref() string { return MakeRef(p.TenantID, p.AttemptID) }

// MakeRef builds "<tenant>.<attempt>". It carries no personal data; the
// tenant part lets the webhook open the right RLS scope.
func MakeRef(tenantID, attemptID string) string { return tenantID + "." + attemptID }

// ParseRef splits a reference built by MakeRef.
func ParseRef(ref string) (tenantID, attemptID string, ok bool) {
	tenantID, attemptID, ok = strings.Cut(ref, ".")
	if !ok || !database.IsUUID(tenantID) || !database.IsUUID(attemptID) {
		return "", "", false
	}
	return tenantID, attemptID, true
}

// Begin claims a queued task for dialing: it checks consent, scenario,
// number and calling window again (they may have changed since the task was
// created), creates the attempt and marks the task in_progress. It returns
// nil when there is nothing to dial now (rescheduled, finished, or the job
// is a duplicate).
func (e *Engine) Begin(ctx context.Context, tenantID, taskID string) (*DialPlan, error) {
	var plan *DialPlan
	err := database.WithTenant(ctx, e.DB, tenantID, func(tx pgx.Tx) error {
		var (
			status, patientID, scenarioID, consent, tz, tenantStatus string
			attempts, maxAttempts                                    int
			trusted                                                  bool
			phoneEnc                                                 []byte
			winStart, winEnd                                         time.Time
		)
		err := tx.QueryRow(ctx, `
			SELECT t.status, t.attempts, t.max_attempts, t.patient_id, t.scenario_id,
			       p.call_consent, p.phone_enc, te.timezone, te.call_window_start, te.call_window_end, te.status, te.trusted_dialing
			FROM call_tasks t
			JOIN patients p ON p.id = t.patient_id
			JOIN tenants te ON te.id = t.tenant_id
			WHERE t.id = $1
			FOR UPDATE OF t`, taskID).
			Scan(&status, &attempts, &maxAttempts, &patientID, &scenarioID, &consent, &phoneEnc, &tz, &winStart, &winEnd, &tenantStatus, &trusted)
		if err != nil {
			return err
		}
		if status != StatusQueued {
			e.Log.InfoContext(ctx, "task no longer queued, skipping", "task_id", taskID, "status", status)
			return nil
		}
		sc, err := scenarios.GetTx(ctx, tx, scenarioID)
		if err != nil {
			return err
		}

		// A previous attempt that never finished (its api replica died):
		// close it, and keep its result if the assistant already saved one.
		if done, err := e.closeStaleAttempts(ctx, tx, taskID); err != nil || done {
			return err
		}

		block := func(outcome string) error {
			return e.applyDecision(ctx, tx, taskID, patientID, outcome, Decide(outcome, attempts, maxAttempts, sc.Definition.Settings, false), nil)
		}
		switch {
		case tenantStatus != "active":
			_, err := tx.Exec(ctx, "UPDATE call_tasks SET status = 'cancelled', queued_at = NULL, next_attempt_at = NULL, outcome = 'tenant_inactive' WHERE id = $1", taskID)
			return err
		case !sc.Active:
			return block(scenarios.OutcomeScenarioInactive)
		case consent != patients.ConsentGranted:
			return block(scenarios.OutcomeNoConsent)
		case attempts >= maxAttempts:
			return block(scenarios.OutcomeMaxAttemptsReached)
		}
		phone, err := e.Keys.OpenString(tenantID, patients.ColPhone, phoneEnc)
		if err != nil {
			return fmt.Errorf("decrypt phone: %w", err)
		}
		if ok, err := e.numberAllowed(ctx, tx, phone, trusted); err != nil {
			return err
		} else if !ok {
			return block(scenarios.OutcomeNumberNotAllowed)
		}

		// Calling window of the practice (and the platform), not on Sundays/holidays.
		win := e.window(tz, winStart, winEnd)
		now := e.now()
		if !win.Allowed(now) {
			next, ok := win.Next(now)
			if !ok {
				return block(scenarios.OutcomeNumberNotAllowed)
			}
			_, err := tx.Exec(ctx, "UPDATE call_tasks SET status = 'pending', queued_at = NULL, next_attempt_at = $2 WHERE id = $1", taskID, next)
			e.Log.InfoContext(ctx, "outside calling window, rescheduled", "task_id", taskID, "next_attempt_at", next)
			return err
		}

		// Never two calls to the same patient at once.
		var busy bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM call_tasks WHERE patient_id = $1 AND status = 'in_progress' AND id <> $2)", patientID, taskID).Scan(&busy); err != nil {
			return err
		}
		if busy {
			_, err := tx.Exec(ctx, "UPDATE call_tasks SET status = 'pending', queued_at = NULL, next_attempt_at = now() + interval '10 minutes' WHERE id = $1", taskID)
			return err
		}

		p := DialPlan{TenantID: tenantID, TaskID: taskID, AttemptNo: attempts + 1, To: phone}
		if err := tx.QueryRow(ctx, `
			INSERT INTO call_attempts (tenant_id, task_id, attempt_no, status, provider)
			VALUES ($1, $2, $3, 'dialing', 'twilio') RETURNING id`, tenantID, taskID, p.AttemptNo).Scan(&p.AttemptID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE call_tasks SET status = 'in_progress', attempts = $2, last_attempt_id = $3, queued_at = NULL, next_attempt_at = NULL
			WHERE id = $1`, taskID, p.AttemptNo, p.AttemptID); err != nil {
			return err
		}
		plan = &p
		return nil
	})
	if err != nil {
		return nil, err
	}
	return plan, nil
}

// window is the practice's calling window narrowed to the platform hours.
func (e *Engine) window(tz string, start, end time.Time) Window {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc, _ = time.LoadLocation("Europe/Berlin")
	}
	return Window{Loc: loc, Start: sinceMidnight(start), End: sinceMidnight(end)}.Intersect(e.Rules.CallHourFrom, e.Rules.CallHourTo)
}

// windowTx loads the current practice's calling window.
func (e *Engine) windowTx(ctx context.Context, tx pgx.Tx) (Window, error) {
	var tz string
	var start, end time.Time
	if err := tx.QueryRow(ctx, "SELECT timezone, call_window_start, call_window_end FROM tenants WHERE id = current_tenant_id()").Scan(&tz, &start, &end); err != nil {
		return Window{}, err
	}
	return e.window(tz, start, end), nil
}

func sinceMidnight(t time.Time) time.Duration {
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second
}

// closeStaleAttempts ends attempts of the task that are still open. If the
// last of them already has a final result from the assistant, that result
// is applied and done=true (nothing to dial).
func (e *Engine) closeStaleAttempts(ctx context.Context, tx pgx.Tx, taskID string) (done bool, err error) {
	rows, err := tx.Query(ctx, "SELECT id FROM call_attempts WHERE task_id = $1 AND ended_at IS NULL ORDER BY attempt_no", taskID)
	if err != nil {
		return false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		e.Log.WarnContext(ctx, "closing stale call attempt", "task_id", taskID, "attempt_id", id)
		if _, err := e.finishTx(ctx, tx, id, AttemptFailed, scenarios.OutcomeNoResult, "stale", false); err != nil {
			return false, err
		}
	}
	if len(ids) == 0 {
		return false, nil
	}
	var status string
	if err := tx.QueryRow(ctx, "SELECT status FROM call_tasks WHERE id = $1", taskID).Scan(&status); err != nil {
		return false, err
	}
	return status != StatusQueued, nil
}

// Dialed stores the provider's call ID after the call was placed.
func (e *Engine) Dialed(ctx context.Context, tenantID, attemptID, providerCallID string) error {
	return database.WithTenant(ctx, e.DB, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE call_attempts SET provider_call_id = $2 WHERE id = $1", attemptID, providerCallID)
		return err
	})
}

// MarkRinging / MarkAnswered follow the provider's status callbacks.
func (e *Engine) MarkRinging(ctx context.Context, tenantID, attemptID string) error {
	return database.WithTenant(ctx, e.DB, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE call_attempts SET status = 'ringing' WHERE id = $1 AND status = 'dialing' AND ended_at IS NULL", attemptID)
		return err
	})
}

// MarkAnswered records when the callee picked up.
func (e *Engine) MarkAnswered(ctx context.Context, tenantID, attemptID string) error {
	return database.WithTenant(ctx, e.DB, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE call_attempts SET answered_at = coalesce(answered_at, now()),
			       status = CASE WHEN status IN ('dialing', 'ringing') THEN 'in_progress' ELSE status END
			WHERE id = $1 AND ended_at IS NULL`, attemptID)
		return err
	})
}

// CallContext is what the assistant needs to know for one call.
type CallContext struct {
	TenantID      string
	TaskID        string
	AttemptID     string
	AttemptNo     int
	PracticeName  string
	Location      *time.Location
	PatientName   string
	Language      string // patient's preferred language (ISO 639-1)
	Scenario      scenarios.Scenario
	AppointmentAt *time.Time
	Message       string
}

// ErrUnknownCall: the reference does not belong to an open attempt.
var ErrUnknownCall = errors.New("unknown or already answered call")

// ErrAlreadyClaimed: this AI call is already bound to the attempt (repeated webhook).
var ErrAlreadyClaimed = errors.New("call already answered")

// ClaimAI binds the AI call to the attempt exactly once (so a repeated
// webhook or a second api replica never answers the same call twice) and
// returns the call context.
func (e *Engine) ClaimAI(ctx context.Context, tenantID, attemptID, aiCallID string) (CallContext, error) {
	c := CallContext{TenantID: tenantID, AttemptID: attemptID}
	err := database.WithTenant(ctx, e.DB, tenantID, func(tx pgx.Tx) error {
		var scenarioID, tz string
		var nameEnc, ctxEnc []byte
		err := tx.QueryRow(ctx, `
			UPDATE call_attempts a SET ai_call_id = $2, status = 'in_progress', answered_at = coalesce(answered_at, now())
			FROM call_tasks t
			WHERE a.id = $1 AND a.ai_call_id IS NULL AND a.ended_at IS NULL AND t.id = a.task_id AND t.status = 'in_progress'
			RETURNING a.task_id, a.attempt_no, t.scenario_id, t.appointment_at, t.context_enc`, attemptID, aiCallID).
			Scan(&c.TaskID, &c.AttemptNo, &scenarioID, &c.AppointmentAt, &ctxEnc)
		if errors.Is(err, pgx.ErrNoRows) {
			var bound *string
			if qerr := tx.QueryRow(ctx, "SELECT ai_call_id FROM call_attempts WHERE id = $1", attemptID).Scan(&bound); qerr == nil && bound != nil && *bound == aiCallID {
				return ErrAlreadyClaimed
			}
			return ErrUnknownCall
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			SELECT p.full_name_enc, p.preferred_language, te.name, te.timezone
			FROM call_tasks t JOIN patients p ON p.id = t.patient_id JOIN tenants te ON te.id = t.tenant_id
			WHERE t.id = $1`, c.TaskID).Scan(&nameEnc, &c.Language, &c.PracticeName, &tz); err != nil {
			return err
		}
		if c.PatientName, err = e.Keys.OpenString(tenantID, patients.ColName, nameEnc); err != nil {
			return err
		}
		if raw, err := e.Keys.OpenString(tenantID, ColContext, ctxEnc); err != nil {
			return err
		} else if raw != "" {
			var tc TaskContext
			_ = json.Unmarshal([]byte(raw), &tc)
			c.Message = tc.Message
		}
		if c.Location, err = time.LoadLocation(tz); err != nil {
			c.Location, _ = time.LoadLocation("Europe/Berlin")
		}
		c.Scenario, err = scenarios.GetTx(ctx, tx, scenarioID)
		return err
	})
	return c, err
}

// Result is what the assistant reports at the end of a conversation.
type Result struct {
	Outcome         string `json:"outcome"`
	PatientVerified bool   `json:"patient_verified"`
	CallbackWish    string `json:"callback_wish,omitempty"`
	Summary         string `json:"summary,omitempty"` // short German note for staff
}

// TranscriptLine is one utterance.
type TranscriptLine struct {
	Role string    `json:"role"` // "assistant" | "patient"
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// SaveResult stores the assistant's structured result on the attempt. The
// task is decided when the call ends (Finish).
func (e *Engine) SaveResult(ctx context.Context, tenantID, attemptID string, r Result) error {
	sum, err := e.Keys.SealString(tenantID, ColSummary, r.Summary)
	if err != nil {
		return err
	}
	cb, err := e.Keys.SealString(tenantID, ColCallback, r.CallbackWish)
	if err != nil {
		return err
	}
	return database.WithTenant(ctx, e.DB, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE call_attempts SET outcome = $2, patient_verified = $3, summary_enc = $4, callback_wish_enc = $5
			WHERE id = $1`, attemptID, r.Outcome, r.PatientVerified, sum, cb)
		return err
	})
}

// SaveTranscript stores the conversation (encrypted).
func (e *Engine) SaveTranscript(ctx context.Context, tenantID, attemptID string, lines []TranscriptLine) error {
	if len(lines) == 0 {
		return nil
	}
	b, _ := json.Marshal(lines)
	enc, err := e.Keys.SealString(tenantID, ColTranscript, string(b))
	if err != nil {
		return err
	}
	return database.WithTenant(ctx, e.DB, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE call_attempts SET transcript_enc = $2 WHERE id = $1", attemptID, enc)
		return err
	})
}

// Finish ends an attempt exactly once and decides what happens to the task.
// systemOutcome is used only if the assistant did not report one (no answer,
// busy, dropped call). It reports whether this call did the finishing.
func (e *Engine) Finish(ctx context.Context, tenantID, attemptID, attemptStatus, systemOutcome, errorCode string, permanent bool) (bool, error) {
	var first bool
	err := database.WithTenant(ctx, e.DB, tenantID, func(tx pgx.Tx) error {
		var err error
		first, err = e.finishTx(ctx, tx, attemptID, attemptStatus, systemOutcome, errorCode, permanent)
		return err
	})
	return first, err
}

func (e *Engine) finishTx(ctx context.Context, tx pgx.Tx, attemptID, attemptStatus, systemOutcome, errorCode string, permanent bool) (bool, error) {
	var (
		taskID, outcome string
		callbackEnc     []byte
		attemptNo       int
	)
	err := tx.QueryRow(ctx, `
		UPDATE call_attempts
		SET ended_at = now(), status = $2, outcome = coalesce(outcome, $3), error_code = coalesce(error_code, nullif($4, ''))
		WHERE id = $1 AND ended_at IS NULL
		RETURNING task_id, outcome, callback_wish_enc, attempt_no`, attemptID, attemptStatus, systemOutcome, errorCode).
		Scan(&taskID, &outcome, &callbackEnc, &attemptNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil // already finished
	}
	if err != nil {
		return false, err
	}
	var (
		status, patientID, scenarioID, tenantID string
		attempts, maxAttempts                   int
	)
	if err := tx.QueryRow(ctx, "SELECT status, patient_id, scenario_id, attempts, max_attempts, tenant_id FROM call_tasks WHERE id = $1 FOR UPDATE", taskID).
		Scan(&status, &patientID, &scenarioID, &attempts, &maxAttempts, &tenantID); err != nil {
		return false, err
	}
	if status != StatusInProgress && status != StatusQueued {
		// Cancelled (or otherwise closed) while the call was running: keep that.
		return true, nil
	}
	sc, err := scenarios.GetTx(ctx, tx, scenarioID)
	if err != nil {
		return false, err
	}
	d := Decide(outcome, attempts, maxAttempts, sc.Definition.Settings, permanent)
	var taskCallback []byte
	if len(callbackEnc) > 0 {
		// Re-encrypt for the task column (the AAD binds values to their column).
		cb, err := e.Keys.OpenString(tenantID, ColCallback, callbackEnc)
		if err != nil {
			return false, err
		}
		if taskCallback, err = e.Keys.SealString(tenantID, ColTaskCallback, cb); err != nil {
			return false, err
		}
	}
	if err := e.applyDecision(ctx, tx, taskID, patientID, outcome, d, taskCallback); err != nil {
		return false, err
	}
	e.Log.InfoContext(ctx, "call attempt finished", "task_id", taskID, "attempt_id", attemptID, "attempt_no", attemptNo,
		"outcome", outcome, "task_status", d.Status, "needs_staff", d.NeedsStaff, "retry_in", d.RetryIn.String())
	return true, auth.Audit(ctx, tx, auth.Principal{}, "call.finished", "call_attempt", attemptID, "",
		map[string]any{"outcome": outcome, "attempt_no": attemptNo, "task_status": d.Status})
}

func (e *Engine) applyDecision(ctx context.Context, tx pgx.Tx, taskID, patientID, outcome string, d Decision, callbackEnc []byte) error {
	var next *time.Time
	if d.Status == StatusPending {
		t := e.now().Add(d.RetryIn)
		next = &t
	}
	var reason *string
	if d.NeedsStaff {
		reason = &d.StaffReason
	}
	if _, err := tx.Exec(ctx, `
		UPDATE call_tasks
		SET status = $2, outcome = $3, next_attempt_at = $4, queued_at = NULL,
		    needs_staff = $5, staff_reason = $6, callback_wish_enc = coalesce($7, callback_wish_enc),
		    resolved_at = NULL, resolved_by = NULL
		WHERE id = $1`, taskID, d.Status, outcome, next, d.NeedsStaff, reason, callbackEnc); err != nil {
		return err
	}
	if d.RevokeConsent {
		if _, err := tx.Exec(ctx, "UPDATE patients SET call_consent = 'revoked', call_consent_at = now() WHERE id = $1", patientID); err != nil {
			return err
		}
		if err := patients.RecordConsent(ctx, tx, patientID, patients.ConsentRevoked, "call", ""); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE call_tasks SET status = 'cancelled', next_attempt_at = NULL, queued_at = NULL, outcome = 'consent_revoked'
			WHERE patient_id = $1 AND id <> $2 AND status IN ('pending', 'queued')`, patientID, taskID); err != nil {
			return err
		}
	}
	return nil
}
