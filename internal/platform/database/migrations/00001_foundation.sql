-- Foundation schema: tenants (practices), staff users, patients, scenarios,
-- call tasks and attempts, append-only audit log.
--
-- Security model
--   * Every tenant-owned row carries tenant_id. Row-Level Security (RLS) is
--     ENABLED and FORCED on all of them: a query only sees rows of the tenant
--     set with  SELECT set_config('app.tenant_id', '<uuid>', true)  in the
--     current transaction (see database.WithTenant). Without it, nothing.
--   * Child rows reference parents by (tenant_id, id), so a row can never
--     point to another practice's patient or task, even through a bug.
--   * Patient identifiers (name, phone) and call content (summary,
--     transcript) are stored encrypted by the application (AES-256-GCM, see
--     internal/platform/fieldcrypto). Lookups by phone use an HMAC blind index.
--   * Runtime roles (granted to login users created by the operator):
--       app_rw        api and worker: tenant-scoped read/write
--       app_scheduler scheduler: may only see/flip status of due call tasks
--     Neither role owns tables, so neither can disable RLS or alter schema.

-- +goose Up

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_rw') THEN
        CREATE ROLE app_rw NOLOGIN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_scheduler') THEN
        CREATE ROLE app_scheduler NOLOGIN;
    END IF;
EXCEPTION
    -- Another database on the same server created the role concurrently
    -- (parallel test databases): roles are cluster-wide, so that is fine.
    WHEN duplicate_object OR unique_violation THEN NULL;
END
$$;
-- +goose StatementEnd

-- The tenant of the current transaction, or NULL when none is set.
CREATE FUNCTION current_tenant_id() RETURNS uuid
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$ SELECT NULLIF(current_setting('app.tenant_id', true), '')::uuid $$;

-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- Practices.
CREATE TABLE tenants (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug              text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,62}$'),
    name              text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    timezone          text NOT NULL DEFAULT 'Europe/Berlin',
    status            text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'closed')),
    call_window_start time NOT NULL DEFAULT '08:00',
    call_window_end   time NOT NULL DEFAULT '20:00' CHECK (call_window_end > call_window_start),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);

-- Practice staff (practice_admin, staff). Platform owners live outside tenants (stage 5).
CREATE TABLE users (
    id           uuid NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY,
    tenant_id    uuid NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    email        text NOT NULL CHECK (email = lower(email) AND length(email) BETWEEN 3 AND 320),
    display_name text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 200),
    role         text NOT NULL CHECK (role IN ('practice_admin', 'staff')),
    status       text NOT NULL DEFAULT 'invited' CHECK (status IN ('invited', 'active', 'disabled')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, email)
);

CREATE TABLE patients (
    id                 uuid NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY,
    tenant_id          uuid NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    full_name_enc      bytea NOT NULL,             -- encrypted by the application
    phone_enc          bytea NOT NULL,             -- encrypted E.164 number
    phone_bidx         bytea NOT NULL,             -- HMAC blind index of the phone for lookup/dedup
    preferred_language text NOT NULL DEFAULT 'de' CHECK (preferred_language ~ '^[a-z]{2}$'),
    call_consent       text NOT NULL DEFAULT 'unknown' CHECK (call_consent IN ('unknown', 'granted', 'revoked')),
    call_consent_at    timestamptz,
    external_ref       text CHECK (length(external_ref) <= 200), -- ID in the practice software (PVS)
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
CREATE UNIQUE INDEX patients_phone_uq ON patients (tenant_id, phone_bidx);

CREATE TABLE scenarios (
    id         uuid NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY,
    tenant_id  uuid NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    key        text NOT NULL CHECK (key ~ '^[a-z0-9_]{1,64}$'),
    version    integer NOT NULL DEFAULT 1 CHECK (version > 0),
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    kind       text NOT NULL CHECK (kind IN ('reminder', 'confirmation', 'cancellation', 'callback', 'message')),
    definition jsonb NOT NULL DEFAULT '{}'::jsonb,
    active     boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, key, version)
);

-- One task = "call this patient for this purpose", with retries.
CREATE TABLE call_tasks (
    id              uuid NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY,
    tenant_id       uuid NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    patient_id      uuid NOT NULL,
    scenario_id     uuid NOT NULL,
    created_by      uuid,
    status          text NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'queued', 'in_progress', 'completed', 'failed', 'cancelled')),
    appointment_at  timestamptz,
    context_enc     bytea,                          -- encrypted scenario details
    scheduled_at    timestamptz NOT NULL,
    next_attempt_at timestamptz,
    queued_at       timestamptz,
    attempts        integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    max_attempts    integer NOT NULL DEFAULT 3 CHECK (max_attempts BETWEEN 1 AND 10),
    outcome         text,
    needs_staff     boolean NOT NULL DEFAULT false,
    idempotency_key text CHECK (length(idempotency_key) <= 200),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, idempotency_key),
    FOREIGN KEY (tenant_id, patient_id) REFERENCES patients (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, scenario_id) REFERENCES scenarios (tenant_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, created_by) REFERENCES users (tenant_id, id) ON DELETE RESTRICT,
    CHECK (status <> 'pending' OR next_attempt_at IS NOT NULL)
);
CREATE INDEX call_tasks_due_idx ON call_tasks (next_attempt_at) WHERE status = 'pending';
CREATE INDEX call_tasks_queued_idx ON call_tasks (queued_at) WHERE status = 'queued';
CREATE INDEX call_tasks_tenant_created_idx ON call_tasks (tenant_id, created_at DESC);
CREATE INDEX call_tasks_patient_idx ON call_tasks (tenant_id, patient_id);

