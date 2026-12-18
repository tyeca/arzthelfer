package tasks_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tyeca/arzthelfer/internal/modules/auth"
	"github.com/tyeca/arzthelfer/internal/modules/patients"
	"github.com/tyeca/arzthelfer/internal/modules/scenarios"
	"github.com/tyeca/arzthelfer/internal/modules/tasks"
	"github.com/tyeca/arzthelfer/internal/modules/tenants"
	"github.com/tyeca/arzthelfer/internal/platform/database/dbtest"
	"github.com/tyeca/arzthelfer/internal/platform/fieldcrypto"
	"github.com/tyeca/arzthelfer/internal/platform/httpjson"
)

func testKeys(t *testing.T) *fieldcrypto.Keyring {
	t.Helper()
	k := make([]byte, 32)
	i := make([]byte, 32)
	_, _ = rand.Read(k)
	_, _ = rand.Read(i)
	ring, err := fieldcrypto.ParseKeyring("k1:"+base64.StdEncoding.EncodeToString(k), "k1", base64.StdEncoding.EncodeToString(i))
	if err != nil {
		t.Fatal(err)
	}
	return ring
}

type world struct {
	admin    *pgxpool.Pool
	engine   *tasks.Engine
	patients *patients.Repo
	pr       auth.Principal
	scen     map[string]string
	now      time.Time
}

func setup(t *testing.T) *world {
	t.Helper()
	admin := dbtest.New(t)
	ctx := context.Background()
	keys := testKeys(t)
	app := dbtest.PoolAs(t, admin, "app_rw")
	tenantID, err := tenants.CreateTenant(ctx, admin, "praxis-test", "Hausarztpraxis Test")
	if err != nil {
		t.Fatal(err)
	}
	if err := scenarios.EnsureDefaults(ctx, app, tenantID); err != nil {
		t.Fatal(err)
	}
	userID, err := tenants.UpsertUser(ctx, app, tenantID, "admin@praxis.test", "Admin", auth.RolePracticeAdmin, "a-long-test-password")
	if err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Europe/Berlin")
	w := &world{
		admin:    admin,
		patients: &patients.Repo{DB: app, Keys: keys},
		pr:       auth.Principal{TenantID: tenantID, UserID: userID, Role: auth.RolePracticeAdmin},
		scen:     map[string]string{},
		now:      time.Date(2026, 12, 16, 10, 0, 0, 0, loc), // Wednesday
	}
	w.engine = &tasks.Engine{DB: app, Keys: keys, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Rules: tasks.Rules{CallHourFrom: 8, CallHourTo: 20}, Now: func() time.Time { return w.now }}
	list, err := (&scenarios.Repo{DB: app}).List(ctx, w.pr)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		w.scen[s.Key] = s.ID
	}
	return w
}

