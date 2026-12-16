// Package patients stores the practice's patients. Name and phone number are
// encrypted by the application; the phone is found through a blind index.
// Every consent change is kept in patient_consents (DSGVO Art. 7(1): the
// practice must be able to prove consent).
package patients

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tyeca/arzthelfer/internal/modules/auth"
	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/fieldcrypto"
	"github.com/tyeca/arzthelfer/internal/platform/httpjson"
)

// Encrypted columns (also the AAD context of the values).
const (
	ColName  = "patients.full_name"
	ColPhone = "patients.phone"
	// BlindIndexPurpose scopes the phone blind index.
	BlindIndexPurpose = "patients.phone"
)

// Consent states and sources.
const (
	ConsentUnknown = "unknown"
	ConsentGranted = "granted"
	ConsentRevoked = "revoked"
)

var consentSources = []string{"paper", "verbal", "online", "patient_request", "call", "import"}

// Patient is the API representation.
type Patient struct {
	ID                string     `json:"id"`
	FullName          string     `json:"full_name"`
	Phone             string     `json:"phone"`
	PreferredLanguage string     `json:"preferred_language"`
	CallConsent       string     `json:"call_consent"`
	CallConsentAt     *time.Time `json:"call_consent_at"`
	ExternalRef       *string    `json:"external_ref"`
	CreatedAt         time.Time  `json:"created_at"`
}

// Input creates or (with nil fields left out) updates a patient.
type Input struct {
	FullName          *string `json:"full_name"`
	Phone             *string `json:"phone"`
	PreferredLanguage *string `json:"preferred_language"`
	CallConsent       *string `json:"call_consent"`
	ConsentSource     *string `json:"consent_source"` // how consent was given; default "paper"
	ExternalRef       *string `json:"external_ref"`
}

// Consent is one entry of the consent history.
type Consent struct {
	ID         string    `json:"id"`
	Status     string    `json:"status"`
	Source     string    `json:"source"`
	RecordedBy *string   `json:"recorded_by"`
	RecordedAt time.Time `json:"recorded_at"`
}

// Repo is the patient store.
type Repo struct {
	DB   *pgxpool.Pool
	Keys *fieldcrypto.Keyring
}

func invalid(code, format string, args ...any) error {
	return httpjson.Errf(http.StatusUnprocessableEntity, code, format, args...)
}

func (in *Input) validate(create bool) error {
	if create && (in.FullName == nil || in.Phone == nil) {
		return invalid("invalid_patient", "full_name and phone are required")
	}
	if in.FullName != nil {
		n := strings.TrimSpace(*in.FullName)
		if n == "" || utf8.RuneCountInString(n) > 200 {
			return invalid("invalid_name", "full_name must have 1 to 200 characters")
		}
		*in.FullName = n
	}
	if in.Phone != nil {
		p, ok := NormalizePhone(*in.Phone)
		if !ok {
			return invalid("invalid_phone", "phone must be a German number (+49...)")
		}
		*in.Phone = p
	}
	if in.PreferredLanguage != nil {
		l := strings.ToLower(strings.TrimSpace(*in.PreferredLanguage))
		if len(l) != 2 || l[0] < 'a' || l[0] > 'z' || l[1] < 'a' || l[1] > 'z' {
			return invalid("invalid_language", "preferred_language must be an ISO 639-1 code such as de")
		}
		*in.PreferredLanguage = l
	}
	if in.CallConsent != nil && !slices.Contains([]string{ConsentUnknown, ConsentGranted, ConsentRevoked}, *in.CallConsent) {
		return invalid("invalid_consent", "call_consent must be unknown, granted or revoked")
	}
	if in.ConsentSource != nil && !slices.Contains(consentSources, *in.ConsentSource) {
		return invalid("invalid_consent_source", "consent_source must be one of %s", strings.Join(consentSources, ", "))
	}
	if in.ExternalRef != nil && len(*in.ExternalRef) > 200 {
		return invalid("invalid_external_ref", "external_ref is too long")
	}
	return nil
}

var errDuplicatePhone = httpjson.Errf(http.StatusConflict, "duplicate_phone", "a patient with this phone number already exists")

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

const selectCols = `id, full_name_enc, phone_enc, preferred_language, call_consent, call_consent_at, external_ref, created_at`

func (r *Repo) scan(tenantID string, row pgx.Row) (Patient, error) {
	var p Patient
	var nameEnc, phoneEnc []byte
	if err := row.Scan(&p.ID, &nameEnc, &phoneEnc, &p.PreferredLanguage, &p.CallConsent, &p.CallConsentAt, &p.ExternalRef, &p.CreatedAt); err != nil {
		return p, err
	}
	var err error
	if p.FullName, err = r.Keys.OpenString(tenantID, ColName, nameEnc); err != nil {
		return p, fmt.Errorf("decrypt patient %s: %w", p.ID, err)
	}
	if p.Phone, err = r.Keys.OpenString(tenantID, ColPhone, phoneEnc); err != nil {
		return p, fmt.Errorf("decrypt patient %s: %w", p.ID, err)
	}
	return p, nil
}

