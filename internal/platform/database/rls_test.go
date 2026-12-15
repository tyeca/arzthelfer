package database_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/database/dbtest"
)

type fixture struct {
	tenantA, tenantB   string
	patientA, patientB string
	scenarioA          string
}

// seed creates two practices with one patient each (as the admin user, which
// is how the platform owner provisions tenants).
func seed(t *testing.T, pool *pgxpool.Pool) fixture {
	t.Helper()
	ctx := context.Background()
	var f fixture
	q := func(dst *string, sql string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, sql, args...).Scan(dst); err != nil {
			t.Fatalf("seed %q: %v", sql, err)
		}
	}
	q(&f.tenantA, "INSERT INTO tenants (slug, name) VALUES ('praxis-a', 'Praxis A') RETURNING id")
	q(&f.tenantB, "INSERT INTO tenants (slug, name) VALUES ('praxis-b', 'Praxis B') RETURNING id")
	insPatient := "INSERT INTO patients (tenant_id, full_name_enc, phone_enc, phone_bidx) VALUES ($1, '\\x01', '\\x02', $2) RETURNING id"
	q(&f.patientA, insPatient, f.tenantA, []byte("a"))
	q(&f.patientB, insPatient, f.tenantB, []byte("b"))
	q(&f.scenarioA, "INSERT INTO scenarios (tenant_id, key, name, kind) VALUES ($1, 'reminder', 'Erinnerung', 'reminder') RETURNING id", f.tenantA)
	return f
}

func countPatients(ctx context.Context, tx pgx.Tx) (int, error) {
	var n int
	err := tx.QueryRow(ctx, "SELECT count(*) FROM patients").Scan(&n)
	return n, err
}

func TestTenantIsolation(t *testing.T) {
	pool := dbtest.New(t)
	f := seed(t, pool)
	ctx := context.Background()

	// A practice sees only its own patients.
	err := dbtest.AsRole(ctx, t, pool, "app_rw", f.tenantA, func(tx pgx.Tx) error {
		n, err := countPatients(ctx, tx)
		if err != nil {
			return err
		}
		if n != 1 {
			t.Errorf("tenant A sees %d patients, want 1", n)
		}
		var id string
		if err := tx.QueryRow(ctx, "SELECT id FROM patients").Scan(&id); err != nil {
			return err
		}
		if id != f.patientA {
			t.Errorf("tenant A sees patient %s of another tenant", id)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// No tenant in the transaction: nothing is visible.
	err = dbtest.AsRole(ctx, t, pool, "app_rw", "", func(tx pgx.Tx) error {
		n, err := countPatients(ctx, tx)
		if err == nil && n != 0 {
			t.Errorf("without tenant: %d patients visible, want 0", n)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	// Writing a row for another tenant is rejected by the policy.
	err = dbtest.AsRole(ctx, t, pool, "app_rw", f.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO patients (tenant_id, full_name_enc, phone_enc, phone_bidx) VALUES ($1, '\\x01', '\\x02', '\\x03')", f.tenantB)
		return err
	})
	if !isCode(err, "42501") {
		t.Errorf("cross-tenant insert: got %v, want RLS violation (42501)", err)
	}

	// Updating another tenant's rows silently affects nothing.
	err = dbtest.AsRole(ctx, t, pool, "app_rw", f.tenantA, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE patients SET preferred_language = 'en' WHERE id = $1", f.patientB)
		if err == nil && tag.RowsAffected() != 0 {
			t.Errorf("tenant A updated tenant B's patient")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCompositeForeignKeyBlocksCrossTenantReference(t *testing.T) {
	pool := dbtest.New(t)
	f := seed(t, pool)
	ctx := context.Background()
	// Even the admin (no RLS) cannot attach tenant A's task to tenant B's patient.
	_, err := pool.Exec(ctx, `INSERT INTO call_tasks (tenant_id, patient_id, scenario_id, scheduled_at, next_attempt_at)
		VALUES ($1, $2, $3, now(), now())`, f.tenantA, f.patientB, f.scenarioA)
	if !isCode(err, "23503") {
		t.Fatalf("got %v, want foreign key violation (23503)", err)
	}
}

func TestAuditLogIsAppendOnly(t *testing.T) {
	pool := dbtest.New(t)
	f := seed(t, pool)
	ctx := context.Background()
	err := dbtest.AsRole(ctx, t, pool, "app_rw", f.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO audit_log (tenant_id, actor_type, action) VALUES ($1, 'system', 'test')", f.tenantA)
		return err
	})
	if err != nil {
		t.Fatalf("insert audit: %v", err)
	}
	for _, stmt := range []string{"UPDATE audit_log SET action = 'x'", "DELETE FROM audit_log"} {
		err := dbtest.AsRole(ctx, t, pool, "app_rw", f.tenantA, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, stmt)
			return err
		})
		if !isCode(err, "42501") {
			t.Errorf("%s: got %v, want permission denied", stmt, err)
		}
	}
}

func TestSchedulerRoleSeesOnlyDispatchColumns(t *testing.T) {
	pool := dbtest.New(t)
	f := seed(t, pool)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO call_tasks (tenant_id, patient_id, scenario_id, scheduled_at, next_attempt_at)
		VALUES ($1, $2, $3, now(), now())`, f.tenantA, f.patientA, f.scenarioA); err != nil {
		t.Fatal(err)
	}
	err := dbtest.AsRole(ctx, t, pool, "app_scheduler", "", func(tx pgx.Tx) error {
		var n int
		return tx.QueryRow(ctx, "SELECT count(id) FROM call_tasks WHERE status = 'pending'").Scan(&n)
	})
	if err != nil {
		t.Fatalf("scheduler cannot read dispatch columns: %v", err)
	}
	for _, stmt := range []string{"SELECT context_enc FROM call_tasks", "SELECT count(*) FROM patients"} {
		err := dbtest.AsRole(ctx, t, pool, "app_scheduler", "", func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, stmt)
			return err
		})
		if !isCode(err, "42501") {
			t.Errorf("%s: got %v, want permission denied", stmt, err)
		}
	}
}

func TestWithTenant(t *testing.T) {
	if err := database.WithTenant(context.Background(), nil, "not-a-uuid", nil); !errors.Is(err, database.ErrNoTenant) {
		t.Fatalf("got %v, want ErrNoTenant", err)
	}
	pool := dbtest.New(t)
	f := seed(t, pool)
	ctx := context.Background()
	// Run as app_rw through WithTenant on a dedicated connection.
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SET ROLE app_rw"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = conn.Exec(ctx, "RESET ROLE") }()
	err = database.WithTenant(ctx, conn, f.tenantB, func(tx pgx.Tx) error {
		n, err := countPatients(ctx, tx)
		if err == nil && n != 1 {
			t.Errorf("tenant B sees %d patients, want 1", n)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// The tenant setting must not outlive the transaction.
	var v *string
	if err := conn.QueryRow(ctx, "SELECT NULLIF(current_setting('app.tenant_id', true), '')").Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v != nil {
		t.Errorf("tenant setting leaked after commit: %q", *v)
	}
}

func TestSchemaCheck(t *testing.T) {
	pool := dbtest.New(t)
	if err := database.SchemaCheck(pool)(context.Background()); err != nil {
		t.Fatalf("migrated schema reported as outdated: %v", err)
	}
}

func isCode(err error, code string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == code
}
