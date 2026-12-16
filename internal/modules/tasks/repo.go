package tasks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/tyeca/arzthelfer/internal/modules/auth"
	"github.com/tyeca/arzthelfer/internal/modules/patients"
	"github.com/tyeca/arzthelfer/internal/modules/scenarios"
	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/httpjson"
)

// Ref is a short reference to a related object.
type Ref struct {
	ID       string `json:"id"`
	FullName string `json:"full_name,omitempty"`
	Name     string `json:"name,omitempty"`
	Kind     string `json:"kind,omitempty"`
}

// Task is the API representation of a call task.
type Task struct {
	ID            string     `json:"id"`
	Patient       Ref        `json:"patient"`
	Scenario      Ref        `json:"scenario"`
	Status        string     `json:"status"`
	AppointmentAt *time.Time `json:"appointment_at"`
	ScheduledAt   time.Time  `json:"scheduled_at"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
	Attempts      int        `json:"attempts"`
	MaxAttempts   int        `json:"max_attempts"`
	Outcome       *string    `json:"outcome"`
	NeedsStaff    bool       `json:"needs_staff"`
	StaffReason   *string    `json:"staff_reason"`
	CallbackWish  *string    `json:"callback_wish"`
	Summary       *string    `json:"summary"`
	Message       *string    `json:"message,omitempty"`
	LastCallID    *string    `json:"last_call_id"`
	CreatedAt     time.Time  `json:"created_at"`
	ResolvedAt    *time.Time `json:"resolved_at"`
}

// CallSummary is one call attempt in lists.
type CallSummary struct {
	ID              string     `json:"id"`
	TaskID          string     `json:"task_id"`
	AttemptNo       int        `json:"attempt_no"`
	Patient         Ref        `json:"patient"`
	Scenario        Ref        `json:"scenario"`
	Status          string     `json:"status"`
	Outcome         *string    `json:"outcome"`
	PatientVerified bool       `json:"patient_verified"`
	Summary         *string    `json:"summary"`
	StartedAt       time.Time  `json:"started_at"`
	AnsweredAt      *time.Time `json:"answered_at"`
	EndedAt         *time.Time `json:"ended_at"`
	DurationSeconds *int       `json:"duration_seconds"`
}

// CallDetail adds the conversation.
type CallDetail struct {
	CallSummary
	CallbackWish *string          `json:"callback_wish"`
	Transcript   []TranscriptLine `json:"transcript"`
}

// CreateInput is POST /v1/tasks.
type CreateInput struct {
	PatientID     string     `json:"patient_id"`
	ScenarioID    string     `json:"scenario_id"`
	AppointmentAt *time.Time `json:"appointment_at"`
	ScheduledAt   *time.Time `json:"scheduled_at"` // empty = now
	MaxAttempts   *int       `json:"max_attempts"` // empty = scenario default
	Message       *string    `json:"message"`      // scenario "message"
}

func unprocessable(code, format string, args ...any) error {
	return httpjson.Errf(http.StatusUnprocessableEntity, code, format, args...)
}

// Create adds a call task. idemKey (Idempotency-Key header) makes retries
// of the same request return the same task instead of a second call.
func (e *Engine) Create(ctx context.Context, p auth.Principal, in CreateInput, idemKey, clientIP string) (Task, error) {
	if !database.IsUUID(in.PatientID) || !database.IsUUID(in.ScenarioID) {
		return Task{}, unprocessable("invalid_task", "patient_id and scenario_id are required")
	}
	if len(idemKey) > 200 {
		return Task{}, unprocessable("invalid_idempotency_key", "Idempotency-Key is too long")
	}
	now := e.now()
	scheduled := now
	if in.ScheduledAt != nil && in.ScheduledAt.After(now) {
		scheduled = *in.ScheduledAt
	}
	if scheduled.After(now.AddDate(1, 0, 0)) {
		return Task{}, unprocessable("invalid_scheduled_at", "scheduled_at must be within one year")
	}
	var taskID string
	err := database.WithTenant(ctx, e.DB, p.TenantID, func(tx pgx.Tx) error {
		if idemKey != "" {
			err := tx.QueryRow(ctx, "SELECT id FROM call_tasks WHERE idempotency_key = $1", idemKey).Scan(&taskID)
			if err == nil {
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		var consent string
		if err := tx.QueryRow(ctx, "SELECT call_consent FROM patients WHERE id = $1", in.PatientID).Scan(&consent); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return unprocessable("unknown_patient", "patient not found")
			}
			return err
		}
		if consent != patients.ConsentGranted {
			return unprocessable("no_consent", "the patient has not consented to calls (call_consent must be granted)")
		}
		sc, err := scenarios.GetTx(ctx, tx, in.ScenarioID)
		if errors.Is(err, pgx.ErrNoRows) {
			return unprocessable("unknown_scenario", "scenario not found")
		}
		if err != nil {
			return err
		}
		if !sc.Active {
			return unprocessable("scenario_inactive", "this scenario is switched off")
		}
		maxAttempts := sc.MaxAttempts
		if in.MaxAttempts != nil {
			if *in.MaxAttempts < 1 || *in.MaxAttempts > 10 {
				return unprocessable("invalid_max_attempts", "max_attempts must be between 1 and 10")
			}
			maxAttempts = *in.MaxAttempts
		}
		var tc TaskContext
		switch sc.Kind {
		case scenarios.KindReminder, scenarios.KindConfirmation, scenarios.KindCancellation:
			if in.AppointmentAt == nil || !in.AppointmentAt.After(now) {
				return unprocessable("invalid_appointment_at", "appointment_at is required and must be in the future")
			}
		case scenarios.KindMessage:
			if in.Message == nil {
				return unprocessable("invalid_message", "message is required for this scenario")
			}
			m := strings.TrimSpace(*in.Message)
			if m == "" || utf8.RuneCountInString(m) > 500 {
				return unprocessable("invalid_message", "message must have 1 to 500 characters")
			}
			tc.Message = m
		}
		var ctxEnc []byte
		if tc != (TaskContext{}) {
			b, _ := json.Marshal(tc)
			if ctxEnc, err = e.Keys.SealString(p.TenantID, ColContext, string(b)); err != nil {
				return err
			}
		}
		// The first attempt goes to the start of the calling window, so the
		// panel shows the real time of the call right away.
		win, err := e.windowTx(ctx, tx)
		if err != nil {
			return err
		}
		firstAttempt := scheduled
		if next, ok := win.Next(scheduled); ok {
			firstAttempt = next
		}
		var createdBy, key *string
		if p.UserID != "" {
			createdBy = &p.UserID
		}
		if idemKey != "" {
			key = &idemKey
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO call_tasks (tenant_id, patient_id, scenario_id, created_by, status, appointment_at, context_enc,
			                        scheduled_at, next_attempt_at, max_attempts, idempotency_key)
			VALUES ($1, $2, $3, $4, 'pending', $5, $6, $7, $8, $9, $10) RETURNING id`,
			p.TenantID, in.PatientID, in.ScenarioID, createdBy, in.AppointmentAt, ctxEnc, scheduled, firstAttempt, maxAttempts, key).Scan(&taskID); err != nil {
			return err
		}
		return auth.Audit(ctx, tx, p, "task.create", "call_task", taskID, clientIP, map[string]any{"scenario": sc.Key})
	})
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return Task{}, httpjson.Errf(http.StatusConflict, "duplicate", "a task with this Idempotency-Key already exists")
		}
		return Task{}, err
	}
	return e.Get(ctx, p, taskID)
}