// Create adds a patient.
func (r *Repo) Create(ctx context.Context, pr auth.Principal, in Input, clientIP string) (Patient, error) {
	if err := in.validate(true); err != nil {
		return Patient{}, err
	}
	lang := "de"
	if in.PreferredLanguage != nil {
		lang = *in.PreferredLanguage
	}
	nameEnc, err := r.Keys.SealString(pr.TenantID, ColName, *in.FullName)
	if err != nil {
		return Patient{}, err
	}
	phoneEnc, err := r.Keys.SealString(pr.TenantID, ColPhone, *in.Phone)
	if err != nil {
		return Patient{}, err
	}
	var out Patient
	err = database.WithTenant(ctx, r.DB, pr.TenantID, func(tx pgx.Tx) error {
		out, err = r.scan(pr.TenantID, tx.QueryRow(ctx, `
			INSERT INTO patients (tenant_id, full_name_enc, phone_enc, phone_bidx, preferred_language, external_ref)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+selectCols,
			pr.TenantID, nameEnc, phoneEnc, r.Keys.BlindIndex(pr.TenantID, BlindIndexPurpose, *in.Phone), lang, in.ExternalRef))
		if err != nil {
			return err
		}
		if in.CallConsent != nil && *in.CallConsent != ConsentUnknown {
			if out, err = r.setConsent(ctx, tx, pr, out.ID, *in.CallConsent, deref(in.ConsentSource, "paper")); err != nil {
				return err
			}
		}
		return auth.Audit(ctx, tx, pr, "patient.create", "patient", out.ID, clientIP, nil)
	})
	if isUniqueViolation(err) {
		return Patient{}, errDuplicatePhone
	}
	return out, err
}

// Update changes the given fields.
func (r *Repo) Update(ctx context.Context, pr auth.Principal, id string, in Input, clientIP string) (Patient, error) {
	if err := in.validate(false); err != nil {
		return Patient{}, err
	}
	var out Patient
	err := database.WithTenant(ctx, r.DB, pr.TenantID, func(tx pgx.Tx) error {
		sets := []string{}
		args := []any{id}
		add := func(col string, v any) {
			args = append(args, v)
			sets = append(sets, fmt.Sprintf("%s = $%d", col, len(args)))
		}
		if in.FullName != nil {
			enc, err := r.Keys.SealString(pr.TenantID, ColName, *in.FullName)
			if err != nil {
				return err
			}
			add("full_name_enc", enc)
		}
		if in.Phone != nil {
			enc, err := r.Keys.SealString(pr.TenantID, ColPhone, *in.Phone)
			if err != nil {
				return err
			}
			add("phone_enc", enc)
			add("phone_bidx", r.Keys.BlindIndex(pr.TenantID, BlindIndexPurpose, *in.Phone))
		}
		if in.PreferredLanguage != nil {
			add("preferred_language", *in.PreferredLanguage)
		}
		if in.ExternalRef != nil {
			add("external_ref", nullIfEmpty(*in.ExternalRef))
		}
		var err error
		if len(sets) > 0 {
			out, err = r.scan(pr.TenantID, tx.QueryRow(ctx, "UPDATE patients SET "+strings.Join(sets, ", ")+" WHERE id = $1 RETURNING "+selectCols, args...))
		} else {
			out, err = r.scan(pr.TenantID, tx.QueryRow(ctx, "SELECT "+selectCols+" FROM patients WHERE id = $1", id))
		}
		if err != nil {
			return err
		}
		if in.CallConsent != nil && *in.CallConsent != out.CallConsent && *in.CallConsent != ConsentUnknown {
			if out, err = r.setConsent(ctx, tx, pr, id, *in.CallConsent, deref(in.ConsentSource, "paper")); err != nil {
				return err
			}
		}
		return auth.Audit(ctx, tx, pr, "patient.update", "patient", id, clientIP, nil)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Patient{}, httpjson.ErrNotFound
	case isUniqueViolation(err):
		return Patient{}, errDuplicatePhone
	}
	return out, err
}

// Delete removes the patient with all tasks and calls (DSGVO Art. 17).
func (r *Repo) Delete(ctx context.Context, pr auth.Principal, id, clientIP string) error {
	return database.WithTenant(ctx, r.DB, pr.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM patients WHERE id = $1", id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpjson.ErrNotFound
		}
		return auth.Audit(ctx, tx, pr, "patient.delete", "patient", id, clientIP, nil)
	})
}

// Get returns one patient.
func (r *Repo) Get(ctx context.Context, pr auth.Principal, id string) (Patient, error) {
	var out Patient
	err := database.WithTenant(ctx, r.DB, pr.TenantID, func(tx pgx.Tx) error {
		var err error
		out, err = r.scan(pr.TenantID, tx.QueryRow(ctx, "SELECT "+selectCols+" FROM patients WHERE id = $1", id))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Patient{}, httpjson.ErrNotFound
	}
	return out, err
}

// searchCap bounds how many patients are decrypted for a name search.
const searchCap = 20000

// List returns patients, newest first. A query that is a phone number is
// matched exactly through the blind index; any other query is matched
// against the decrypted names (names are not searchable in the database).
func (r *Repo) List(ctx context.Context, pr auth.Principal, query string, limit int, cur *httpjson.Cursor) (httpjson.Page[Patient], error) {
	page := httpjson.Page[Patient]{Items: []Patient{}}
	query = strings.TrimSpace(query)
	err := database.WithTenant(ctx, r.DB, pr.TenantID, func(tx pgx.Tx) error {
		where, args := "TRUE", []any{}
		if cur != nil {
			args = append(args, cur.At, cur.ID)
			where = "(created_at, id) < ($1, $2::uuid)"
		}
		phone, isPhone := NormalizePhone(query)
		if isPhone {
			args = append(args, r.Keys.BlindIndex(pr.TenantID, BlindIndexPurpose, phone))
			where += fmt.Sprintf(" AND phone_bidx = $%d", len(args))
		}
		n := limit + 1
		nameSearch := query != "" && !isPhone
		if nameSearch {
			n = searchCap
		}
		args = append(args, n)
		rows, err := tx.Query(ctx, fmt.Sprintf("SELECT %s FROM patients WHERE %s ORDER BY created_at DESC, id DESC LIMIT $%d", selectCols, where, len(args)), args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		needle := strings.ToLower(query)
		for rows.Next() {
			p, err := r.scan(pr.TenantID, rows)
			if err != nil {
				return err
			}
			if nameSearch && !strings.Contains(strings.ToLower(p.FullName), needle) {
				continue
			}
			page.Items = append(page.Items, p)
			if len(page.Items) > limit {
				break
			}
		}
		return rows.Err()
	})
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = httpjson.EncodeCursor(last.CreatedAt, last.ID)
	}
	return page, err
}

// SetConsent records a consent change.
func (r *Repo) SetConsent(ctx context.Context, pr auth.Principal, id, status, source, clientIP string) (Patient, error) {
	if status != ConsentGranted && status != ConsentRevoked {
		return Patient{}, invalid("invalid_consent", "status must be granted or revoked")
	}
	if !slices.Contains(consentSources, source) {
		return Patient{}, invalid("invalid_consent_source", "source must be one of %s", strings.Join(consentSources, ", "))
	}
	var out Patient
	err := database.WithTenant(ctx, r.DB, pr.TenantID, func(tx pgx.Tx) error {
		var err error
		if out, err = r.setConsent(ctx, tx, pr, id, status, source); err != nil {
			return err
		}
		return auth.Audit(ctx, tx, pr, "patient.consent."+status, "patient", id, clientIP, map[string]any{"source": source})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Patient{}, httpjson.ErrNotFound
	}
	return out, err
}

func (r *Repo) setConsent(ctx context.Context, tx pgx.Tx, pr auth.Principal, id, status, source string) (Patient, error) {
	p, err := r.scan(pr.TenantID, tx.QueryRow(ctx,
		"UPDATE patients SET call_consent = $2, call_consent_at = now() WHERE id = $1 RETURNING "+selectCols, id, status))
	if err != nil {
		return p, err
	}
	if err := RecordConsent(ctx, tx, id, status, source, pr.UserID); err != nil {
		return p, err
	}
	if status == ConsentRevoked {
		// No more calls: open tasks of this patient are cancelled.
		if _, err := tx.Exec(ctx, `
			UPDATE call_tasks SET status = 'cancelled', next_attempt_at = NULL, queued_at = NULL, outcome = coalesce(outcome, 'consent_revoked')
			WHERE patient_id = $1 AND status IN ('pending', 'queued')`, id); err != nil {
			return p, err
		}
	}
	return p, nil
}

// RecordConsent appends to the consent history (userID "" = system).
func RecordConsent(ctx context.Context, tx pgx.Tx, patientID, status, source, userID string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO patient_consents (tenant_id, patient_id, status, source, recorded_by)
		VALUES (current_tenant_id(), $1, $2, $3, $4)`, patientID, status, source, nullIfEmpty(userID))
	return err
}

// Consents returns the consent history, newest first.
func (r *Repo) Consents(ctx context.Context, pr auth.Principal, id string) ([]Consent, error) {
	out := []Consent{}
	err := database.WithTenant(ctx, r.DB, pr.TenantID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM patients WHERE id = $1)", id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return httpjson.ErrNotFound
		}
		rows, err := tx.Query(ctx, "SELECT id, status, source, recorded_by, recorded_at FROM patient_consents WHERE patient_id = $1 ORDER BY recorded_at DESC", id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Consent
			if err := rows.Scan(&c.ID, &c.Status, &c.Source, &c.RecordedBy, &c.RecordedAt); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

func deref(p *string, def string) string {
	if p == nil {
		return def
	}
	return *p
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