func (w *world) patient(t *testing.T, name, phone, consent string) patients.Patient {
	t.Helper()
	p, err := w.patients.Create(context.Background(), w.pr, patients.Input{FullName: &name, Phone: &phone, CallConsent: &consent}, "")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// queue simulates the scheduler: the task becomes "queued".
func (w *world) queue(t *testing.T, taskID string) {
	t.Helper()
	if _, err := w.admin.Exec(context.Background(), "UPDATE call_tasks SET status = 'queued', queued_at = now() WHERE id = $1", taskID); err != nil {
		t.Fatal(err)
	}
}

func (w *world) task(t *testing.T, id string) tasks.Task {
	t.Helper()
	got, err := w.engine.Get(context.Background(), w.pr, id)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestCallTaskLifecycle(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	p := w.patient(t, "Max Mustermann", "0170 1234567", patients.ConsentGranted)
	appt := w.now.Add(26 * time.Hour)

	task, err := w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: p.ID, ScenarioID: w.scen["reminder"], AppointmentAt: &appt}, "idem-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != tasks.StatusPending || task.MaxAttempts != 3 || task.Patient.FullName != "Max Mustermann" {
		t.Fatalf("created task: %+v", task)
	}
	again, err := w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: p.ID, ScenarioID: w.scen["reminder"], AppointmentAt: &appt}, "idem-1", "")
	if err != nil || again.ID != task.ID {
		t.Fatalf("idempotent create returned %v, %v", again.ID, err)
	}

	// Attempt 1: no answer -> retry in 30 minutes.
	w.queue(t, task.ID)
	plan, err := w.engine.Begin(ctx, w.pr.TenantID, task.ID)
	if err != nil || plan == nil {
		t.Fatalf("begin: %v %v", plan, err)
	}
	if plan.To != "+491701234567" || plan.AttemptNo != 1 {
		t.Fatalf("plan: %+v", plan)
	}
	if again, _ := w.engine.Begin(ctx, w.pr.TenantID, task.ID); again != nil {
		t.Fatal("a duplicate job must not dial again")
	}
	if err := w.engine.Dialed(ctx, plan.TenantID, plan.AttemptID, "CA123"); err != nil {
		t.Fatal(err)
	}
	if first, err := w.engine.Finish(ctx, plan.TenantID, plan.AttemptID, tasks.AttemptNoAnswer, scenarios.OutcomeNoAnswer, "", false); !first || err != nil {
		t.Fatalf("finish: %v %v", first, err)
	}
	if first, _ := w.engine.Finish(ctx, plan.TenantID, plan.AttemptID, tasks.AttemptCompleted, scenarios.OutcomeNoResult, "", false); first {
		t.Fatal("an attempt must finish only once")
	}
	got := w.task(t, task.ID)
	if got.Status != tasks.StatusPending || got.NextAttemptAt == nil || !got.NextAttemptAt.Equal(w.now.Add(30*time.Minute)) || got.NeedsStaff {
		t.Fatalf("after no answer: %+v", got)
	}

	// Attempt 2: the assistant talks; the patient wants a new appointment.
	w.queue(t, task.ID)
	plan, err = w.engine.Begin(ctx, w.pr.TenantID, task.ID)
	if err != nil || plan == nil || plan.AttemptNo != 2 {
		t.Fatalf("begin 2: %+v %v", plan, err)
	}
	cc, err := w.engine.ClaimAI(ctx, plan.TenantID, plan.AttemptID, "rtc_1")
	if err != nil {
		t.Fatal(err)
	}
	if cc.PatientName != "Max Mustermann" || cc.PracticeName != "Hausarztpraxis Test" || cc.Scenario.Kind != scenarios.KindReminder || cc.AppointmentAt == nil {
		t.Fatalf("call context: %+v", cc)
	}
	if _, err := w.engine.ClaimAI(ctx, plan.TenantID, plan.AttemptID, "rtc_1"); !errors.Is(err, tasks.ErrAlreadyClaimed) {
		t.Fatalf("repeated webhook: %v", err)
	}
	if _, err := w.engine.ClaimAI(ctx, plan.TenantID, plan.AttemptID, "rtc_other"); !errors.Is(err, tasks.ErrUnknownCall) {
		t.Fatalf("second AI call: %v", err)
	}
	res := tasks.Result{Outcome: scenarios.OutcomeRescheduleRequested, PatientVerified: true, CallbackWish: "morgen ab 14 Uhr", Summary: "Möchte neuen Termin."}
	if err := w.engine.SaveResult(ctx, plan.TenantID, plan.AttemptID, res); err != nil {
		t.Fatal(err)
	}
	if err := w.engine.SaveTranscript(ctx, plan.TenantID, plan.AttemptID, []tasks.TranscriptLine{{Role: "assistant", Text: "Guten Tag", At: w.now}}); err != nil {
		t.Fatal(err)
	}
	// Twilio's "completed" must not overwrite the assistant's outcome.
	if _, err := w.engine.Finish(ctx, plan.TenantID, plan.AttemptID, tasks.AttemptCompleted, scenarios.OutcomeNoResult, "", false); err != nil {
		t.Fatal(err)
	}
	got = w.task(t, task.ID)
	if got.Status != tasks.StatusCompleted || !got.NeedsStaff || deref(got.StaffReason) != "reschedule_requested" ||
		deref(got.CallbackWish) != "morgen ab 14 Uhr" || deref(got.Summary) != "Möchte neuen Termin." || deref(got.Outcome) != "reschedule_requested" {
		t.Fatalf("after conversation: %+v", got)
	}
	call, err := w.engine.Call(ctx, w.pr, plan.AttemptID)
	if err != nil || len(call.Transcript) != 1 || !call.PatientVerified || deref(call.CallbackWish) != "morgen ab 14 Uhr" {
		t.Fatalf("call detail: %+v %v", call, err)
	}

	// Staff handles it.
	got, err = w.engine.Resolve(ctx, w.pr, task.ID, "Neuer Termin vereinbart", "")
	if err != nil || got.NeedsStaff || got.ResolvedAt == nil {
		t.Fatalf("resolve: %+v %v", got, err)
	}
	dash, err := w.engine.Dashboard(ctx, w.pr)
	if err != nil || dash.NeedsStaff != 0 || len(dash.RecentCalls) != 2 {
		t.Fatalf("dashboard: %+v %v", dash, err)
	}
}

