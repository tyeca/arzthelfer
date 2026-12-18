// Package scenarios: what a call is about. Every practice gets the default
// scenarios (reminder, confirmation, cancellation, callback, message); the
// practice admin can switch them on and off and tune retries. The spoken
// script for each kind lives in the calls module, so the legally required
// parts (AI disclosure, identity check before details) cannot be edited away.
package scenarios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tyeca/arzthelfer/internal/modules/auth"
	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/httpjson"
	"github.com/tyeca/arzthelfer/internal/platform/httpserver"
)

// Settings tune how a scenario is executed.
type Settings struct {
	// RetryMinutes[i] is the pause after the (i+1)-th unsuccessful attempt
	// (no answer, busy, voicemail). The last value repeats.
	RetryMinutes []int `json:"retry_minutes"`
}

// Definition describes the scenario for the panel and settings for the engine.
type Definition struct {
	Goal            string   `json:"goal"`
	Greeting        string   `json:"greeting"`
	Questions       []string `json:"questions"`
	Handoff         string   `json:"handoff"`
	AllowedOutcomes []string `json:"allowed_outcomes"`
	Settings        Settings `json:"settings"`
	// Script: what the assistant says, as the practice wrote it (German;
	// the assistant says it in the call language). Empty fields use
	// DefaultScript. The API always returns the effective texts.
	Script Script `json:"script"`
}

// Script is the editable wording of a call. Placeholders: {praxis} (e.g.
// "der Hausarztpraxis Dr. Müller"), {patient} (full name), {termin}
// (appointment date and time, only in Request).
type Script struct {
	Greeting string `json:"greeting"` // first sentence; must say it is a KI-Assistent
	Request  string `json:"request"`  // the actual concern, only after the identity check
	Closing  string `json:"closing"`  // goodbye
}

// DefaultScript is the built-in wording of a scenario kind.
func DefaultScript(kind string) Script {
	s := Script{
		Greeting: "Guten Tag, hier ist der virtuelle Telefonassistent {praxis}. Ich bin ein KI-Assistent. Spreche ich mit {patient}?",
		Closing:  "Vielen Dank, auf Wiederhören.",
	}
	switch kind {
	case KindConfirmation:
		s.Request = "Sie haben am {termin} einen Termin in der Praxis. Ich rufe an, um den Termin zu bestätigen. Kommen Sie zu diesem Termin?"
	case KindCancellation:
		s.Request = "Leider muss die Praxis Ihren Termin am {termin} absagen. Das tut uns leid."
	case KindCallback:
		s.Request = "Die Praxis möchte Sie gern zurückrufen. Wann sind Sie in den nächsten Tagen gut erreichbar?"
	case KindMessage:
		s.Request = "" // the message itself comes with each task
	default:
		s.Request = "Ich möchte Sie an Ihren Termin am {termin} erinnern. Können Sie den Termin wahrnehmen?"
	}
	return s
}

// withDefaults fills empty script fields with the built-in wording.
func (s Script) withDefaults(kind string) Script {
	d := DefaultScript(kind)
	if strings.TrimSpace(s.Greeting) == "" {
		s.Greeting = d.Greeting
	}
	if strings.TrimSpace(s.Request) == "" || kind == KindMessage {
		s.Request = d.Request
	}
	if strings.TrimSpace(s.Closing) == "" {
		s.Closing = d.Closing
	}
	return s
}

// ScriptPatch: a nil field stays, an empty string restores the default.
type ScriptPatch struct {
	Greeting *string `json:"greeting"`
	Request  *string `json:"request"`
	Closing  *string `json:"closing"`
}

const maxScriptLen = 600

var (
	placeholderRe = regexp.MustCompile(`\{[^{}]*\}`)
	aiNoticeRe    = regexp.MustCompile(`(?i)\b(ki|künstliche[nr]? intelligenz)\b`)
)

// validateScriptText checks one text; allowed lists the placeholders it may use.
func validateScriptText(field, text string, allowed ...string) error {
	if utf8.RuneCountInString(text) > maxScriptLen {
		return httpjson.Errf(http.StatusUnprocessableEntity, "invalid_script", "%s: at most %d characters", field, maxScriptLen)
	}
	for _, ph := range placeholderRe.FindAllString(text, -1) {
		if !slices.Contains(allowed, ph) {
			return httpjson.Errf(http.StatusUnprocessableEntity, "invalid_script_placeholder", "%s: placeholder %s is not allowed here", field, ph)
		}
	}
	return nil
}

