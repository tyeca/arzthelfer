package calls

import (
	"strings"
	"testing"
	"time"

	"github.com/tyeca/arzthelfer/internal/modules/scenarios"
	"github.com/tyeca/arzthelfer/internal/modules/tasks"
)

func ctxFor(kind, lang string) tasks.CallContext {
	loc, _ := time.LoadLocation("Europe/Berlin")
	appt := time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC) // 10:30 Berlin
	return tasks.CallContext{
		PracticeName: "Hausarztpraxis Dr. Sommer", Location: loc, PatientName: "Max Mustermann", Language: lang,
		Scenario: scenarios.Scenario{Kind: kind}, AppointmentAt: &appt, Message: "Ihre Unterlagen liegen bereit.",
	}
}

func TestFormatGermanDate(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Berlin")
	if got := formatGermanDate(time.Date(2026, 12, 16, 10, 30, 0, 0, loc)); got != "Mittwoch, 16. Dezember um 10:30 Uhr" {
		t.Fatalf("got %q", got)
	}
}

func TestInstructionsAllKinds(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	must := []string{
		"der Hausarztpraxis Dr. Sommer", "Ich bin ein KI-Assistent", "Spreche ich mit Max Mustermann?",
		"KEINE Details", "voicemail", "language_barrier", "do_not_call", "112", outcomeToolName, "Heute ist Mittwoch, 16. Dezember.",
	}
	// The concern (with the appointment) is handed out only after the
	// identity check, never in the instructions.
	request := map[string]string{
		scenarios.KindReminder:     "Termin am Donnerstag, 17. Dezember um 10:30 Uhr erinnern",
		scenarios.KindConfirmation: "um den Termin zu bestätigen",
		scenarios.KindCancellation: "absagen",
		scenarios.KindCallback:     "zurückrufen",
		scenarios.KindMessage:      "Ihre Unterlagen liegen bereit.",
	}
	for _, kind := range scenarios.Kinds {
		c := ctxFor(kind, "de")
		s := Instructions(c, now)
		for _, want := range append(must, identityToolName) {
			if !strings.Contains(s, want) {
				t.Errorf("%s: instructions miss %q", kind, want)
			}
		}
		if strings.Contains(s, "17. Dezember") {
			t.Errorf("%s: the appointment must not be in the instructions", kind)
		}
		if r := RequestText(c); !strings.Contains(r, request[kind]) {
			t.Errorf("%s: request %q misses %q", kind, r, request[kind])
		}
	}
	if s := Instructions(ctxFor(scenarios.KindMessage, "de"), now); strings.Contains(s, "Unterlagen") {
		t.Error("the message must not be in the system prompt (it is spoken only after the identity check)")
	}
}

func TestLanguageFallback(t *testing.T) {
	now := time.Now()
	if s := Instructions(ctxFor(scenarios.KindReminder, "tr"), now); !strings.Contains(s, "Doktorunuzun muayenehanesi sizi geri arayacak") {
		t.Error("turkish fallback missing")
	}
	if s := Instructions(ctxFor(scenarios.KindReminder, "xx"), now); !strings.Contains(s, "Your doctor's practice will call you back") {
		t.Error("english default fallback missing")
	}
}

func TestToolsOutcomesPerKind(t *testing.T) {
	enum := func(kind string) []string {
		params := Tools(kind)[0].Parameters
		return params["properties"].(map[string]any)["outcome"].(map[string]any)["enum"].([]string)
	}
	if e := enum(scenarios.KindMessage); e[0] != scenarios.OutcomeMessageDelivered || contains(e, scenarios.OutcomeConfirmed) {
		t.Fatalf("message outcomes: %v", e)
	}
	for _, kind := range scenarios.Kinds {
		e := enum(kind)
		for _, must := range []string{"language_barrier", "do_not_call", "wrong_person", "voicemail", "needs_staff"} {
			if !contains(e, must) {
				t.Errorf("%s: outcome %s missing", kind, must)
			}
		}
		if contains(e, "no_answer") {
			t.Errorf("%s: system outcome offered to the model", kind)
		}
	}
	for _, k := range scenarios.Kinds {
		if n := len(Tools(k)); n != 2 {
			t.Fatalf("%s: tools = %d (outcome + identity check)", k, n)
		}
	}
	if !validOutcome(scenarios.KindReminder, "confirmed") || validOutcome(scenarios.KindMessage, "confirmed") {
		t.Fatal("validOutcome")
	}
}