-- One row per dial attempt.
CREATE TABLE call_attempts (
    id               uuid NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY,
    tenant_id        uuid NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    task_id          uuid NOT NULL,
    attempt_no       integer NOT NULL CHECK (attempt_no > 0),
    status           text NOT NULL DEFAULT 'dialing'
                     CHECK (status IN ('dialing', 'ringing', 'in_progress', 'completed', 'no_answer', 'busy', 'failed')),
    provider         text NOT NULL,                 -- e.g. twilio
    provider_call_id text,
    ai_call_id       text,
    outcome          text,
    patient_verified boolean NOT NULL DEFAULT false,
    summary_enc      bytea,                         -- encrypted
    transcript_enc   bytea,                         -- encrypted
    error_code       text,
    started_at       timestamptz NOT NULL DEFAULT now(),
    answered_at      timestamptz,
    ended_at         timestamptz,
    UNIQUE (tenant_id, id),
    UNIQUE (task_id, attempt_no),
    FOREIGN KEY (tenant_id, task_id) REFERENCES call_tasks (tenant_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX call_attempts_provider_uq ON call_attempts (provider, provider_call_id)
    WHERE provider_call_id IS NOT NULL;
CREATE INDEX call_attempts_tenant_started_idx ON call_attempts (tenant_id, started_at DESC);

-- Append-only audit trail (who did what, when). No personal data in details.
CREATE TABLE audit_log (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id   uuid NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    actor_type  text NOT NULL CHECK (actor_type IN ('user', 'system', 'platform')),
    actor_id    text,
    action      text NOT NULL CHECK (length(action) BETWEEN 1 AND 100),
    entity_type text,
    entity_id   text,
    request_id  text,
    client_ip   inet,
    details     jsonb NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX audit_log_tenant_time_idx ON audit_log (tenant_id, occurred_at DESC);

CREATE TRIGGER tenants_updated_at BEFORE UPDATE ON tenants FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER users_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER patients_updated_at BEFORE UPDATE ON patients FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER scenarios_updated_at BEFORE UPDATE ON scenarios FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER call_tasks_updated_at BEFORE UPDATE ON call_tasks FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Row-Level Security --------------------------------------------------------

ALTER TABLE tenants ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_self ON tenants TO app_rw
    USING (id = current_tenant_id()) WITH CHECK (id = current_tenant_id());

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE users FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON users TO app_rw
    USING (tenant_id = current_tenant_id()) WITH CHECK (tenant_id = current_tenant_id());

ALTER TABLE patients ENABLE ROW LEVEL SECURITY;
ALTER TABLE patients FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON patients TO app_rw
    USING (tenant_id = current_tenant_id()) WITH CHECK (tenant_id = current_tenant_id());

ALTER TABLE scenarios ENABLE ROW LEVEL SECURITY;
ALTER TABLE scenarios FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON scenarios TO app_rw
    USING (tenant_id = current_tenant_id()) WITH CHECK (tenant_id = current_tenant_id());

ALTER TABLE call_tasks ENABLE ROW LEVEL SECURITY;
ALTER TABLE call_tasks FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON call_tasks TO app_rw
    USING (tenant_id = current_tenant_id()) WITH CHECK (tenant_id = current_tenant_id());
-- The scheduler works across tenants, but only on tasks waiting for dispatch,
-- and (see column grants below) only sees IDs, status and timestamps.
CREATE POLICY scheduler_select ON call_tasks FOR SELECT TO app_scheduler
    USING (status IN ('pending', 'queued'));
CREATE POLICY scheduler_update ON call_tasks FOR UPDATE TO app_scheduler
    USING (status IN ('pending', 'queued')) WITH CHECK (status IN ('pending', 'queued'));

ALTER TABLE call_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE call_attempts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON call_attempts TO app_rw
    USING (tenant_id = current_tenant_id()) WITH CHECK (tenant_id = current_tenant_id());

ALTER TABLE audit_log ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_log FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON audit_log TO app_rw
    USING (tenant_id = current_tenant_id()) WITH CHECK (tenant_id = current_tenant_id());

-- Privileges (least privilege) -----------------------------------------------

REVOKE ALL ON tenants, users, patients, scenarios, call_tasks, call_attempts, audit_log FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO app_rw, app_scheduler;

GRANT SELECT, UPDATE ON tenants TO app_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON users, patients, scenarios, call_tasks, call_attempts TO app_rw;
GRANT SELECT, INSERT ON audit_log TO app_rw;  -- append-only: no UPDATE/DELETE

GRANT SELECT (id, tenant_id, status, next_attempt_at, queued_at) ON call_tasks TO app_scheduler;
GRANT UPDATE (status, next_attempt_at, queued_at) ON call_tasks TO app_scheduler;

-- Services check the schema version in their readiness probe.
GRANT SELECT ON goose_db_version TO app_rw, app_scheduler;

-- +goose Down
DROP TABLE IF EXISTS audit_log, call_attempts, call_tasks, scenarios, patients, users, tenants;
DROP FUNCTION IF EXISTS set_updated_at();
DROP FUNCTION IF EXISTS current_tenant_id();
-- Roles are cluster-wide and may be shared; they are intentionally not dropped.
