// Command worker executes queued jobs (call attempts) from Redis.
package main

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/tyeca/arzthelfer/internal/modules/tasks"
	"github.com/tyeca/arzthelfer/internal/platform/app"
	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/httpserver"
	"github.com/tyeca/arzthelfer/internal/platform/queue"
	"github.com/tyeca/arzthelfer/internal/platform/redisclient"
)

func main() { app.Main("worker", run) }

func run(ctx context.Context, a *app.App) error {
	dbURL := a.Env.RequiredSecret("DATABASE_URL")
	redisURL := a.Env.RequiredSecret("REDIS_URL")
	concurrency := a.Env.Int("WORKER_CONCURRENCY", 8)
	jobTimeout := a.Env.Duration("WORKER_JOB_TIMEOUT", 6*time.Minute)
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

	exec := &tasks.Executor{DB: db, Log: a.Log}
	handlers := map[string]queue.Handler{tasks.JobCallTask: exec.Handle}
	dispatch := func(ctx context.Context, job queue.Job) error {
		h, ok := handlers[job.Type]
		if !ok {
			return errors.Join(queue.ErrPermanent, errors.New("no handler for job type "+job.Type))
		}
		return h(ctx, job)
	}

	host, _ := os.Hostname()
	consumerDone := make(chan error, 1)
	go func() {
		consumerDone <- queue.New(rdb, "calls").Consume(ctx, a.Log, queue.ConsumerConfig{
			Name:        host,
			Concurrency: concurrency,
			JobTimeout:  jobTimeout,
			Metrics:     queue.NewMetrics(a.Tel.Registry),
		}, dispatch)
	}()

	router := httpserver.NewRouter(a.Log, httpCfg, a.Tel, a.Health)
	httpErr := httpserver.Run(ctx, a.Log, httpCfg, router, a.Tel, a.Health)
	a.Log.Info("waiting for running jobs to finish")
	return errors.Join(httpErr, <-consumerDone)
}
