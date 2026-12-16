// Command api is the Arzthelfer AI HTTP service: the call API and the
// Twilio / OpenAI webhooks.
package main

import (
	"context"
	"time"
	_ "time/tzdata" // Europe/Berlin in a minimal container

	"github.com/tyeca/arzthelfer/internal/config"
	"github.com/tyeca/arzthelfer/internal/modules/calls"
	"github.com/tyeca/arzthelfer/internal/modules/telephony/twilio"
	"github.com/tyeca/arzthelfer/internal/modules/voiceai/openai"
	"github.com/tyeca/arzthelfer/internal/platform/app"
	"github.com/tyeca/arzthelfer/internal/platform/httpserver"
)

func main() { app.Main("api", run) }

func run(ctx context.Context, a *app.App) error {
	httpCfg := httpserver.LoadConfig(a.Env, ":8080")
	cfg, err := config.Load(a.Env)
	if err != nil {
		return err
	}
	// Running conversations get this long to finish on shutdown.
	callDrain := a.Env.Duration("CALL_DRAIN_TIMEOUT", cfg.MaxCallDuration+30*time.Second)
	if err := a.Env.Err(); err != nil {
		return err
	}

	store, err := calls.NewStore(cfg.ResultsFile)
	if err != nil {
		return err
	}
	svc := calls.NewService(cfg, store, twilio.New(cfg.TwilioAccountSID, cfg.TwilioAuthToken), openai.New(cfg.OpenAIAPIKey), a.Log)

	router := httpserver.NewRouter(a.Log, httpCfg, a.Tel, a.Health)
	svc.Routes(router)

	// Shutdown order: stop accepting new calls, let running calls finish
	// while webhooks are still served, then stop the HTTP server.
	httpCtx, stopHTTP := context.WithCancel(context.WithoutCancel(ctx))
	defer stopHTTP()
	go func() {
		<-ctx.Done()
		a.Log.Info("shutdown: waiting for running calls", "timeout", callDrain.String())
		dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), callDrain)
		defer cancel()
		if err := svc.Shutdown(dctx); err != nil {
			a.Log.Warn("shutdown", "err", err)
		}
		stopHTTP()
	}()

	a.Log.Info("api ready", "public_url", cfg.PublicBaseURL, "hooks_url", cfg.HooksBaseURL)
	return httpserver.Run(httpCtx, a.Log, httpCfg, router, a.Tel, a.Health)
}