func TestPracticeLabel(t *testing.T) {
	for in, want := range map[string]string{
		"Hausarztpraxis Dr. Sommer": "der Hausarztpraxis Dr. Sommer",
		"Praxis Müller":             "der Praxis Müller",
		"Dr. Müller":                "der Praxis Dr. Müller",
	} {
		if got := practiceLabel(in); got != want {
			t.Errorf("practiceLabel(%q) = %q", in, got)
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestCustomScriptAndLanguages(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	c := ctxFor(scenarios.KindReminder, "ru")
	c.Scenario.Definition.Script = scenarios.Script{
		Greeting: "Hallo, hier spricht die KI-Assistenz {praxis}. Ist dort {patient}?",
		Request:  "Morgen, {termin}, ist Ihr Termin. Passt das?",
		Closing:  "Schönen Tag noch!",
	}
	s := Instructions(c, now)
	for _, want := range []string{
		"Hallo, hier spricht die KI-Assistenz der Hausarztpraxis Dr. Sommer. Ist dort Max Mustermann?",
		"Schönen Tag noch!",
		"Beginne das Gespräch auf Russisch.",
		"Deutsch, Englisch, Russisch und Türkisch",
		"summary im Werkzeug schreibst du immer auf Deutsch",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("instructions miss %q", want)
		}
	}
	if strings.Contains(s, "{") {
		t.Error("unfilled placeholder in instructions")
	}
	if r := RequestText(c); r != "Morgen, Donnerstag, 17. Dezember um 10:30 Uhr, ist Ihr Termin. Passt das?" {
		t.Errorf("request: %q", r)
	}
	// Unsupported preferred language: start in German, fallback sentence in that language.
	s = Instructions(ctxFor(scenarios.KindReminder, "pl"), now)
	if !strings.Contains(s, "Beginne das Gespräch auf Deutsch.") || !strings.Contains(s, "Gabinet lekarski") {
		t.Error("polish patient: must start in German with the Polish fallback sentence")
	}
}

func TestIdentityDoubt(t *testing.T) {
	now := time.Now()
	st := &session{}
	if st.identityDoubt("", now) == "" {
		t.Error("empty confirming words must be refused")
	}
	if st.identityDoubt("Нет", now) == "" || st.identityDoubt("Nein, falsch verbunden", now) == "" {
		t.Error("negative confirming words must be refused")
	}
	if st.identityDoubt("Да, это я", now) != "" || st.identityDoubt("Ja, am Apparat", now) != "" || st.identityDoubt("Evet", now) != "" {
		t.Error("clear yes must pass")
	}
	// The model says "yes", the transcription of the latest answer says "No".
	st.transcript = []tasks.TranscriptLine{{Role: "assistant", Text: "Spreche ich mit Max?", At: now.Add(-5 * time.Second)}, {Role: "patient", Text: "No.", At: now.Add(-1 * time.Second)}}
	if st.identityDoubt("Да", now) == "" {
		t.Error("transcribed 'No' must block the confirmation")
	}
	// After a refusal only newer answers count.
	st.identityRefusedAt = now
	if st.identityDoubt("Да", now.Add(3*time.Second)) != "" {
		t.Error("an old 'No' must not block the re-confirmation")
	}
	// Old answers (more than 20 s) are ignored.
	st = &session{transcript: []tasks.TranscriptLine{{Role: "patient", Text: "nein", At: now.Add(-time.Minute)}}}
	if st.identityDoubt("ja", now) != "" {
		t.Error("an answer from a minute ago must not count")
	}
}