const taskSelect = `
	SELECT t.id, t.patient_id, p.full_name_enc, s.id, s.name, s.kind, t.status, t.appointment_at, t.scheduled_at,
	       t.next_attempt_at, t.attempts, t.max_attempts, t.outcome, t.needs_staff, t.staff_reason,
	       t.callback_wish_enc, a.summary_enc, t.context_enc, t.last_attempt_id, t.created_at, t.resolved_at
	FROM call_tasks t
	JOIN patients p ON p.id = t.patient_id
	JOIN scenarios s ON s.id = t.scenario_id
	LEFT JOIN call_attempts a ON a.id = t.last_attempt_id`

func (e *Engine) scanTask(tenantID string, row pgx.Row) (Task, error) {
	var t Task
	var nameEnc, cbEnc, sumEnc, ctxEnc []byte
	if err := row.Scan(&t.ID, &t.Patient.ID, &nameEnc, &t.Scenario.ID, &t.Scenario.Name, &t.Scenario.Kind, &t.Status,
		&t.AppointmentAt, &t.ScheduledAt, &t.NextAttemptAt, &t.Attempts, &t.MaxAttempts, &t.Outcome, &t.NeedsStaff,
		&t.StaffReason, &cbEnc, &sumEnc, &ctxEnc, &t.LastCallID, &t.CreatedAt, &t.ResolvedAt); err != nil {
		return t, err
	}
	var err error
	if t.Patient.FullName, err = e.Keys.OpenString(tenantID, patients.ColName, nameEnc); err != nil {
		return t, err
	}
	if t.CallbackWish, err = e.openPtr(tenantID, ColTaskCallback, cbEnc); err != nil {
		return t, err
	}
	if t.Summary, err = e.openPtr(tenantID, ColSummary, sumEnc); err != nil {
		return t, err
	}
	if raw, err := e.Keys.OpenString(tenantID, ColContext, ctxEnc); err != nil {
		return t, err
	} else if raw != "" {
		var tc TaskContext
		if json.Unmarshal([]byte(raw), &tc) == nil && tc.Message != "" {
			t.Message = &tc.Message
		}
	}
	return t, nil
}

