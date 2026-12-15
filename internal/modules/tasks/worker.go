package tasks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/queue"
)

// ErrDialingNotImplemented: placing calls from stored tasks is stage 3.
// Until then the worker validates the job and dead-letters it.
var ErrDialingNotImplemented = errors.New("dialing stored call tasks is implemented in stage 3")

// Executor handles call.task jobs in the worker.
type Executor struct {
	DB  *pgxpool.Pool
	Log *slog.Logger
}

// Handle is idempotent: a job for a task that is no longer "queued" (already
// done, cancelled, or a duplicate delivery) is acknowledged without effect.
func (e *Executor) Handle(ctx context.Context, job queue.Job) error {
	var p CallTaskPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil || p.TaskID == "" {
		return fmt.Errorf("%w: bad payload", queue.ErrPermanent)
	}
	var status string
	err := database.WithTenant(ctx, e.DB, job.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT status FROM call_tasks WHERE id = $1 FOR UPDATE", p.TaskID).Scan(&status)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, database.ErrNoTenant):
		return fmt.Errorf("%w: task not found for tenant", queue.ErrPermanent)
	case err != nil:
		return err // transient (database down): retry
	case status != "queued":
		e.Log.InfoContext(ctx, "task no longer queued, skipping", "task_id", p.TaskID, "status", status)
		return nil
	}
	return fmt.Errorf("%w: %w", queue.ErrPermanent, ErrDialingNotImplemented)
}
