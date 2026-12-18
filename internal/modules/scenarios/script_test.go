package scenarios

import (
	"strings"
	"testing"
)

func ptr(s string) *string { return &s }

func TestScriptValidation(t *testing.T) {
	ok := []ScriptPatch{
		{Greeting: ptr("Guten Tag, hier ist der KI-Assistent {praxis}. Spreche ich mit {patient}?")},
		{Greeting: ptr("Hallo, ich bin eine künstliche Intelligenz.")},
		{Greeting: ptr("")}, // back to the default
		{Request: ptr("Ihr Termin ist am {termin}. Kommen Sie?")},
		{Closing: ptr("Auf Wiederhören, {patient}.")},
	}
	for i, p := range ok {
		if err := p.validate(KindReminder); err != nil {
			t.Errorf("case %d: unexpected error %v", i, err)
		}
	}
	bad := map[string]ScriptPatch{
		"no AI notice":          {Greeting: ptr("Guten Tag, hier ist die Praxis. Spreche ich mit {patient}?")},
		"'Kinder' is no notice": {Greeting: ptr("Guten Tag, hier ist die Kinderarztpraxis.")},
		"date before identity":  {Greeting: ptr("Ich bin ein KI-Assistent, Ihr Termin ist am {termin}.")},
		"unknown placeholder":   {Request: ptr("Hallo {vorname}")},
		"too long":              {Closing: ptr(strings.Repeat("a", maxScriptLen+1))},
	}
	for name, p := range bad {
		if err := p.validate(KindReminder); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if err := (&ScriptPatch{Request: ptr("Text")}).validate(KindMessage); err == nil {
		t.Error("message scenario: request comes from the task, not the script")
	}
}

func TestScriptDefaults(t *testing.T) {
	for _, k := range Kinds {
		s := Script{}.withDefaults(k)
		if !aiNoticeRe.MatchString(s.Greeting) || s.Closing == "" {
			t.Errorf("%s: incomplete default %+v", k, s)
		}
		if (k == KindMessage) != (s.Request == "") {
			t.Errorf("%s: request %q", k, s.Request)
		}
	}
}
