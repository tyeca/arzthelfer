package tasks

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tyeca/arzthelfer/internal/modules/patients"
	"github.com/tyeca/arzthelfer/internal/platform/fieldcrypto"
)

// allowlistPurpose scopes the blind index of dial_allowlist. The tenant part
// is empty: the list is platform-wide.
const allowlistPurpose = "dial_allowlist.phone"

// AllowlistIndex is the blind index under which a number is allowlisted.
func AllowlistIndex(keys *fieldcrypto.Keyring, phone string) []byte {
	return keys.BlindIndex("", allowlistPurpose, phone)
}

// numberAllowed reports whether the platform may dial phone right now.
// Only German numbers are ever dialled. While dialling is restricted (test
// phase: RestrictDialing or a non-empty ALLOWED_NUMBERS), the number must be
// in ALLOWED_NUMBERS or in the dial_allowlist table, unless the operator
// marked the practice as trusted (`admin trust-practice`): then every
// patient of that practice may be called.
func (e *Engine) numberAllowed(ctx context.Context, tx pgx.Tx, phone string, trustedPractice bool) (bool, error) {
	if !patients.IsGermanE164(phone) {
		return false, nil
	}
	if trustedPractice || (!e.Rules.RestrictDialing && len(e.Rules.AllowedNumbers) == 0) {
		return true, nil
	}
	if slices.Contains(e.Rules.AllowedNumbers, phone) {
		return true, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM dial_allowlist WHERE phone_bidx = $1)", AllowlistIndex(e.Keys, phone)).Scan(&ok)
	return ok, err
}

// ErrInvalidNumber is returned for numbers that are not German E.164.
var ErrInvalidNumber = errors.New("only German numbers (+49...) can be allowed")

// AllowNumber adds phone to the dial allowlist (owner connection, admin
// tool). It returns the normalised number.
func AllowNumber(ctx context.Context, owner *pgxpool.Pool, keys *fieldcrypto.Keyring, phone, label string) (string, error) {
	n, ok := patients.NormalizePhone(phone)
	if !ok || !patients.IsGermanE164(n) {
		return "", ErrInvalidNumber
	}
	if r := []rune(label); len(r) > 80 {
		label = string(r[:80])
	}
	_, err := owner.Exec(ctx, `
		INSERT INTO dial_allowlist (phone_bidx, label) VALUES ($1, $2)
		ON CONFLICT (phone_bidx) DO UPDATE SET label = EXCLUDED.label`, AllowlistIndex(keys, n), label)
	return n, err
}

// DisallowNumber removes phone from the allowlist; false if it was not there.
func DisallowNumber(ctx context.Context, owner *pgxpool.Pool, keys *fieldcrypto.Keyring, phone string) (bool, error) {
	n, ok := patients.NormalizePhone(phone)
	if !ok {
		return false, ErrInvalidNumber
	}
	tag, err := owner.Exec(ctx, "DELETE FROM dial_allowlist WHERE phone_bidx = $1", AllowlistIndex(keys, n))
	return tag.RowsAffected() > 0, err
}

// AllowlistEntry is one allowlisted number. The number itself is not stored.
type AllowlistEntry struct {
	Label   string
	AddedAt time.Time
}

// ListAllowed returns the labels of all allowlisted numbers.
func ListAllowed(ctx context.Context, owner *pgxpool.Pool) ([]AllowlistEntry, error) {
	rows, err := owner.Query(ctx, "SELECT label, added_at FROM dial_allowlist ORDER BY added_at")
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (AllowlistEntry, error) {
		var a AllowlistEntry
		return a, r.Scan(&a.Label, &a.AddedAt)
	})
	if err != nil {
		return nil, fmt.Errorf("list allowlist: %w", err)
	}
	return out, nil
}

// SetTrustedDialing marks a practice as trusted for test calls (owner
// connection, admin tool): all its patients may be dialled while dialling is
// restricted. Returns false if the practice does not exist.
func SetTrustedDialing(ctx context.Context, owner *pgxpool.Pool, slug string, trusted bool) (bool, error) {
	tag, err := owner.Exec(ctx, "UPDATE tenants SET trusted_dialing = $2 WHERE slug = $1", slug, trusted)
	return tag.RowsAffected() > 0, err
}
