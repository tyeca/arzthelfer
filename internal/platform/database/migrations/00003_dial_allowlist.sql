-- Test phase: numbers the platform may dial, managed by the operator with
-- `admin allow-number` instead of ALLOWED_NUMBERS in .env (no restart).
--
-- Platform-wide on purpose: a practice admin can add any patient in the
-- panel, but only the operator decides which real phones may ring. The phone
-- itself is not stored, only its HMAC blind index (no tenant in the scope).

-- +goose Up
CREATE TABLE dial_allowlist (
    phone_bidx bytea PRIMARY KEY,
    label      text NOT NULL DEFAULT '' CHECK (length(label) <= 80), -- e.g. "Tester Dr. K." (no full numbers)
    added_at   timestamptz NOT NULL DEFAULT now()
);

GRANT SELECT ON dial_allowlist TO app_rw;  -- worker checks before every dial; only the owner (admin) writes

-- +goose Down
DROP TABLE dial_allowlist;
