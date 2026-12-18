package booking

import (
	"fmt"
	"strings"
	"time"
)

var weekdays = map[string][7]string{
	"de": {"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"},
	"en": {"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
}

var months = map[string][12]string{
	"de": {"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"},
	"en": {"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
}

// When formats the slot for humans, e.g. "Donnerstag, 17. Dezember 2026, 09:00–09:30 Uhr".
func When(b Booking, loc *time.Location) string {
	s, e := b.Start.In(loc), b.End.In(loc)
	if b.Lang == "en" {
		return fmt.Sprintf("%s, %d %s %d, %s–%s (German time)", weekdays["en"][s.Weekday()], s.Day(), months["en"][s.Month()-1], s.Year(), s.Format("15:04"), e.Format("15:04"))
	}
	return fmt.Sprintf("%s, %d. %s %d, %s–%s Uhr", weekdays["de"][s.Weekday()], s.Day(), months["de"][s.Month()-1], s.Year(), s.Format("15:04"), e.Format("15:04"))
}

var langNames = map[string]map[string]string{
	"de": {"de": "Deutsch", "en": "Englisch", "ru": "Russisch", "tr": "Türkisch", "ar": "Arabisch"},
	"en": {"de": "German", "en": "English", "ru": "Russian", "tr": "Turkish", "ar": "Arabic"},
}

func langName(in, code string) string {
	if n, ok := langNames[in][code]; ok {
		return n
	}
	return code
}

// guestMail is the confirmation for the person who booked.
func guestMail(b Booking, h Host, loc *time.Location) (subject, body, summary, desc string) {
	when := When(b, loc)
	if b.Lang == "en" {
		subject = "Your intro call with Arzthelfer AI: " + when
		summary = "Intro call Arzthelfer AI with " + h.Name
		desc = "Video call. You will receive the link by email before the appointment."
		body = strings.Join([]string{
			"Hello " + b.Name + ",",
			"",
			"thank you for booking. Your appointment is confirmed:",
			"",
			"  " + when,
			"  Free intro call (30 minutes) with " + h.Name + ", in " + langName("en", b.CallLang),
			"",
			"We will send you the link to the video call by email before the appointment. The calendar entry is attached.",
			"",
			"Need a different time? Simply reply to this email.",
			"",
			"Please do not send us any patient data by email.",
			"",
			"Best regards",
			h.Name,
			"Arzthelfer AI · https://arzthelfer.com",
		}, "\n")
		return
	}
	subject = "Ihr Kennenlerngespräch mit Arzthelfer AI: " + when
	summary = "Kennenlerngespräch Arzthelfer AI mit " + h.Name
	desc = "Videogespräch. Den Link erhalten Sie vor dem Termin per E-Mail."
	body = strings.Join([]string{
		"Guten Tag " + b.Name + ",",
		"",
		"vielen Dank für Ihre Buchung. Ihr Termin ist bestätigt:",
		"",
		"  " + when,
		"  Kostenloses Kennenlerngespräch (30 Minuten) mit " + h.Name + ", auf " + langName("de", b.CallLang),
		"",
		"Den Link zum Videogespräch senden wir Ihnen vor dem Termin per E-Mail. Den Kalendereintrag finden Sie im Anhang.",
		"",
		"Sie möchten den Termin verschieben? Antworten Sie einfach auf diese E-Mail.",
		"",
		"Bitte senden Sie uns keine Patientendaten per E-Mail.",
		"",
		"Viele Grüße",
		h.Name,
		"Arzthelfer AI · https://arzthelfer.com",
	}, "\n")
	return
}

// hostMail tells the host about a new booking (always German).
func hostMail(b Booking, loc *time.Location) (subject, body, summary, desc string) {
	when := When(Booking{Start: b.Start, End: b.End, Lang: "de"}, loc)
	subject = fmt.Sprintf("Neuer Termin: %s (%s), %s", b.Name, b.Practice, when)
	summary = fmt.Sprintf("Kennenlerngespräch: %s (%s)", b.Name, b.Practice)
	lines := []string{
		"Neue Buchung über arzthelfer.com:",
		"",
		"Termin:  " + when,
		"Name:    " + b.Name,
		"Praxis:  " + b.Practice,
		"E-Mail:  " + b.Email,
	}
	if b.Phone != "" {
		lines = append(lines, "Telefon: "+b.Phone)
	}
	lines = append(lines, "Gesprächssprache: "+langName("de", b.CallLang), "Sprache der Website: "+langName("de", b.Lang))
	if b.Note != "" {
		lines = append(lines, "", "Nachricht:", b.Note)
	}
	lines = append(lines, "", "Antworten auf diese E-Mail gehen direkt an "+b.Email+". Bitte den Link zum Videogespräch vor dem Termin senden.", "Buchungs-ID: "+b.ID)
	body = strings.Join(lines, "\n")
	desc = fmt.Sprintf("%s, %s, %s %s", b.Name, b.Practice, b.Email, b.Phone)
	return
}