func TestDoNotCallRevokesConsent(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	p := w.patient(t, "Erika Muster", "+491709999999", patients.ConsentGranted)
	appt := w.now.Add(48 * time.Hour)
	t1, err := w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: p.ID, ScenarioID: w.scen["reminder"], AppointmentAt: &appt}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	t2, err := w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: p.ID, ScenarioID: w.scen["confirmation"], AppointmentAt: &appt}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	w.queue(t, t1.ID)
	plan, err := w.engine.Begin(ctx, w.pr.TenantID, t1.ID)
	if err != nil || plan == nil {
		t.Fatal(plan, err)
	}
	if _, err := w.engine.ClaimAI(ctx, plan.TenantID, plan.AttemptID, "rtc_2"); err != nil {
		t.Fatal(err)
	}
	if err := w.engine.SaveResult(ctx, plan.TenantID, plan.AttemptID, tasks.Result{Outcome: scenarios.OutcomeDoNotCall, PatientVerified: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.engine.Finish(ctx, plan.TenantID, plan.AttemptID, tasks.AttemptCompleted, scenarios.OutcomeNoResult, "", false); err != nil {
		t.Fatal(err)
	}
	pat, _ := w.patients.Get(ctx, w.pr, p.ID)
	if pat.CallConsent != patients.ConsentRevoked {
		t.Fatalf("consent = %s, want revoked", pat.CallConsent)
	}
	hist, _ := w.patients.Consents(ctx, w.pr, p.ID)
	if len(hist) != 2 || hist[0].Status != "revoked" || hist[0].Source != "call" || hist[0].RecordedBy != nil {
		t.Fatalf("consent history: %+v", hist)
	}
	if got := w.task(t, t2.ID); got.Status != tasks.StatusCancelled {
		t.Fatalf("other task status %s, want cancelled", got.Status)
	}
	// New tasks are refused without consent.
	_, err = w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: p.ID, ScenarioID: w.scen["reminder"], AppointmentAt: &appt}, "", "")
	var apiErr *httpjson.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "no_consent" {
		t.Fatalf("create without consent: %v", err)
	}
}

func TestBeginChecksRules(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	appt := w.now.Add(72 * time.Hour)
	p := w.patient(t, "Hans Sonntag", "+491701111111", patients.ConsentGranted)

	// Created at night: the first attempt is planned for 08:00 right away.
	w.now = time.Date(2026, 12, 16, 5, 15, 0, 0, w.now.Location())
	night, _ := w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: p.ID, ScenarioID: w.scen["reminder"], AppointmentAt: &appt}, "", "")
	if want := time.Date(2026, 12, 16, 8, 0, 0, 0, w.now.Location()); night.NextAttemptAt == nil || !night.NextAttemptAt.Equal(want) {
		t.Fatalf("night task next_attempt_at = %v, want %v", night.NextAttemptAt, want)
	}
	if _, err := w.engine.Cancel(ctx, w.pr, night.ID, ""); err != nil {
		t.Fatal(err)
	}

	// Sunday: rescheduled to Monday 08:00, no attempt.
	w.now = time.Date(2026, 12, 16, 10, 0, 0, 0, w.now.Location())
	t1, _ := w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: p.ID, ScenarioID: w.scen["reminder"], AppointmentAt: &appt}, "", "")
	w.now = time.Date(2026, 12, 20, 11, 0, 0, 0, w.now.Location())
	w.queue(t, t1.ID)
	if plan, err := w.engine.Begin(ctx, w.pr.TenantID, t1.ID); plan != nil || err != nil {
		t.Fatalf("sunday: %v %v", plan, err)
	}
	got := w.task(t, t1.ID)
	if got.Status != tasks.StatusPending || got.Attempts != 0 || !got.NextAttemptAt.Equal(time.Date(2026, 12, 21, 8, 0, 0, 0, w.now.Location())) {
		t.Fatalf("sunday task: %+v", got)
	}

	// Consent revoked after the task was created: no call, staff informed.
	w.now = time.Date(2026, 12, 16, 10, 0, 0, 0, w.now.Location())
	if _, err := w.patients.SetConsent(ctx, w.pr, p.ID, patients.ConsentRevoked, "patient_request", ""); err != nil {
		t.Fatal(err)
	}
	if got := w.task(t, t1.ID); got.Status != tasks.StatusCancelled {
		t.Fatalf("revoking consent must cancel open tasks, got %s", got.Status)
	}

	// Number not in ALLOWED_NUMBERS (test phase): no call.
	q := w.patient(t, "Nicht Erlaubt", "+491702222222", patients.ConsentGranted)
	w.engine.Rules.AllowedNumbers = []string{"+491703333333"}
	t2, _ := w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: q.ID, ScenarioID: w.scen["reminder"], AppointmentAt: &appt}, "", "")
	w.queue(t, t2.ID)
	if plan, err := w.engine.Begin(ctx, w.pr.TenantID, t2.ID); plan != nil || err != nil {
		t.Fatalf("not allowed: %v %v", plan, err)
	}
	if got := w.task(t, t2.ID); got.Status != tasks.StatusFailed || deref(got.StaffReason) != "number_not_allowed" {
		t.Fatalf("not allowed task: %+v", got)
	}
}