func (e *Engine) openPtr(tenantID, col string, b []byte) (*string, error) {
	s, err := e.Keys.OpenString(tenantID, col, b)
	if err != nil || s == "" {
		return nil, err
	}
	return &s, nil
}

// Get returns one task.
func (e *Engine) Get(ctx context.Context, p auth.Principal, id string) (Task, error) {
	var t Task
	err := database.WithTenant(ctx, e.DB, p.TenantID, func(tx pgx.Tx) error {
		var err error
		t, err = e.scanTask(p.TenantID, tx.QueryRow(ctx, taskSelect+" WHERE t.id = $1", id))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return t, httpjson.ErrNotFound
	}
	return t, err
}

// TaskFilter narrows GET /v1/tasks.
type TaskFilter struct {
	Status     []string
	NeedsStaff *bool
	PatientID  string
	Limit      int
	Cursor     *httpjson.Cursor
}

var taskStatuses = []string{StatusPending, StatusQueued, StatusInProgress, StatusCompleted, StatusFailed, StatusCancelled}

// List returns tasks, newest first.
func (e *Engine) List(ctx context.Context, p auth.Principal, f TaskFilter) (httpjson.Page[Task], error) {
	page := httpjson.Page[Task]{Items: []Task{}}
	where, args := []string{"TRUE"}, []any{}
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	if len(f.Status) > 0 {
		for _, s := range f.Status {
			if !slices.Contains(taskStatuses, s) {
				return page, httpjson.Errf(http.StatusBadRequest, "invalid_status", "unknown status %q", s)
			}
		}
		where = append(where, "t.status = ANY("+arg(f.Status)+")")
	}
	if f.NeedsStaff != nil {
		where = append(where, "t.needs_staff = "+arg(*f.NeedsStaff))
	}
	if f.PatientID != "" {
		if !database.IsUUID(f.PatientID) {
			return page, nil
		}
		where = append(where, "t.patient_id = "+arg(f.PatientID))
	}
	if f.Cursor != nil {
		where = append(where, fmt.Sprintf("(t.created_at, t.id) < (%s, %s::uuid)", arg(f.Cursor.At), arg(f.Cursor.ID)))
	}
	q := taskSelect + " WHERE " + strings.Join(where, " AND ") + " ORDER BY t.created_at DESC, t.id DESC LIMIT " + arg(f.Limit+1)
	err := database.WithTenant(ctx, e.DB, p.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			t, err := e.scanTask(p.TenantID, rows)
			if err != nil {
				return err
			}
			page.Items = append(page.Items, t)
		}
		return rows.Err()
	})
	if len(page.Items) > f.Limit {
		page.Items = page.Items[:f.Limit]
		last := page.Items[f.Limit-1]
		page.NextCursor = httpjson.EncodeCursor(last.CreatedAt, last.ID)
	}
	return page, err
}

