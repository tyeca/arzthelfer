package calls

import (
	"strings"
	"testing"
	"time"
)

func TestFormatGermanDate(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Berlin")
	d := time.Date(2026, 12, 16, 10, 30, 0, 0, loc)
	if got := formatGermanDate(d); got != "Mittwoch, 16. Dezember um 10:30 Uhr" {
		t.Fatalf("got %q", got)
	}
}

func TestReminderInstructions(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Berlin")
	r := Request{
		PatientName:   "Max Mustermann",
		PracticeName:  "Arztpraxis Müller",
		AppointmentAt: time.Date(2026, 12, 16, 9, 30, 0, 0, time.UTC), // 10:30 Berlin
	}
	s := reminderInstructions(r, loc, time.Date(2026, 12, 15, 12, 0, 0, 0, loc))
	for _, want := range []string{"Arztpraxis Müller", "Max Mustermann", "16. Dezember um 10:30 Uhr", "Heute ist Dienstag, 15. Dezember.", outcomeToolName} {
		if !strings.Contains(s, want) {
			t.Errorf("instructions missing %q", want)
		}
	}
}

func TestMessageInstructions(t *testing.T) {
	r := Request{Scenario: ScenarioMessage, PatientName: "Hanna Bergen", Message: "Ihre Idee wird Wirklichkeit."}
	s := instructionsFor(r, time.UTC, time.Now())
	for _, want := range []string{"Arzthelfer AI", "Spreche ich mit Hanna Bergen?", identityToolName, outcomeToolName} {
		if !strings.Contains(s, want) {
			t.Errorf("instructions missing %q", want)
		}
	}
	if strings.Contains(s, "Termin am") {
		t.Error("message scenario must not mention an appointment")
	}
}

func TestDeliverMessageResponse(t *testing.T) {
	ev := deliverMessageResponse(Request{Message: " Ihre Idee wird Wirklichkeit. "})
	instr := ev["response"].(map[string]any)["instructions"].(string)
	if ev["type"] != "response.create" || !strings.Contains(instr, "Ihre Idee wird Wirklichkeit.") {
		t.Fatalf("unexpected event: %v", ev)
	}
}

func TestToolsFor(t *testing.T) {
	if n := len(toolsFor(Request{})); n != 1 {
		t.Fatalf("reminder tools = %d, want 1", n)
	}
	if n := len(toolsFor(Request{Scenario: ScenarioMessage})); n != 2 {
		t.Fatalf("message tools = %d, want 2", n)
	}
}
