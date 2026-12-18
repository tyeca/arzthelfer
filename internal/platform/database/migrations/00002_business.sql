-- Stage 3: business logic.
--   * staff login (password hash, sessions) with SECURITY DEFINER lookups,
--     because a login or a session cookie arrives before the tenant is known;
--   * consent history per patient (who recorded which consent, when, how);
--   * scenario settings, task fields for staff hand-off and retries;
--   * the scheduler may also recover calls that got stuck "in_progress".

-- +goose Up

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_auth') THEN
        CREATE ROLE app_auth NOLOGIN;
    END IF;
EXCEPTION
    WHEN duplicate_object OR unique_violation THEN NULL;
END
$$;
-- +goose StatementEnd

-- Needed to make app_auth the owner of the lookup functions below.
GRANT app_auth TO CURRENT_USER;

-- Staff login ---------------------------------------------------------------

ALTER TABLE users
    ADD COLUMN password_hash text CHECK (length(password_hash) <= 500),
    ADD COLUMN last_login_at timestamptz;
-- One login = one practice (MVP). Emails are stored lower-case (CHECK in 00001).
CREATE UNIQUE INDEX users_email_global_uq ON users (email);

CREATE TABLE sessions (
    id           uuid NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY,
    tenant_id    uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id      uuid NOT NULL,
    token_hash   bytea NOT NULL UNIQUE,       -- SHA-256 of the cookie value; the token itself is never stored
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    client_ip    inet,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX sessions_user_idx ON sessions (tenant_id, user_id);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

ALTER TABLE sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE sessions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sessions TO app_rw
    USING (tenant_id = current_tenant_id()) WITH CHECK (tenant_id = current_tenant_id());
REVOKE ALL ON sessions FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON sessions TO app_rw;

-- app_auth only reads what a login / session check needs, across tenants.
-- Nobody logs in as app_auth: it only owns the two functions below.
CREATE POLICY auth_lookup ON users FOR SELECT TO app_auth USING (true);
CREATE POLICY auth_lookup ON tenants FOR SELECT TO app_auth USING (true);
CREATE POLICY auth_lookup ON sessions FOR SELECT TO app_auth USING (true);
GRANT USAGE ON SCHEMA public TO app_auth;
GRANT SELECT (id, tenant_id, email, role, status, password_hash) ON users TO app_auth;
GRANT SELECT (id, status) ON tenants TO app_auth;
GRANT SELECT (id, tenant_id, user_id, token_hash, expires_at) ON sessions TO app_auth;

-- Login: the account for an email (password is checked by the application).
CREATE FUNCTION auth_lookup_login(p_email text)
    RETURNS TABLE (user_id uuid, tenant_id uuid, password_hash text, user_status text, tenant_status text)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path = public, pg_temp
    AS $$
        SELECT u.id, u.tenant_id, u.password_hash, u.status, t.status
        FROM users u JOIN tenants t ON t.id = u.tenant_id
        WHERE u.email = lower(p_email)
    $$;

-- Session check: the user behind a valid, unexpired session token hash.
CREATE FUNCTION auth_lookup_session(p_token_hash bytea)
    RETURNS TABLE (session_id uuid, user_id uuid, tenant_id uuid, role text, expires_at timestamptz)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path = public, pg_temp
    AS $$
        SELECT s.id, u.id, u.tenant_id, u.role, s.expires_at
        FROM sessions s
        JOIN users u ON u.tenant_id = s.tenant_id AND u.id = s.user_id
        JOIN tenants t ON t.id = s.tenant_id
        WHERE s.token_hash = p_token_hash
          AND s.expires_at > now()
          AND u.status = 'active'
          AND t.status = 'active'
    $$;

ALTER FUNCTION auth_lookup_login(text) OWNER TO app_auth;
ALTER FUNCTION auth_lookup_session(bytea) OWNER TO app_auth;
REVOKE ALL ON FUNCTION auth_lookup_login(text), auth_lookup_session(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_lookup_login(text), auth_lookup_session(bytea) TO app_rw;

-- Consent history (append-only) ----------------------------------------------

CREATE TABLE patient_consents (
    id          uuid NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY,
    tenant_id   uuid NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    patient_id  uuid NOT NULL,
    status      text NOT NULL CHECK (status IN ('granted', 'revoked')),
    source      text NOT NULL CHECK (source IN ('paper', 'verbal', 'online', 'patient_request', 'call', 'import')),
    recorded_by uuid,                              -- staff user; NULL = system (e.g. "do not call" said in a call)
    recorded_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, patient_id) REFERENCES patients (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, recorded_by) REFERENCES users (tenant_id, id) ON DELETE SET NULL (recorded_by)
);
CREATE INDEX patient_consents_patient_idx ON patient_consents (tenant_id, patient_id, recorded_at DESC);

ALTER TABLE patient_consents ENABLE ROW LEVEL SECURITY;
ALTER TABLE patient_consents FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON patient_consents TO app_rw
    USING (tenant_id = current_tenant_id()) WITH CHECK (tenant_id = current_tenant_id());
REVOKE ALL ON patient_consents FROM PUBLIC;
GRANT SELECT, INSERT ON patient_consents TO app_rw;

-- Scenarios -----------------------------------------------------------------

ALTER TABLE scenarios
    ADD COLUMN max_attempts integer NOT NULL DEFAULT 3 CHECK (max_attempts BETWEEN 1 AND 10);

-- Tasks and attempts ----------------------------------------------------------

ALTER TABLE call_tasks
    ADD COLUMN staff_reason        text CHECK (length(staff_reason) <= 100),
    ADD COLUMN callback_wish_enc   bytea,
    ADD COLUMN last_attempt_id     uuid,
    ADD COLUMN resolved_at         timestamptz,
    ADD COLUMN resolved_by         uuid,
    ADD COLUMN resolution_note_enc bytea,
    ADD CONSTRAINT call_tasks_resolved_by_fk FOREIGN KEY (tenant_id, resolved_by) REFERENCES users (tenant_id, id) ON DELETE SET NULL (resolved_by);
CREATE INDEX call_tasks_needs_staff_idx ON call_tasks (tenant_id, updated_at DESC) WHERE needs_staff;
CREATE INDEX call_tasks_stale_idx ON call_tasks (updated_at) WHERE status = 'in_progress';

ALTER TABLE call_attempts
    ADD COLUMN callback_wish_enc bytea;
CREATE INDEX call_attempts_task_idx ON call_attempts (tenant_id, task_id, attempt_no DESC);

-- Scheduler: may also see calls stuck "in_progress" (the api replica running
-- the call died before the result came in) and hand them back to "pending".
DROP POLICY scheduler_select ON call_tasks;
DROP POLICY scheduler_update ON call_tasks;
CREATE POLICY scheduler_select ON call_tasks FOR SELECT TO app_scheduler
    USING (status IN ('pending', 'queued', 'in_progress'));
CREATE POLICY scheduler_update ON call_tasks FOR UPDATE TO app_scheduler
    USING (status IN ('pending', 'queued', 'in_progress')) WITH CHECK (status IN ('pending', 'queued'));
GRANT SELECT (updated_at) ON call_tasks TO app_scheduler;

-- +goose Down
REVOKE SELECT (updated_at) ON call_tasks FROM app_scheduler;
DROP POLICY scheduler_select ON call_tasks;
DROP POLICY scheduler_update ON call_tasks;
CREATE POLICY scheduler_select ON call_tasks FOR SELECT TO app_scheduler
    USING (status IN ('pending', 'queued'));
CREATE POLICY scheduler_update ON call_tasks FOR UPDATE TO app_scheduler
    USING (status IN ('pending', 'queued')) WITH CHECK (status IN ('pending', 'queued'));
DROP INDEX IF EXISTS call_attempts_task_idx;
ALTER TABLE call_attempts DROP COLUMN callback_wish_enc;
DROP INDEX IF EXISTS call_tasks_stale_idx;
DROP INDEX IF EXISTS call_tasks_needs_staff_idx;
ALTER TABLE call_tasks
    DROP CONSTRAINT call_tasks_resolved_by_fk,
    DROP COLUMN resolution_note_enc,
    DROP COLUMN resolved_by,
    DROP COLUMN resolved_at,
    DROP COLUMN last_attempt_id,
    DROP COLUMN callback_wish_enc,
    DROP COLUMN staff_reason;
ALTER TABLE scenarios DROP COLUMN max_attempts;
DROP TABLE patient_consents;
DROP FUNCTION auth_lookup_session(bytea);
DROP FUNCTION auth_lookup_login(text);
DROP POLICY auth_lookup ON users;
DROP POLICY auth_lookup ON tenants;
DROP TABLE sessions;
DROP INDEX users_email_global_uq;
ALTER TABLE users DROP COLUMN last_login_at, DROP COLUMN password_hash;
