-- Test phase: a practice the operator vouches for (his own test practice,
-- where he enters volunteer doctors as patients in the panel) may dial every
-- patient it has, without `admin allow-number` per number. Set only by the
-- operator (`admin trust-practice`); app_rw may read but never change it.

-- +goose Up
ALTER TABLE tenants ADD COLUMN trusted_dialing boolean NOT NULL DEFAULT false;

-- app_rw has table-wide UPDATE on tenants: narrow it so the api cannot flip
-- trusted_dialing (or anything the operator owns) itself.
REVOKE UPDATE ON tenants FROM app_rw;
GRANT UPDATE (name, timezone, call_window_start, call_window_end) ON tenants TO app_rw;

-- +goose Down
REVOKE UPDATE ON tenants FROM app_rw;
GRANT UPDATE ON tenants TO app_rw;
ALTER TABLE tenants DROP COLUMN trusted_dialing;
