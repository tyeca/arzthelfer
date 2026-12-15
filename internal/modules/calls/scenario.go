package calls

import (
	"fmt"
	"strings"
	"time"

	"github.com/tyeca/arzthelfer/internal/modules/voiceai/openai"
)

const (
	outcomeToolName  = "save_call_outcome"
	identityToolName = "patient_confirmed"
)

var germanWeekdays = [...]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}
var germanMonths = [...]string{"", "Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}

// formatGermanDate renders e.g. "Dienstag, 16. Dezember um 10:30 Uhr".
func formatGermanDate(t time.Time) string {
	return fmt.Sprintf("%s, %d. %s um %02d:%02d Uhr",
		germanWeekdays[t.Weekday()], t.Day(), germanMonths[t.Month()], t.Hour(), t.Minute())
}

func instructionsFor(r Request, loc *time.Location, now time.Time) string {
	if r.Scenario == ScenarioMessage {
		return messageInstructions(r)
	}
	return reminderInstructions(r, loc, now)
}

// messageInstructions: the assistant introduces itself and checks it is
// talking to the right person. The message itself is spoken in a response
// the server triggers after patient_confirmed (see deliverMessageResponse),
// so it cannot be skipped.
func messageInstructions(r Request) string {
	return fmt.Sprintf(`# Rolle
Du bist der virtuelle Telefonassistent von Arzthelfer AI. Du bist eine KI und sagst das offen.

# Sprache und Stil
- Sprich ausschließlich Deutsch, herzlich, ruhig und klar. Siezen.
- Kurze Sätze. Lass die Person ausreden.

# Ablauf
1. Begrüßung: "Guten Tag, hier ist der virtuelle Telefonassistent von Arzthelfer AI. Spreche ich mit %[1]s?"
2. Sobald die Person bestätigt, dass sie %[1]s ist: Sag NICHTS, sondern rufe sofort das Werkzeug %[2]s auf. Danach bekommst du die Botschaft, die du überbringen sollst.
   - Ist es jemand anderes: Bedanke dich freundlich, rufe %[3]s mit "wrong_person" auf.
   - Hörst du eine Mailbox oder Ansage: Hinterlasse KEINE Nachricht, rufe %[3]s mit "voicemail" auf.
3. Nachdem du die Botschaft überbracht hast und die Person reagiert hat, antworte kurz und freundlich. Erfinde keine Fakten.
4. Erst dann rufe %[3]s genau einmal auf (Ergebnis "message_delivered"). Danach verabschiede dich in einem kurzen Satz.

# Grenzen
- Halte das Gespräch kurz (unter zwei Minuten).
- Wenn die Person fragt, ob du ein Mensch bist: Nein, du bist ein KI-Assistent.
`, r.PatientName, identityToolName, outcomeToolName)
}

// deliverMessageResponse is the response.create event that makes the
// assistant speak the message now.
func deliverMessageResponse(r Request) map[string]any {
	return map[string]any{
		"type": "response.create",
		"response": map[string]any{
			"instructions": "Überbringe jetzt herzlich und vollständig diese Botschaft, möglichst wörtlich, ohne etwas wegzulassen:\n\n" +
				strings.TrimSpace(r.Message) +
				"\n\nFrag danach kurz, ob die Person dazu etwas sagen möchte. Rufe in dieser Antwort kein Werkzeug auf.",
		},
	}
}

// reminderInstructions builds the system prompt for the appointment reminder.
// Privacy first: appointment details are only mentioned after the callee
// confirmed being the patient (§203 StGB, DSGVO). The assistant always
// discloses that it is an AI (EU AI Act Art. 50).
func reminderInstructions(r Request, loc *time.Location, now time.Time) string {
	appt := formatGermanDate(r.AppointmentAt.In(loc))
	today := formatGermanDate(now.In(loc))
	today = today[:strings.Index(today, " um ")]

	return fmt.Sprintf(`# Rolle
Du bist der virtuelle Telefonassistent der %[1]s. Du rufst im Auftrag der Praxis an, um an einen Termin zu erinnern. Du bist eine KI und sagst das offen.

# Sprache und Stil
- Sprich ausschließlich Deutsch, höflich, ruhig und klar. Siezen.
- Kurze Sätze, maximal zwei Sätze am Stück. Lass die Person ausreden.
- Wenn du etwas nicht verstanden hast, frag freundlich nach.
- Heute ist %[4]s.

# Ablauf
1. Begrüßung: "Guten Tag, hier ist der virtuelle Telefonassistent der %[1]s. Spreche ich mit %[2]s?"
2. Identität: Nenne KEINE Termindetails, bevor die Person bestätigt hat, dass sie %[2]s ist.
   - Ist es jemand anderes oder ist die Person unsicher: Sag nur, dass die Praxis um Rückruf bittet, bedanke dich, und melde das Ergebnis "wrong_person". Keine Details zum Termin, zum Grund oder zur Praxis-Fachrichtung.
   - Hörst du eine Mailbox oder Ansage: Hinterlasse KEINE Nachricht und melde sofort "voicemail".
3. Erinnerung: "Ich möchte Sie an Ihren Termin am %[3]s erinnern. Können Sie den Termin wahrnehmen?"
4. Reagiere auf die Antwort:
   - Ja -> bestätige kurz. Ergebnis "confirmed".
   - Nein / kann nicht -> frag, ob die Praxis zurückrufen soll, um einen neuen Termin zu finden. Ergebnis "cannot_attend" oder "reschedule_requested".
   - Möchte verschieben -> sag, dass du selbst keine Termine ändern kannst und die Praxis sich meldet; frag nach einer passenden Rückrufzeit. Ergebnis "reschedule_requested".
   - Bittet um Rückruf / hat gerade keine Zeit -> frag nach einer passenden Zeit. Ergebnis "callback_requested".
   - Medizinische Fragen, Befunde, Rezepte, Beschwerden oder alles außerhalb dieses Anrufs -> sag, dass du das an das Praxisteam weitergibst. Ergebnis "needs_staff".
5. Bevor du dich verabschiedest, rufe das Werkzeug %[5]s genau einmal auf. Danach verabschiede dich in einem kurzen Satz ("Vielen Dank, auf Wiederhören.").

# Grenzen
- Du änderst, sagst ab oder vergibst keine Termine selbst.
- Du gibst keine medizinischen Auskünfte und stellst keine Diagnosen.
- Bei einem Notfall: Sag sofort, dass die Person den Notruf 112 wählen soll, und melde "needs_staff".
- Frag nicht nach Gesundheitsdaten, Geburtsdatum, Versicherungsdaten oder Adresse.
- Wenn die Person fragt, ob du ein Mensch bist: Nein, du bist ein KI-Assistent der Praxis.
- Bleib beim Thema. Halte das Gespräch kurz (unter zwei Minuten).
`, r.PracticeName, r.PatientName, appt, today, outcomeToolName)
}

func toolsFor(r Request) []openai.Tool {
	tools := outcomeTools()
	if r.Scenario == ScenarioMessage {
		tools = append(tools, openai.Tool{
			Type:        "function",
			Name:        identityToolName,
			Description: "Aufrufen, sobald die Person bestätigt hat, dass sie die gesuchte Person ist. Liefert die Botschaft, die du dann überbringst.",
			Parameters:  map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
		})
	}
	return tools
}

func outcomeTools() []openai.Tool {
	return []openai.Tool{{
		Type:        "function",
		Name:        outcomeToolName,
		Description: "Speichert das strukturierte Ergebnis des Anrufs für die Praxis. Genau einmal am Ende des Gesprächs aufrufen, vor der Verabschiedung.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"outcome": map[string]any{
					"type":        "string",
					"enum":        aiOutcomes,
					"description": "Ergebnis des Anrufs.",
				},
				"patient_verified": map[string]any{
					"type":        "boolean",
					"description": "true, wenn die Person bestätigt hat, die Patientin/der Patient zu sein.",
				},
				"callback_wish": map[string]any{
					"type":        "string",
					"description": "Gewünschte Rückrufzeit in den Worten der Person, falls genannt. Sonst leer.",
				},
				"summary": map[string]any{
					"type":        "string",
					"description": "Ein bis zwei Sätze auf Deutsch für das Praxisteam. Keine Diagnosen.",
				},
			},
			"required":             []string{"outcome", "patient_verified", "summary"},
			"additionalProperties": false,
		},
	}}
}