func (in *ScriptPatch) validate(kind string) error {
	if in == nil {
		return nil
	}
	if in.Greeting != nil && strings.TrimSpace(*in.Greeting) != "" {
		g := *in.Greeting
		if err := validateScriptText("greeting", g, "{praxis}", "{patient}"); err != nil {
			return err
		}
		// EU AI Act Art. 50(1): the callee must hear at once that this is an AI.
		if !aiNoticeRe.MatchString(g) {
			return httpjson.Errf(http.StatusUnprocessableEntity, "script_needs_ai_notice", "greeting must say that the caller is a KI-Assistent")
		}
	}
	if in.Request != nil {
		if kind == KindMessage && strings.TrimSpace(*in.Request) != "" {
			return httpjson.Errf(http.StatusUnprocessableEntity, "invalid_script", "the message scenario takes its text from each task")
		}
		if err := validateScriptText("request", *in.Request, "{praxis}", "{patient}", "{termin}"); err != nil {
			return err
		}
	}
	if in.Closing != nil {
		if err := validateScriptText("closing", *in.Closing, "{praxis}", "{patient}"); err != nil {
			return err
		}
	}
	return nil
}

// Scenario is the API representation.
type Scenario struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Version     int        `json:"version"`
	Name        string     `json:"name"`
	Kind        string     `json:"kind"`
	Active      bool       `json:"active"`
	MaxAttempts int        `json:"max_attempts"`
	Definition  Definition `json:"definition"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// DefaultRetryMinutes: 30 min, 2 h, then 4 h between attempts.
var DefaultRetryMinutes = []int{30, 120, 240}

// RetryDelay returns the pause after attempt number n (1-based).
func (s Settings) RetryDelay(n int) time.Duration {
	list := s.RetryMinutes
	if len(list) == 0 {
		list = DefaultRetryMinutes
	}
	i := min(max(n-1, 0), len(list)-1)
	return time.Duration(list[i]) * time.Minute
}

// Defaults are the scenarios every practice starts with.
func Defaults() []Scenario {
	def := func(kind, goal, greeting, handoff string, questions ...string) Definition {
		return Definition{Goal: goal, Greeting: greeting, Questions: questions, Handoff: handoff,
			AllowedOutcomes: AllowedOutcomes(kind), Settings: Settings{RetryMinutes: DefaultRetryMinutes}}
	}
	greeting := "Guten Tag, hier ist der virtuelle Telefonassistent der Praxis. Spreche ich mit …?"
	handoff := "Medizinische Fragen, Beschwerden und alles außerhalb des Anrufs gibt der Assistent an das Praxisteam weiter."
	return []Scenario{
		{Key: "reminder", Name: "Terminerinnerung", Kind: KindReminder, Active: true, MaxAttempts: 3,
			Definition: def(KindReminder, "An einen Termin erinnern und fragen, ob er wahrgenommen wird.", greeting, handoff,
				"Können Sie den Termin wahrnehmen?", "Soll die Praxis Sie für einen neuen Termin zurückrufen?")},
		{Key: "confirmation", Name: "Terminbestätigung", Kind: KindConfirmation, Active: true, MaxAttempts: 3,
			Definition: def(KindConfirmation, "Einen Termin verbindlich bestätigen lassen.", greeting, handoff,
				"Bestätigen Sie den Termin?")},
		{Key: "cancellation", Name: "Terminabsage", Kind: KindCancellation, Active: true, MaxAttempts: 4,
			Definition: def(KindCancellation, "Mitteilen, dass die Praxis einen Termin absagen muss, und einen Rückruf für einen neuen Termin anbieten.", greeting, handoff,
				"Möchten Sie, dass die Praxis Sie für einen neuen Termin zurückruft?", "Wann sind Sie gut erreichbar?")},
		{Key: "callback", Name: "Rückrufbitte", Kind: KindCallback, Active: true, MaxAttempts: 3,
			Definition: def(KindCallback, "Ausrichten, dass die Praxis um Rückruf bittet, und eine passende Zeit erfragen.", greeting, handoff,
				"Wann können wir Sie gut erreichen?")},
		{Key: "message", Name: "Persönliche Nachricht", Kind: KindMessage, Active: true, MaxAttempts: 2,
			Definition: def(KindMessage, "Eine kurze, nicht medizinische Nachricht der Praxis überbringen.", greeting, handoff)},
	}
}

// EnsureDefaults creates the default scenarios that a practice does not have yet.
func EnsureDefaults(ctx context.Context, db database.TxBeginner, tenantID string) error {
	return database.WithTenant(ctx, db, tenantID, func(tx pgx.Tx) error {
		for _, s := range Defaults() {
			b, _ := json.Marshal(s.Definition)
			if _, err := tx.Exec(ctx, `
				INSERT INTO scenarios (tenant_id, key, version, name, kind, definition, active, max_attempts)
				VALUES ($1, $2, 1, $3, $4, $5, $6, $7)
				ON CONFLICT (tenant_id, key, version) DO NOTHING`,
				tenantID, s.Key, s.Name, s.Kind, b, s.Active, s.MaxAttempts); err != nil {
				return fmt.Errorf("scenario %s: %w", s.Key, err)
			}
		}
		return nil
	})
}

// Repo reads and updates scenarios.
type Repo struct {
	DB  *pgxpool.Pool
	Log *slog.Logger
}

const selectCols = "id, key, version, name, kind, active, max_attempts, definition, updated_at"

// Scan reads a scenario row (columns as selectCols).
func Scan(row pgx.Row) (Scenario, error) {
	var s Scenario
	var def []byte
	if err := row.Scan(&s.ID, &s.Key, &s.Version, &s.Name, &s.Kind, &s.Active, &s.MaxAttempts, &def, &s.UpdatedAt); err != nil {
		return s, err
	}
	_ = json.Unmarshal(def, &s.Definition)
	if s.Definition.AllowedOutcomes == nil {
		s.Definition.AllowedOutcomes = AllowedOutcomes(s.Kind)
	}
	if s.Definition.Questions == nil {
		s.Definition.Questions = []string{}
	}
	s.Definition.Script = s.Definition.Script.withDefaults(s.Kind)
	return s, nil
}

// GetTx loads one scenario inside a tenant transaction.
func GetTx(ctx context.Context, tx pgx.Tx, id string) (Scenario, error) {
	return Scan(tx.QueryRow(ctx, "SELECT "+selectCols+" FROM scenarios WHERE id = $1", id))
}

// List returns the practice's scenarios.
func (r *Repo) List(ctx context.Context, p auth.Principal) ([]Scenario, error) {
	out := []Scenario{}
	err := database.WithTenant(ctx, r.DB, p.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+selectCols+" FROM scenarios ORDER BY active DESC, name, version DESC")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			s, err := Scan(rows)
			if err != nil {
				return err
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	return out, err
}

// Get returns one scenario.
func (r *Repo) Get(ctx context.Context, p auth.Principal, id string) (Scenario, error) {
	var s Scenario
	err := database.WithTenant(ctx, r.DB, p.TenantID, func(tx pgx.Tx) error {
		var err error
		s, err = GetTx(ctx, tx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return s, httpjson.ErrNotFound
	}
	return s, err
}

// Patch is what a practice admin may change.
type Patch struct {
	Active       *bool        `json:"active"`
	MaxAttempts  *int         `json:"max_attempts"`
	RetryMinutes *[]int       `json:"retry_minutes"`
	Script       *ScriptPatch `json:"script"`
}

// Update applies a patch.
func (r *Repo) Update(ctx context.Context, p auth.Principal, id string, in Patch, clientIP string) (Scenario, error) {
	if in.MaxAttempts != nil && (*in.MaxAttempts < 1 || *in.MaxAttempts > 10) {
		return Scenario{}, httpjson.Errf(http.StatusUnprocessableEntity, "invalid_max_attempts", "max_attempts must be between 1 and 10")
	}
	if in.RetryMinutes != nil {
		if len(*in.RetryMinutes) == 0 || len(*in.RetryMinutes) > 10 {
			return Scenario{}, httpjson.Errf(http.StatusUnprocessableEntity, "invalid_retry_minutes", "retry_minutes needs 1 to 10 values")
		}
		for _, m := range *in.RetryMinutes {
			if m < 5 || m > 7*24*60 {
				return Scenario{}, httpjson.Errf(http.StatusUnprocessableEntity, "invalid_retry_minutes", "each retry pause must be between 5 minutes and 7 days")
			}
		}
	}
	var s Scenario
	err := database.WithTenant(ctx, r.DB, p.TenantID, func(tx pgx.Tx) error {
		var err error
		if s, err = Scan(tx.QueryRow(ctx, "SELECT "+selectCols+" FROM scenarios WHERE id = $1 FOR UPDATE", id)); err != nil {
			return err
		}
		if in.Active != nil {
			s.Active = *in.Active
		}
		if in.MaxAttempts != nil {
			s.MaxAttempts = *in.MaxAttempts
		}
		if in.RetryMinutes != nil {
			s.Definition.Settings.RetryMinutes = *in.RetryMinutes
		}
		if err := in.Script.validate(s.Kind); err != nil {
			return err
		}
		// Store only texts that differ from the built-in wording, so better
		// defaults later reach every practice that did not change them.
		stored := s.Definition.Script
		d := DefaultScript(s.Kind)
		if in.Script != nil {
			if in.Script.Greeting != nil {
				stored.Greeting = strings.TrimSpace(*in.Script.Greeting)
			}
			if in.Script.Request != nil {
				stored.Request = strings.TrimSpace(*in.Script.Request)
			}
			if in.Script.Closing != nil {
				stored.Closing = strings.TrimSpace(*in.Script.Closing)
			}
		}
		if stored.Greeting == d.Greeting {
			stored.Greeting = ""
		}
		if stored.Request == d.Request {
			stored.Request = ""
		}
		if stored.Closing == d.Closing {
			stored.Closing = ""
		}
		s.Definition.Script = stored
		def, _ := json.Marshal(s.Definition)
		if s, err = Scan(tx.QueryRow(ctx, "UPDATE scenarios SET active = $2, max_attempts = $3, definition = $4 WHERE id = $1 RETURNING "+selectCols,
			id, s.Active, s.MaxAttempts, def)); err != nil {
			return err
		}
		return auth.Audit(ctx, tx, p, "scenario.update", "scenario", id, clientIP, map[string]any{"active": s.Active, "max_attempts": s.MaxAttempts, "script_changed": in.Script != nil})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return s, httpjson.ErrNotFound
	}
	return s, err
}

// Routes mounts /v1/scenarios (r must require a session).
func (r *Repo) Routes(rt chi.Router) {
	h := func(f httpjson.HandlerFunc) http.HandlerFunc { return httpjson.Handle(r.Log, f) }
	rt.Get("/v1/scenarios", h(func(w http.ResponseWriter, req *http.Request) error {
		p, _ := auth.FromContext(req.Context())
		list, err := r.List(req.Context(), p)
		if err != nil {
			return err
		}
		httpjson.Write(w, http.StatusOK, httpjson.Page[Scenario]{Items: list})
		return nil
	}))
	rt.Get("/v1/scenarios/{id}", h(func(w http.ResponseWriter, req *http.Request) error {
		id, err := httpjson.PathUUID(req, "id")
		if err != nil {
			return err
		}
		p, _ := auth.FromContext(req.Context())
		s, err := r.Get(req.Context(), p, id)
		if err != nil {
			return err
		}
		httpjson.Write(w, http.StatusOK, s)
		return nil
	}))
	rt.With(auth.RequireRole(auth.RolePracticeAdmin)).Patch("/v1/scenarios/{id}", h(func(w http.ResponseWriter, req *http.Request) error {
		id, err := httpjson.PathUUID(req, "id")
		if err != nil {
			return err
		}
		var in Patch
		if err := httpjson.Decode(w, req, &in); err != nil {
			return err
		}
		p, _ := auth.FromContext(req.Context())
		s, err := r.Update(req.Context(), p, id, in, httpserver.ClientIP(req))
		if err != nil {
			return err
		}
		httpjson.Write(w, http.StatusOK, s)
		return nil
	}))
}
