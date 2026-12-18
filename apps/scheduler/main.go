// Command scheduler moves due call tasks from PostgreSQL into the job queue
// and recovers tasks that got stuck. Several replicas may run at once.
package main

import (
	"context"
	"time"

	"github.com/tyeca/arzthelfer/internal/modules/tasks"
	"github.com/tyeca/arzthelfer/internal/platform/app"
	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/httpserver"
	"github.com/tyeca/arzthelfer/internal/platform/queue"
	"github.com/tyeca/arzthelfer/internal/platform/redisclient"
)

func main() { app.Main("scheduler", run) }

func run(ctx context.Context, a *app.App) error {
	// Connect as a login user that is a member of app_scheduler (not app_rw).
	dbURL := a.Env.RequiredSecret("DATABASE_URL")
	redisURL := a.Env.RequiredSecret("REDIS_URL")
	interval := a.Env.Duration("SCHEDULER_INTERVAL", 5*time.Second)
	batch := a.Env.Int("SCHEDULER_BATCH_SIZE", 100)
	stuck := a.Env.Duration("SCHEDULER_STUCK_AFTER", 15*time.Minute)
	stale := a.Env.Duration("SCHEDULER_STALE_CALL_AFTER", 15*time.Minute)
	httpCfg := httpserver.LoadConfig(a.Env, ":8080")
	if err := a.Env.Err(); err != nil {
		return err
	}

	db, err := database.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer db.Close()
	rdb, err := redisclient.Open(ctx, redisURL)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	a.Health.Add("postgres", db.Ping)
	a.Health.Add("schema", database.SchemaCheck(db))
	a.Health.Add("redis", func(ctx context.Context) error { return rdb.Ping(ctx).Err() })

	d := &tasks.Dispatcher{DB: db, Queue: queue.New(rdb, "calls"), Log: a.Log, BatchSize: batch, StuckAfter: stuck, StaleAfter: stale}
	done := make(chan struct{})
	go func() {
		d.Run(ctx, interval)
		close(done)
	}()

	router := httpserver.NewRouter(a.Log, httpCfg, a.Tel, a.Health)
	err = httpserver.Run(ctx, a.Log, httpCfg, router, a.Tel, a.Health)
	<-done
	return err
}