func TestStaleAttemptKeepsSavedResult(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	appt := w.now.Add(30 * time.Hour)
	p := w.patient(t, "Stale Patient", "+491704444444", patients.ConsentGranted)
	task, _ := w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: p.ID, ScenarioID: w.scen["reminder"], AppointmentAt: &appt}, "", "")
	w.queue(t, task.ID)
	plan, _ := w.engine.Begin(ctx, w.pr.TenantID, task.ID)
	if _, err := w.engine.ClaimAI(ctx, plan.TenantID, plan.AttemptID, "rtc_3"); err != nil {
		t.Fatal(err)
	}
	if err := w.engine.SaveResult(ctx, plan.TenantID, plan.AttemptID, tasks.Result{Outcome: scenarios.OutcomeConfirmed, PatientVerified: true}); err != nil {
		t.Fatal(err)
	}
	// The api replica dies before finishing; the scheduler recovers the task.
	if _, err := w.admin.Exec(ctx, "UPDATE call_tasks SET status = 'queued' WHERE id = $1", task.ID); err != nil {
		t.Fatal(err)
	}
	if again, err := w.engine.Begin(ctx, w.pr.TenantID, task.ID); again != nil || err != nil {
		t.Fatalf("must not call again: %v %v", again, err)
	}
	if got := w.task(t, task.ID); got.Status != tasks.StatusCompleted || deref(got.Outcome) != "confirmed" {
		t.Fatalf("recovered task: %+v", got)
	}
}

