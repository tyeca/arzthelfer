// Package tasks owns call tasks: "call this patient for this purpose", with
// retries. This file is the dispatcher used by the scheduler service.
package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/queue"
)

// JobCallTask is the queue job type for "execute the next attempt of a task".
const JobCallTask = "call.task"

// CallTaskPayload is the job payload. IDs only, never personal data.
type CallTaskPayload struct {
	TaskID string `json:"task_id"`
}

// Dispatcher moves due tasks from PostgreSQL into the Redis queue.
//
// It is safe to run several scheduler replicas: rows are claimed with
// FOR UPDATE SKIP LOCKED, so each due task is picked by exactly one of them.
// A task is enqueued inside the claiming transaction; if enqueueing fails,
// the transaction rolls back and the task stays pending. If the commit fails
// after a successful enqueue, the worker sees a task that is not "queued"
// and drops the job (handlers are idempotent).
type Dispatcher struct {
	DB         *pgxpool.Pool
	Queue      *queue.Queue
	Log        *slog.Logger
	BatchSize  int           // tasks per tick (default 100)
	StuckAfter time.Duration // re-dispatch tasks queued longer than this (default 15m)
	StaleAfter time.Duration // recover tasks in_progress longer than this (default 15m)
}

const claimDue = `
WITH due AS (
    SELECT id FROM call_tasks
    WHERE status = 'pending' AND next_attempt_at <= now()
    ORDER BY next_attempt_at
    LIMIT $1
    FOR UPDATE SKIP LOCKED
)
UPDATE call_tasks t
SET status = 'queued', queued_at = now()
FROM due
WHERE t.id = due.id
RETURNING t.id, t.tenant_id`

// Tick dispatches one batch and returns how many tasks were enqueued.
func (d *Dispatcher) Tick(ctx context.Context) (int, error) {
	batch := d.batch()
	n := 0
	err := database.InTx(ctx, d.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, claimDue, batch)
		if err != nil {
			return err
		}
		type due struct{ id, tenant string }
		var list []due
		for rows.Next() {
			var t due
			if err := rows.Scan(&t.id, &t.tenant); err != nil {
				rows.Close()
				return err
			}
			list = append(list, t)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, t := range list {
			payload, _ := json.Marshal(CallTaskPayload{TaskID: t.id})
			if _, err := d.Queue.Enqueue(ctx, queue.Job{Type: JobCallTask, TenantID: t.tenant, Payload: payload}); err != nil {
				return fmt.Errorf("enqueue task %s: %w", t.id, err)
			}
		}
		n = len(list)
		return nil
	})
	return n, err
}

// RequeueStuck returns tasks that were queued but never picked up (for
// example because Redis lost data) to pending.
func (d *Dispatcher) RequeueStuck(ctx context.Context) (int64, error) {
	after := d.StuckAfter
	if after <= 0 {
		after = 15 * time.Minute
	}
	tag, err := d.DB.Exec(ctx, `
		UPDATE call_tasks SET status = 'pending', next_attempt_at = now(), queued_at = NULL
		WHERE status = 'queued' AND queued_at < now() - make_interval(secs => $1)`, after.Seconds())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// RecoverStale hands tasks back to "pending" that have been "in_progress"
// for longer than any call can take: the api replica running the call died
// before the result came in. The worker then closes the open attempt (keeping
// a result the assistant may already have saved) and continues.
func (d *Dispatcher) RecoverStale(ctx context.Context) (int64, error) {
	after := d.StaleAfter
	if after <= 0 {
		after = 15 * time.Minute
	}
	tag, err := d.DB.Exec(ctx, `
		UPDATE call_tasks SET status = 'pending', next_attempt_at = now(), queued_at = NULL
		WHERE status = 'in_progress' AND updated_at < now() - make_interval(secs => $1)`, after.Seconds())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// Run ticks every interval until ctx is cancelled. A tick that filled the
// whole batch is followed immediately by the next one.
func (d *Dispatcher) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	lastStuck := time.Time{}
	for {
		n, err := d.Tick(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			d.Log.Error("dispatch failed", "err", err)
		case n > 0:
			d.Log.Info("tasks dispatched", "count", n)
		}
		if time.Since(lastStuck) > time.Minute {
			lastStuck = time.Now()
			if m, err := d.RequeueStuck(ctx); err != nil && ctx.Err() == nil {
				d.Log.Error("requeue stuck tasks failed", "err", err)
			} else if m > 0 {
				d.Log.Warn("stuck tasks returned to pending", "count", m)
			}
			if m, err := d.RecoverStale(ctx); err != nil && ctx.Err() == nil {
				d.Log.Error("recover stale calls failed", "err", err)
			} else if m > 0 {
				d.Log.Warn("stale calls returned to pending", "count", m)
			}
		}
		if err == nil && n == d.batch() {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (d *Dispatcher) batch() int {
	if d.BatchSize <= 0 {
		return 100
	}
	return d.BatchSize
}
