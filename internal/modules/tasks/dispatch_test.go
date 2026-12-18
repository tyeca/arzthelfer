package tasks

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/tyeca/arzthelfer/internal/platform/database/dbtest"
	"github.com/tyeca/arzthelfer/internal/platform/queue"
)

func TestDispatcherClaimsDueTasksOnce(t *testing.T) {
	admin := dbtest.New(t)
	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("TEST_REDIS_URL not set")
	}
	opts, _ := redis.ParseURL(redisURL)
	rdb := redis.NewClient(opts)
	defer rdb.Close()
	ctx := context.Background()

	var tenant, patient, scenario string
	must := func(dst *string, sql string, args ...any) {
		t.Helper()
		if err := admin.QueryRow(ctx, sql, args...).Scan(dst); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	must(&tenant, "INSERT INTO tenants (slug, name) VALUES ('praxis', 'P') RETURNING id")
	must(&patient, "INSERT INTO patients (tenant_id, full_name_enc, phone_enc, phone_bidx) VALUES ($1, '\\x01', '\\x02', '\\x03') RETURNING id", tenant)
	must(&scenario, "INSERT INTO scenarios (tenant_id, key, name, kind) VALUES ($1, 'r', 'R', 'reminder') RETURNING id", tenant)
	var due, future string
	ins := "INSERT INTO call_tasks (tenant_id, patient_id, scenario_id, scheduled_at, next_attempt_at) VALUES ($1, $2, $3, now(), now() + $4::interval) RETURNING id"
	must(&due, ins, tenant, patient, scenario, "-1 minute")
	must(&future, ins, tenant, patient, scenario, "1 hour")

	q := queue.New(rdb, "dispatch-test-"+tenant)
	defer rdb.Del(ctx, "queue:dispatch-test-"+tenant)
	d := &Dispatcher{DB: dbtest.PoolAs(t, admin, "app_scheduler"), Queue: q, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	n, err := d.Tick(ctx)
	if err != nil {
		t.Fatalf("tick as app_scheduler: %v", err)
	}
	if n != 1 {
		t.Fatalf("dispatched %d tasks, want 1", n)
	}
	if n, _ := d.Tick(ctx); n != 0 {
		t.Fatalf("second tick dispatched %d, want 0 (already queued)", n)
	}

	msgs, err := rdb.XRange(ctx, "queue:dispatch-test-"+tenant, "-", "+").Result()
	if err != nil || len(msgs) != 1 {
		t.Fatalf("stream has %d messages (%v), want 1", len(msgs), err)
	}
	var job queue.Job
	_ = json.Unmarshal([]byte(msgs[0].Values["job"].(string)), &job)
	var p CallTaskPayload
	_ = json.Unmarshal(job.Payload, &p)
	if job.Type != JobCallTask || job.TenantID != tenant || p.TaskID != due {
		t.Errorf("unexpected job %+v payload %+v", job, p)
	}

	var status string
	must(&status, "SELECT status FROM call_tasks WHERE id = $1", due)
	if status != "queued" {
		t.Errorf("due task status %q, want queued", status)
	}
	must(&status, "SELECT status FROM call_tasks WHERE id = $1", future)
	if status != "pending" {
		t.Errorf("future task status %q, want pending", status)
	}

	// A task stuck in "queued" goes back to pending.
	if _, err := admin.Exec(ctx, "UPDATE call_tasks SET queued_at = now() - interval '1 hour' WHERE id = $1", due); err != nil {
		t.Fatal(err)
	}
	if m, err := d.RequeueStuck(ctx); err != nil || m != 1 {
		t.Fatalf("RequeueStuck = %d, %v; want 1", m, err)
	}

	// A call stuck "in_progress" (its api replica died) goes back to pending,
	// with the scheduler's restricted role.
	if _, err := admin.Exec(ctx, "UPDATE call_tasks SET status = 'in_progress', updated_at = now() - interval '1 hour' WHERE id = $1", future); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "ALTER TABLE call_tasks DISABLE TRIGGER call_tasks_updated_at"); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "UPDATE call_tasks SET updated_at = now() - interval '1 hour' WHERE id = $1", future); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "ALTER TABLE call_tasks ENABLE TRIGGER call_tasks_updated_at"); err != nil {
		t.Fatal(err)
	}
	if m, err := d.RecoverStale(ctx); err != nil || m != 1 {
		t.Fatalf("RecoverStale = %d, %v; want 1", m, err)
	}
	must(&status, "SELECT status FROM call_tasks WHERE id = $1", future)
	if status != "pending" {
		t.Errorf("stale task status %q, want pending", status)
	}
}
