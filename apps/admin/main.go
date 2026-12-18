// Command admin provisions practices and staff accounts and loads demo data.
// It connects with MIGRATE_DATABASE_URL (schema owner), because creating a
// practice is not something the running services may do.
//
//	admin create-tenant -slug praxis-mueller -name "Hausarztpraxis Dr. Müller" [-trusted]
//	admin create-user   -tenant praxis-mueller -email anna@example.de -name "Anna Schmidt" [-role staff]
//	admin seed-demo     -email you@example.de [-test-phone +49170...] [-test-name "Max Muster"]
//	admin add-tester    -slug test-dr-keller -practice "Praxis Dr. Keller (Test)" -email keller@example.de -name "Dr. Lena Keller" -phone +49170...
//	admin allow-number  -phone +49170... -label "Tester Dr. Keller"
//	admin disallow-number -phone +49170...
//	admin list-allowed
//	admin trust-practice -tenant praxis-test [-off]
//
// Passwords are generated and printed once; only an argon2id hash is stored.
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tyeca/arzthelfer/internal/modules/auth"
	"github.com/tyeca/arzthelfer/internal/modules/patients"
	"github.com/tyeca/arzthelfer/internal/modules/scenarios"
	"github.com/tyeca/arzthelfer/internal/modules/tasks"
	"github.com/tyeca/arzthelfer/internal/modules/tenants"
	"github.com/tyeca/arzthelfer/internal/platform/app"
	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/fieldcrypto"
)

func main() { app.Main("admin", run) }