// Cancel stops a task that has not finished. A call that is already running
// is not cut off; its result is recorded but no further attempts are made.
func (e *Engine) Cancel(ctx context.Context, p auth.Principal, id, clientIP string) (Task, error) {
	err := database.WithTenant(ctx, e.DB, p.TenantID, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM call_tasks WHERE id = $1 FOR UPDATE", id).Scan(&status); err != nil {
			return err
		}
		switch status {
		case StatusCompleted, StatusFailed, StatusCancelled:
			return httpjson.Errf(http.StatusConflict, "task_finished", "the task is already %s", status)
		}
		if _, err := tx.Exec(ctx, "UPDATE call_tasks SET status = 'cancelled', next_attempt_at = NULL, queued_at = NULL WHERE id = $1", id); err != nil {
			return err
		}
		return auth.Audit(ctx, tx, p, "task.cancel", "call_task", id, clientIP, nil)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, httpjson.ErrNotFound
	}
	if err != nil {
		return Task{}, err
	}
	return e.Get(ctx, p, id)
}

// Resolve marks a staff hand-off as handled.
func (e *Engine) Resolve(ctx context.Context, p auth.Principal, id, note, clientIP string) (Task, error) {
	if utf8.RuneCountInString(note) > 1000 {
		return Task{}, unprocessable("invalid_note", "note is too long")
	}
	noteEnc, err := e.Keys.SealString(p.TenantID, ColResolutionNote, strings.TrimSpace(note))
	if err != nil {
		return Task{}, err
	}
	err = database.WithTenant(ctx, e.DB, p.TenantID, func(tx pgx.Tx) error {
		var by *string
		if p.UserID != "" {
			by = &p.UserID
		}
		tag, err := tx.Exec(ctx, `
			UPDATE call_tasks SET needs_staff = false, resolved_at = now(), resolved_by = $2, resolution_note_enc = $3
			WHERE id = $1`, id, by, noteEnc)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return auth.Audit(ctx, tx, p, "task.resolve", "call_task", id, clientIP, nil)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, httpjson.ErrNotFound
	}
	if err != nil {
		return Task{}, err
	}
	return e.Get(ctx, p, id)
}

const callSelect = `
	SELECT a.id, a.task_id, a.attempt_no, t.patient_id, p.full_name_enc, s.id, s.name, s.kind, a.status, a.outcome,
	       a.patient_verified, a.summary_enc, a.started_at, a.answered_at, a.ended_at
	FROM call_attempts a
	JOIN call_tasks t ON t.id = a.task_id
	JOIN patients p ON p.id = t.patient_id
	JOIN scenarios s ON s.id = t.scenario_id`

func (e *Engine) scanCall(tenantID string, row pgx.Row, extra ...any) (CallSummary, error) {
	var c CallSummary
	var nameEnc, sumEnc []byte
	dst := append([]any{&c.ID, &c.TaskID, &c.AttemptNo, &c.Patient.ID, &nameEnc, &c.Scenario.ID, &c.Scenario.Name, &c.Scenario.Kind,
		&c.Status, &c.Outcome, &c.PatientVerified, &sumEnc, &c.StartedAt, &c.AnsweredAt, &c.EndedAt}, extra...)
	if err := row.Scan(dst...); err != nil {
		return c, err
	}
	var err error
	if c.Patient.FullName, err = e.Keys.OpenString(tenantID, patients.ColName, nameEnc); err != nil {
		return c, err
	}
	if c.Summary, err = e.openPtr(tenantID, ColSummary, sumEnc); err != nil {
		return c, err
	}
	if c.AnsweredAt != nil && c.EndedAt != nil {
		d := int(c.EndedAt.Sub(*c.AnsweredAt).Seconds())
		c.DurationSeconds = &d
	}
	return c, nil
}

// CallFilter narrows GET /v1/calls.
type CallFilter struct {
	TaskID  string
	Outcome string
	Limit   int
	Cursor  *httpjson.Cursor
}

// Calls lists call attempts, newest first.
func (e *Engine) Calls(ctx context.Context, p auth.Principal, f CallFilter) (httpjson.Page[CallSummary], error) {
	page := httpjson.Page[CallSummary]{Items: []CallSummary{}}
	where, args := []string{"TRUE"}, []any{}
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	if f.TaskID != "" {
		if !database.IsUUID(f.TaskID) {
			return page, nil
		}
		where = append(where, "a.task_id = "+arg(f.TaskID))
	}
	if f.Outcome != "" {
		where = append(where, "a.outcome = "+arg(f.Outcome))
	}
	if f.Cursor != nil {
		where = append(where, fmt.Sprintf("(a.started_at, a.id) < (%s, %s::uuid)", arg(f.Cursor.At), arg(f.Cursor.ID)))
	}
	q := callSelect + " WHERE " + strings.Join(where, " AND ") + " ORDER BY a.started_at DESC, a.id DESC LIMIT " + arg(f.Limit+1)
	err := database.WithTenant(ctx, e.DB, p.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := e.scanCall(p.TenantID, rows)
			if err != nil {
				return err
			}
			page.Items = append(page.Items, c)
		}
		return rows.Err()
	})
	if len(page.Items) > f.Limit {
		page.Items = page.Items[:f.Limit]
		last := page.Items[f.Limit-1]
		page.NextCursor = httpjson.EncodeCursor(last.StartedAt, last.ID)
	}
	return page, err
}

