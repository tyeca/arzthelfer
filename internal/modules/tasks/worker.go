package tasks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/tyeca/arzthelfer/internal/modules/scenarios"
	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/queue"
)

// Dialer places the phone call of an attempt (implemented by the calls module).
type Dialer interface {
	// Dial starts the call to "to" carrying ref, and returns the provider's call ID.
	Dial(ctx context.Context, ref, to string) (string, error)
}

// PermanentDialError marks a dial error that a retry cannot fix (e.g. the
// provider rejects the number).
type PermanentDialError struct{ Code string }

func (e *PermanentDialError) Error() string { return "dial rejected: " + e.Code }

// Executor handles call.task jobs in the worker: it claims the task, places
// the call and returns. The conversation itself runs in the api (webhooks);
// the result arrives there and Engine.Finish decides retries.
type Executor struct {
	Engine *Engine
	Dialer Dialer
	Log    *slog.Logger
}

// Handle is idempotent: a job for a task that is no longer "queued" (already
// done, cancelled, or a duplicate delivery) is acknowledged without effect.
func (x *Executor) Handle(ctx context.Context, job queue.Job) error {
	var p CallTaskPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil || !database.IsUUID(p.TaskID) {
		return fmt.Errorf("%w: bad payload", queue.ErrPermanent)
	}
	plan, err := x.Engine.Begin(ctx, job.TenantID, p.TaskID)
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, database.ErrNoTenant):
		return fmt.Errorf("%w: task not found for tenant", queue.ErrPermanent)
	case err != nil:
		return err // transient (database down): the queue retries
	case plan == nil:
		return nil
	}
	log := x.Log.With("task_id", plan.TaskID, "attempt_id", plan.AttemptID, "attempt_no", plan.AttemptNo)
	sid, err := x.Dialer.Dial(ctx, plan.Ref(), plan.To)
	if err != nil {
		var perm *PermanentDialError
		permanent := errors.As(err, &perm)
		code := "dial_error"
		if permanent {
			code = perm.Code
		}
		log.ErrorContext(ctx, "dial failed", "err", err, "permanent", permanent)
		// Bookkeeping must happen even if the job context is ending.
		bg := context.WithoutCancel(ctx)
		if _, ferr := x.Engine.Finish(bg, plan.TenantID, plan.AttemptID, AttemptFailed, scenarios.OutcomeFailed, code, permanent); ferr != nil {
			return ferr
		}
		return nil
	}
	if err := x.Engine.Dialed(context.WithoutCancel(ctx), plan.TenantID, plan.AttemptID, sid); err != nil {
		log.ErrorContext(ctx, "store provider call id", "err", err)
	}
	log.InfoContext(ctx, "call placed", "provider_call_id", sid)
	return nil
}