func run(ctx context.Context, a *app.App) error {
	if len(os.Args) < 2 {
		return errors.New("usage: admin create-tenant | create-user | seed-demo | add-tester | allow-number | disallow-number | list-allowed | trust-practice (see -h of each)")
	}
	url := a.Env.RequiredSecret("MIGRATE_DATABASE_URL")
	keys := fieldcrypto.FromEnv(a.Env)
	if err := a.Env.Err(); err != nil {
		return err
	}
	db, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	defer db.Close()

	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	switch cmd {
	case "create-tenant":
		slug := fs.String("slug", "", "short id, e.g. praxis-mueller")
		name := fs.String("name", "", "practice name as the assistant says it")
		trusted := fs.Bool("trusted", false, "test phase: every patient of this practice may be called (your own test practice)")
		if err := fs.Parse(args); err != nil {
			return err
		}
		id, err := tenants.CreateTenant(ctx, db, *slug, *name)
		if err != nil {
			return err
		}
		if err := scenarios.EnsureDefaults(ctx, db, id); err != nil {
			return err
		}
		if *trusted {
			if _, err := tasks.SetTrustedDialing(ctx, db, *slug, true); err != nil {
				return err
			}
		}
		fmt.Printf("Praxis angelegt: %s (id %s)\n", *slug, id)
		if *trusted {
			fmt.Println("Testphase: alle Patienten dieser Praxis dürfen angerufen werden (Nummern in der Oberfläche anlegen).")
		}
		return nil

	case "create-user":
		slug := fs.String("tenant", "", "practice slug")
		email := fs.String("email", "", "login e-mail")
		name := fs.String("name", "", "display name")
		role := fs.String("role", auth.RolePracticeAdmin, "practice_admin | staff")
		if err := fs.Parse(args); err != nil {
			return err
		}
		var tenantID string
		if err := db.QueryRow(ctx, "SELECT id FROM tenants WHERE slug = $1", *slug).Scan(&tenantID); err != nil {
			return fmt.Errorf("practice %q not found: %w", *slug, err)
		}
		pw := newPassword()
		if _, err := tenants.UpsertUser(ctx, db, tenantID, *email, *name, *role, pw); err != nil {
			return err
		}
		printLogin(*email, pw)
		return nil

	case "seed-demo":
		email := fs.String("email", "", "login e-mail of the demo practice admin")
		phone := fs.String("test-phone", "", "your own number for a real test call (+49...)")
		testName := fs.String("test-name", "Max Mustermann", "name the assistant asks for on the test call")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if *email == "" {
			return errors.New("-email is required")
		}
		return seedDemo(ctx, db, keys, *email, *phone, *testName)

	case "add-tester":
		slug := fs.String("slug", "", "short id of the tester's own test practice, e.g. test-dr-keller")
		practice := fs.String("practice", "", "practice name as the assistant says it, e.g. \"Praxis Dr. Keller\"")
		email := fs.String("email", "", "tester's login e-mail")
		name := fs.String("name", "", "tester's full name (the assistant asks for it on the call)")
		phone := fs.String("phone", "", "tester's own phone (+49...), the assistant calls it")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if *slug == "" || *practice == "" || *email == "" || *name == "" || *phone == "" {
			return errors.New("-slug, -practice, -email, -name and -phone are required")
		}
		return addTester(ctx, db, keys, *slug, *practice, *email, *name, *phone)

	case "allow-number":
		phone := fs.String("phone", "", "German number (+49...) the platform may dial")
		label := fs.String("label", "", "who this is, e.g. \"Tester Dr. Keller\" (shown by list-allowed)")
		if err := fs.Parse(args); err != nil {
			return err
		}
		n, err := tasks.AllowNumber(ctx, db, keys, *phone, *label)
		if err != nil {
			return err
		}
		fmt.Printf("Nummer freigegeben: %s\n", maskPhone(n))
		return nil

	case "disallow-number":
		phone := fs.String("phone", "", "number to remove from the allowlist")
		if err := fs.Parse(args); err != nil {
			return err
		}
		ok, err := tasks.DisallowNumber(ctx, db, keys, *phone)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Println("Nummer war nicht freigegeben.")
			return nil
		}
		fmt.Println("Nummer gesperrt.")
		return nil

	case "trust-practice":
		slug := fs.String("tenant", "", "practice slug")
		off := fs.Bool("off", false, "remove the trust again (only allowlisted numbers are called)")
		if err := fs.Parse(args); err != nil {
			return err
		}
		ok, err := tasks.SetTrustedDialing(ctx, db, *slug, !*off)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("practice %q not found", *slug)
		}
		if *off {
			fmt.Println("Praxis wieder eingeschränkt: nur freigegebene Nummern werden angerufen.")
		} else {
			fmt.Println("Praxis vertrauenswürdig: alle ihre Patienten dürfen angerufen werden.")
		}
		return nil

	case "list-allowed":
		list, err := tasks.ListAllowed(ctx, db)
		if err != nil {
			return err
		}
		fmt.Printf("%d freigegebene Nummer(n) (die Nummern selbst werden nicht gespeichert):\n", len(list))
		for _, a := range list {
			fmt.Printf("  %s  %s\n", a.AddedAt.Format("2006-01-02"), a.Label)
		}
		return nil
	}
	return fmt.Errorf("unknown command %q", cmd)
}