// Call returns one attempt with transcript.
func (e *Engine) Call(ctx context.Context, p auth.Principal, id string) (CallDetail, error) {
	var d CallDetail
	err := database.WithTenant(ctx, e.DB, p.TenantID, func(tx pgx.Tx) error {
		var cbEnc, trEnc []byte
		var err error
		d.CallSummary, err = e.scanCall(p.TenantID, tx.QueryRow(ctx,
			strings.Replace(callSelect, "a.ended_at", "a.ended_at, a.callback_wish_enc, a.transcript_enc", 1)+" WHERE a.id = $1", id), &cbEnc, &trEnc)
		if err != nil {
			return err
		}
		if d.CallbackWish, err = e.openPtr(p.TenantID, ColCallback, cbEnc); err != nil {
			return err
		}
		d.Transcript = []TranscriptLine{}
		raw, err := e.Keys.OpenString(p.TenantID, ColTranscript, trEnc)
		if err != nil {
			return err
		}
		if raw != "" {
			_ = json.Unmarshal([]byte(raw), &d.Transcript)
		}
		return auth.Audit(ctx, tx, p, "call.view", "call_attempt", id, "", nil)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return d, httpjson.ErrNotFound
	}
	return d, err
}

// Dashboard is GET /v1/dashboard.
type Dashboard struct {
	CallsToday  int           `json:"calls_today"`
	Scheduled   int           `json:"scheduled"`
	Completed   int           `json:"completed"`
	Failed      int           `json:"failed"`
	NeedsStaff  int           `json:"needs_staff"`
	RecentCalls []CallSummary `json:"recent_calls"`
	StaffQueue  []Task        `json:"staff_queue"`
}

// Dashboard counts "today" in the practice's time zone.
func (e *Engine) Dashboard(ctx context.Context, p auth.Principal) (Dashboard, error) {
	var d Dashboard
	err := database.WithTenant(ctx, e.DB, p.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			WITH day AS (
				SELECT (date_trunc('day', now() AT TIME ZONE timezone) AT TIME ZONE timezone) AS start FROM tenants WHERE id = current_tenant_id()
			)
			SELECT
				(SELECT count(*) FROM call_attempts, day WHERE started_at >= day.start),
				(SELECT count(*) FROM call_tasks WHERE status IN ('pending', 'queued', 'in_progress')),
				(SELECT count(*) FROM call_tasks, day WHERE status = 'completed' AND updated_at >= day.start),
				(SELECT count(*) FROM call_tasks, day WHERE status = 'failed' AND updated_at >= day.start),
				(SELECT count(*) FROM call_tasks WHERE needs_staff)`).
			Scan(&d.CallsToday, &d.Scheduled, &d.Completed, &d.Failed, &d.NeedsStaff)
	})
	if err != nil {
		return d, err
	}
	calls, err := e.Calls(ctx, p, CallFilter{Limit: 10})
	if err != nil {
		return d, err
	}
	yes := true
	queue, err := e.List(ctx, p, TaskFilter{NeedsStaff: &yes, Limit: 10})
	if err != nil {
		return d, err
	}
	d.RecentCalls, d.StaffQueue = calls.Items, queue.Items
	return d, nil
}
