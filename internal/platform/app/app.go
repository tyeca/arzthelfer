// Package app is the common entry point of every service binary: logger,
// signal handling, telemetry and health, so each main() only wires its own
// dependencies.
package app

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/tyeca/arzthelfer/internal/platform/buildinfo"
	"github.com/tyeca/arzthelfer/internal/platform/env"
	"github.com/tyeca/arzthelfer/internal/platform/health"
	"github.com/tyeca/arzthelfer/internal/platform/logging"
	"github.com/tyeca/arzthelfer/internal/platform/telemetry"
)

// App carries the shared building blocks of a service.
type App struct {
	Name   string
	Log    *slog.Logger
	Env    *env.Reader
	Tel    *telemetry.Telemetry
	Health *health.Health
}

// Main runs fn until SIGINT/SIGTERM and exits non-zero on error.
// fn must return once ctx is cancelled, after its own graceful shutdown.
func Main(name string, fn func(ctx context.Context, a *App) error) {
	if err := run(name, fn); err != nil {
		os.Exit(1)
	}
}

func run(name string, fn func(ctx context.Context, a *App) error) error {
	r := &env.Reader{}
	log := logging.New(os.Stdout, name, r.String("LOG_LEVEL", "info"))
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tel, err := telemetry.Setup(ctx, name)
	if err != nil {
		log.Error("telemetry setup failed", "err", err)
		return err
	}
	a := &App{Name: name, Log: log, Env: r, Tel: tel, Health: health.New(log)}
	log.Info("starting", "commit", buildinfo.Commit)

	runErr := fn(ctx, a)
	if err := tel.Shutdown(context.WithoutCancel(ctx)); err != nil {
		log.Warn("telemetry shutdown", "err", err)
	}
	if runErr != nil {
		log.Error("fatal", "err", runErr)
		return runErr
	}
	log.Info("stopped")
	return nil
}
