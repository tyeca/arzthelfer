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
	specific := map[string]string{
		scenarios.KindReminder:     "Termin am Donnerstag, 17. Dezember um 10:30 Uhr erinnern",
		scenarios.KindConfirmation: "um den Termin zu bestätigen",
		scenarios.KindCancellation: "absagen",
		scenarios.KindCallback:     "zurückrufen",
		scenarios.KindMessage:      identityToolName,
	}
	for _, kind := range scenarios.Kinds {
		s := Instructions(ctxFor(kind, "de"), now)
		for _, want := range append(must, specific[kind]) {
			if !strings.Contains(s, want) {
				t.Errorf("%s: instructions miss %q", kind, want)
			}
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
	if n := len(Tools(scenarios.KindMessage)); n != 2 {
		t.Fatalf("message tools = %d", n)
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
		"Morgen, Donnerstag, 17. Dezember um 10:30 Uhr, ist Ihr Termin. Passt das?",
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
	// Unsupported preferred language: start in German, fallback sentence in that language.
	s = Instructions(ctxFor(scenarios.KindReminder, "pl"), now)
	if !strings.Contains(s, "Beginne das Gespräch auf Deutsch.") || !strings.Contains(s, "Gabinet lekarski") {
		t.Error("polish patient: must start in German with the Polish fallback sentence")
	}
}