func TestMessageScenarioNeedsMessage(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	p := w.patient(t, "Hanna Bergen", "+491705555555", patients.ConsentGranted)
	_, err := w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: p.ID, ScenarioID: w.scen["message"]}, "", "")
	var apiErr *httpjson.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "invalid_message" {
		t.Fatalf("got %v", err)
	}
	msg := "Ihre Laborergebnisse sind da, bitte rufen Sie die Praxis an."
	task, err := w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: p.ID, ScenarioID: w.scen["message"], Message: &msg}, "", "")
	if err != nil || deref(task.Message) != msg {
		t.Fatalf("message task: %+v %v", task, err)
	}
	w.queue(t, task.ID)
	plan, _ := w.engine.Begin(ctx, w.pr.TenantID, task.ID)
	cc, err := w.engine.ClaimAI(ctx, plan.TenantID, plan.AttemptID, "rtc_4")
	if err != nil || cc.Message != msg {
		t.Fatalf("call context message: %q %v", cc.Message, err)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestDialAllowlist(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	appt := w.now.Add(30 * time.Hour)
	w.engine.Rules.RestrictDialing = true

	begin := func(phone string) (*tasks.DialPlan, tasks.Task) {
		t.Helper()
		p := w.patient(t, "Tester "+phone, phone, patients.ConsentGranted)
		task, err := w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: p.ID, ScenarioID: w.scen["reminder"], AppointmentAt: &appt}, "", "")
		if err != nil {
			t.Fatal(err)
		}
		w.queue(t, task.ID)
		plan, err := w.engine.Begin(ctx, w.pr.TenantID, task.ID)
		if err != nil {
			t.Fatal(err)
		}
		return plan, w.task(t, task.ID)
	}

	// Restricted and not on the list: no call.
	if plan, got := begin("+491705550001"); plan != nil || deref(got.StaffReason) != "number_not_allowed" {
		t.Fatalf("unlisted number: %v %+v", plan, got)
	}

	// Allowed by the operator (any spelling): dialled without a restart.
	n, err := tasks.AllowNumber(ctx, w.admin, w.engine.Keys, "0170 555 0002", "Tester Dr. K.")
	if err != nil || n != "+491705550002" {
		t.Fatalf("allow: %q %v", n, err)
	}
	plan, got := begin("+491705550002")
	if plan == nil || plan.To != "+491705550002" {
		t.Fatalf("allowlisted number not dialled: %+v", got)
	}
	if _, err := tasks.AllowNumber(ctx, w.admin, w.engine.Keys, "+4312345678", ""); !errors.Is(err, tasks.ErrInvalidNumber) {
		t.Fatalf("foreign number must be refused, got %v", err)
	}
	list, err := tasks.ListAllowed(ctx, w.admin)
	if err != nil || len(list) != 1 || list[0].Label != "Tester Dr. K." {
		t.Fatalf("list: %+v %v", list, err)
	}

	// A practice the operator trusts may call every one of its patients.
	if _, err := tasks.SetTrustedDialing(ctx, w.admin, "praxis-test", true); err != nil {
		t.Fatal(err)
	}
	if plan, got := begin("+491705550003"); plan == nil {
		t.Fatalf("trusted practice: unlisted number not dialled: %+v", got)
	}
	if _, err := w.admin.Exec(ctx, "UPDATE call_tasks SET status = 'completed' WHERE status = 'in_progress'"); err != nil {
		t.Fatal(err)
	}
	if _, err := tasks.SetTrustedDialing(ctx, w.admin, "praxis-test", false); err != nil {
		t.Fatal(err)
	}
	// The api role cannot make its own practice trusted.
	if _, err := w.engine.DB.Exec(ctx, "UPDATE tenants SET trusted_dialing = true"); err == nil {
		t.Fatal("app_rw must not change trusted_dialing")
	}

	// Removed again: the next task for the same person is not dialled.
	if ok, err := tasks.DisallowNumber(ctx, w.admin, w.engine.Keys, "+491705550002"); !ok || err != nil {
		t.Fatalf("disallow: %v %v", ok, err)
	}
	if _, err := w.admin.Exec(ctx, "UPDATE call_tasks SET status = 'completed' WHERE id = $1", got.ID); err != nil {
		t.Fatal(err)
	}
	again, err := w.engine.Create(ctx, w.pr, tasks.CreateInput{PatientID: got.Patient.ID, ScenarioID: w.scen["reminder"], AppointmentAt: &appt}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	w.queue(t, again.ID)
	if plan, err := w.engine.Begin(ctx, w.pr.TenantID, again.ID); plan != nil || err != nil {
		t.Fatalf("removed number dialled: %v %v", plan, err)
	}
}

func TestScenarioScriptUpdate(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	repo := &scenarios.Repo{DB: w.engine.DB}
	id := w.scen["reminder"]
	g := "Hallo, hier ist die KI {praxis}. Ist dort {patient}?"
	s, err := repo.Update(ctx, w.pr, id, scenarios.Patch{Script: &scenarios.ScriptPatch{Greeting: &g}}, "")
	if err != nil || s.Definition.Script.Greeting != g || s.Definition.Script.Request != scenarios.DefaultScript(s.Kind).Request {
		t.Fatalf("update: %+v %v", s.Definition.Script, err)
	}
	// Empty string restores the default wording.
	empty := ""
	s, err = repo.Update(ctx, w.pr, id, scenarios.Patch{Script: &scenarios.ScriptPatch{Greeting: &empty}}, "")
	if err != nil || s.Definition.Script.Greeting != scenarios.DefaultScript(s.Kind).Greeting {
		t.Fatalf("reset: %+v %v", s.Definition.Script, err)
	}
	bad := "Guten Tag, Ihre Praxis."
	if _, err := repo.Update(ctx, w.pr, id, scenarios.Patch{Script: &scenarios.ScriptPatch{Greeting: &bad}}, ""); err == nil {
		t.Fatal("a greeting without AI notice must be refused")
	}
}