func newPassword() string {
	b := make([]byte, 15)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func printLogin(email, pw string) {
	fmt.Println("")
	fmt.Println("  Login:   ", email)
	fmt.Println("  Passwort:", pw)
	fmt.Println("  (wird nur jetzt angezeigt, bitte sicher speichern)")
	fmt.Println("")
}

// maskPhone shows only the start and the last digits of a number.
func maskPhone(n string) string {
	if len(n) < 8 {
		return "***"
	}
	return n[:5] + strings.Repeat("*", len(n)-8) + n[len(n)-3:]
}

// addTester gives a volunteer (e.g. a doctor trying the product) a test
// practice of their own: a practice_admin login, the default scenarios, the
// tester as the only patient (with consent) and their number on the dial
// allowlist. Running it again resets the password and keeps the data.
func addTester(ctx context.Context, db *pgxpool.Pool, keys *fieldcrypto.Keyring, slug, practice, email, name, phone string) error {
	n, ok := patients.NormalizePhone(phone)
	if !ok || !patients.IsGermanE164(n) {
		return tasks.ErrInvalidNumber
	}
	tenantID, err := tenants.CreateTenant(ctx, db, slug, practice)
	if err != nil {
		return err
	}
	if err := scenarios.EnsureDefaults(ctx, db, tenantID); err != nil {
		return err
	}
	pw := newPassword()
	userID, err := tenants.UpsertUser(ctx, db, tenantID, email, name, auth.RolePracticeAdmin, pw)
	if err != nil {
		return err
	}
	pr := auth.Principal{TenantID: tenantID, UserID: userID, Role: auth.RolePracticeAdmin}
	repo := &patients.Repo{DB: db, Keys: keys}
	granted, source, lang := patients.ConsentGranted, "paper", "de"
	if _, err := repo.Create(ctx, pr, patients.Input{FullName: &name, Phone: &n, PreferredLanguage: &lang, CallConsent: &granted, ConsentSource: &source}, ""); err != nil &&
		!strings.Contains(err.Error(), "duplicate_phone") {
		return fmt.Errorf("tester as patient: %w", err)
	}
	if _, err := tasks.AllowNumber(ctx, db, keys, n, "Tester "+name+" ("+slug+")"); err != nil {
		return err
	}
	fmt.Printf("Testpraxis \"%s\" bereit (id %s). %s ist als Patient angelegt, Nummer %s freigegeben.\n", practice, tenantID, name, maskPhone(n))
	printLogin(email, pw)
	return nil
}

// Fictitious numbers reserved by the Bundesnetzagentur for films and
// examples (030 23125 xxx): they never reach a real person.
var demoPatients = []struct {
	name, phone, lang string
}{
	{"Anna Schmidt", "+493023125001", "de"},
	{"Mehmet Yılmaz", "+493023125002", "tr"},
	{"Sabine Wagner", "+493023125003", "de"},
	{"Jonas Becker", "+493023125004", "de"},
	{"Olena Kovalenko", "+493023125005", "uk"},
	{"Thomas Hoffmann", "+493023125006", "de"},
	{"Laura Fischer", "+493023125007", "de"},
	{"Piotr Nowak", "+493023125008", "pl"},
}

func seedDemo(ctx context.Context, db *pgxpool.Pool, keys *fieldcrypto.Keyring, email, testPhone, testName string) error {
	tenantID, err := tenants.CreateTenant(ctx, db, "demo", "Hausarztpraxis Dr. Sommer")
	if err != nil {
		return err
	}
	if err := scenarios.EnsureDefaults(ctx, db, tenantID); err != nil {
		return err
	}
	pw := newPassword()
	userID, err := tenants.UpsertUser(ctx, db, tenantID, email, "Praxis-Admin (Demo)", auth.RolePracticeAdmin, pw)
	if err != nil {
		return err
	}
	pr := auth.Principal{TenantID: tenantID, UserID: userID, Role: auth.RolePracticeAdmin}
	repo := &patients.Repo{DB: db, Keys: keys}
	granted, source := patients.ConsentGranted, "paper"

	ids := map[string]string{}
	add := func(name, phone, lang string) error {
		p, err := repo.Create(ctx, pr, patients.Input{FullName: &name, Phone: &phone, PreferredLanguage: &lang, CallConsent: &granted, ConsentSource: &source}, "")
		if err != nil && !strings.Contains(err.Error(), "duplicate_phone") {
			return fmt.Errorf("patient %s: %w", name, err)
		}
		ids[name] = p.ID
		return nil
	}
	for _, p := range demoPatients {
		if err := add(p.name, p.phone, p.lang); err != nil {
			return err
		}
	}
	if testPhone != "" {
		if err := add(testName, testPhone, "de"); err != nil {
			return err
		}
		if _, err := tasks.AllowNumber(ctx, db, keys, testPhone, "Demo-Testnummer"); err != nil {
			return err
		}
	}
	if err := seedHistory(ctx, db, keys, tenantID, ids); err != nil {
		return err
	}
	fmt.Printf("Demo-Praxis \"Hausarztpraxis Dr. Sommer\" bereit (id %s), %d Testpatienten.\n", tenantID, len(ids))
	printLogin(email, pw)
	return nil
}

// seedHistory adds finished demo calls so the dashboard is not empty. It
// only runs once (when the demo practice has no tasks yet).
func seedHistory(ctx context.Context, db *pgxpool.Pool, keys *fieldcrypto.Keyring, tenantID string, ids map[string]string) error {
	return database.WithTenant(ctx, db, tenantID, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM call_tasks").Scan(&n); err != nil || n > 0 {
			return err
		}
		scen := map[string]string{}
		rows, err := tx.Query(ctx, "SELECT key, id FROM scenarios")
		if err != nil {
			return err
		}
		for rows.Next() {
			var k, id string
			if err := rows.Scan(&k, &id); err != nil {
				return err
			}
			scen[k] = id
		}
		rows.Close()

		// Demo calls happen during practice hours (08-20 Berlin), on the
		// last day that already had them; never at night or on a Sunday.
		loc, _ := time.LoadLocation("Europe/Berlin")
		now := time.Now().In(loc)
		day := time.Date(now.Year(), now.Month(), now.Day(), 8, 0, 0, 0, loc)
		if now.Hour() < 13 || now.Weekday() == time.Sunday {
			day = day.AddDate(0, 0, -1)
		}
		for day.Weekday() == time.Sunday {
			day = day.AddDate(0, 0, -1)
		}
		// Next retry of the pending demo task: within practice hours too.
		nextSlot := now.Add(80 * time.Minute)
		if h := nextSlot.Hour(); h < 8 || h >= 19 || nextSlot.Weekday() == time.Sunday {
			nextSlot = time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, loc)
			if !nextSlot.After(now) {
				nextSlot = nextSlot.AddDate(0, 0, 1)
			}
			if nextSlot.Weekday() == time.Sunday {
				nextSlot = nextSlot.AddDate(0, 0, 1)
			}
		}
		type line struct{ role, text string }
		demo := []struct {
			patient, scenario, outcome, status, staffReason, summary, callback string
			attempts                                                           int
			at                                                                 time.Duration // first attempt, after 08:00 of the demo day
			appt                                                               time.Duration
			transcript                                                         []line
		}{
			{"Anna Schmidt", "reminder", "confirmed", "completed", "", "Patientin bestätigt den Termin.", "", 1, 40 * time.Minute, 26 * time.Hour, []line{
				{"assistant", "Guten Tag, hier ist der virtuelle Telefonassistent der Hausarztpraxis Dr. Sommer. Ich bin ein KI-Assistent. Spreche ich mit Anna Schmidt?"},
				{"patient", "Ja, am Apparat."},
				{"assistant", "Ich möchte Sie an Ihren Termin am Donnerstag um 9:30 Uhr erinnern. Können Sie den Termin wahrnehmen?"},
				{"patient", "Ja, ich komme."},
				{"assistant", "Vielen Dank, dann ist der Termin bestätigt. Auf Wiederhören."},
			}},
			{"Sabine Wagner", "reminder", "reschedule_requested", "completed", "reschedule_requested", "Patientin kann nicht kommen und bittet um einen neuen Termin.", "morgen ab 14 Uhr", 1, 75 * time.Minute, 28 * time.Hour, []line{
				{"assistant", "Guten Tag, hier ist der virtuelle Telefonassistent der Hausarztpraxis Dr. Sommer. Ich bin ein KI-Assistent. Spreche ich mit Sabine Wagner?"},
				{"patient", "Ja."},
				{"assistant", "Ich möchte Sie an Ihren Termin am Freitag um 11 Uhr erinnern. Können Sie den Termin wahrnehmen?"},
				{"patient", "Leider nicht, ich bin verreist. Kann ich einen neuen Termin bekommen?"},
				{"assistant", "Ich kann selbst keine Termine ändern, aber die Praxis meldet sich bei Ihnen. Wann sind Sie gut erreichbar?"},
				{"patient", "Morgen ab 14 Uhr."},
				{"assistant", "Danke, ich gebe das weiter. Auf Wiederhören."},
			}},
			{"Mehmet Yılmaz", "confirmation", "language_barrier", "completed", "language_barrier", "Person versteht kaum Deutsch, spricht vermutlich Türkisch. Bitte persönlich zurückrufen.", "", 1, 125 * time.Minute, 50 * time.Hour, []line{
				{"assistant", "Guten Tag, hier ist der virtuelle Telefonassistent der Hausarztpraxis Dr. Sommer. Ich bin ein KI-Assistent. Spreche ich mit Mehmet Yılmaz?"},
				{"patient", "Efendim? Ich nicht verstehen gut Deutsch."},
				{"assistant", "Kein Problem. Ich spreche langsam. Sind Sie Herr Yılmaz?"},
				{"patient", "Anlamadım, Türkçe konuşuyor musunuz?"},
				{"assistant", "Doktorunuzun muayenehanesi sizi geri arayacak. Hoşça kalın."},
			}},
			{"Jonas Becker", "callback", "no_answer", "pending", "", "", "", 1, 200 * time.Minute, 0, nil},
			{"Thomas Hoffmann", "reminder", "no_answer", "failed", "unreachable", "", "", 3, 10 * time.Minute, 20 * time.Hour, nil},
		}
		for _, d := range demo {
			var appt *time.Time
			if d.appt > 0 {
				a := now.Add(d.appt)
				t := time.Date(a.Year(), a.Month(), a.Day(), 10, 30, 0, 0, loc)
				appt = &t
			}
			var next *time.Time
			if d.status == "pending" {
				t := nextSlot
				next = &t
			}
			cb, _ := keys.SealString(tenantID, tasks.ColTaskCallback, d.callback)
			var taskID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO call_tasks (tenant_id, patient_id, scenario_id, status, appointment_at, scheduled_at, next_attempt_at,
				                        attempts, max_attempts, outcome, needs_staff, staff_reason, callback_wish_enc, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 3, $9, $10, nullif($11, ''), $12, $6) RETURNING id`,
				tenantID, ids[d.patient], scen[d.scenario], d.status, appt, day.Add(d.at), next, d.attempts,
				d.outcome, d.staffReason != "", d.staffReason, cb).Scan(&taskID); err != nil {
				return fmt.Errorf("demo task: %w", err)
			}
			var last string
			for i := 1; i <= d.attempts; i++ {
				started := day.Add(d.at).Add(time.Duration(i-1) * 2 * time.Hour)
				status, outcome := "no_answer", "no_answer"
				var sum, tr, cbA []byte
				var answeredAt *time.Time
				if i == d.attempts && d.transcript != nil {
					status, outcome = "completed", d.outcome
					t := started.Add(8 * time.Second)
					answeredAt = &t
					sum, _ = keys.SealString(tenantID, tasks.ColSummary, d.summary)
					cbA, _ = keys.SealString(tenantID, tasks.ColCallback, d.callback)
					lines := []tasks.TranscriptLine{}
					for j, l := range d.transcript {
						lines = append(lines, tasks.TranscriptLine{Role: l.role, Text: l.text, At: t.Add(time.Duration(j*6) * time.Second)})
					}
					b, _ := json.Marshal(lines)
					tr, _ = keys.SealString(tenantID, tasks.ColTranscript, string(b))
				}
				ended := started.Add(30 * time.Second)
				if answeredAt != nil {
					ended = answeredAt.Add(time.Duration(len(d.transcript)*7) * time.Second)
				}
				if err := tx.QueryRow(ctx, `
					INSERT INTO call_attempts (tenant_id, task_id, attempt_no, status, provider, outcome, patient_verified,
					                           summary_enc, transcript_enc, callback_wish_enc, started_at, answered_at, ended_at)
					VALUES ($1, $2, $3, $4, 'demo', $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id`,
					tenantID, taskID, i, status, outcome, answeredAt != nil && d.outcome != "language_barrier", sum, tr, cbA, started, answeredAt, ended).Scan(&last); err != nil {
					return fmt.Errorf("demo attempt: %w", err)
				}
			}
			if _, err := tx.Exec(ctx, "UPDATE call_tasks SET last_attempt_id = $2 WHERE id = $1", taskID, last); err != nil {
				return err
			}
		}
		return nil
	})
}
