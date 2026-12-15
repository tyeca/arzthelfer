// Command api is the Arzthelfer AI HTTP service (prototype, phase 2):
// it places outbound reminder calls and receives Twilio/OpenAI webhooks.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // Europe/Berlin in a minimal container

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/tyeca/arzthelfer/internal/config"
	"github.com/tyeca/arzthelfer/internal/modules/calls"
	"github.com/tyeca/arzthelfer/internal/modules/telephony/twilio"
	"github.com/tyeca/arzthelfer/internal/modules/voiceai/openai"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	store, err := calls.NewStore(cfg.ResultsFile)
	if err != nil {
		log.Error("store", "err", err)
		os.Exit(1)
	}
	svc := calls.NewService(cfg, store, twilio.New(cfg.TwilioAccountSID, cfg.TwilioAuthToken), openai.New(cfg.OpenAIAPIKey), log)

	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	svc.Routes(r)

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Info("listening", "addr", cfg.ListenAddr, "public_url", cfg.PublicBaseURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server", "err", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
