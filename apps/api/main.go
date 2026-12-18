// Command api is the Arzthelfer AI HTTP service: the practice API (/v1,
// used by the panel) and the Twilio / OpenAI webhooks that run live calls.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"
	_ "time/tzdata" // Europe/Berlin in a minimal container

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tyeca/arzthelfer/internal/config"
	"github.com/tyeca/arzthelfer/internal/modules/auth"
	"github.com/tyeca/arzthelfer/internal/modules/calls"
	"github.com/tyeca/arzthelfer/internal/modules/patients"
	"github.com/tyeca/arzthelfer/internal/modules/scenarios"
	"github.com/tyeca/arzthelfer/internal/modules/tasks"
	"github.com/tyeca/arzthelfer/internal/modules/tenants"
	"github.com/tyeca/arzthelfer/internal/modules/voiceai/openai"
	"github.com/tyeca/arzthelfer/internal/platform/app"
	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/fieldcrypto"
	"github.com/tyeca/arzthelfer/internal/platform/httpjson"
	"github.com/tyeca/arzthelfer/internal/platform/httpserver"
)

func main() { app.Main("api", run) }

func run(ctx context.Context, a *app.App) error {
	httpCfg := httpserver.LoadConfig(a.Env, ":8080")
	cfg, err := config.Load(a.Env)
	if err != nil {
		return err
	}
	// Connect as a login user that is a member of app_rw.
	dbURL := a.Env.RequiredSecret("DATABASE_URL")
	keys := fieldcrypto.FromEnv(a.Env)
	sessionTTL := a.Env.Duration("SESSION_TTL", 12*time.Hour)
	// Running conversations get this long to finish on shutdown.
	callDrain := a.Env.Duration("CALL_DRAIN_TIMEOUT", cfg.MaxCallDuration+30*time.Second)
	if err := a.Env.Err(); err != nil {
		return err
	}

	db, err := database.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer db.Close()
	a.Health.Add("postgres", db.Ping)
	a.Health.Add("schema", database.SchemaCheck(db))

	engine := &tasks.Engine{DB: db, Keys: keys, Log: a.Log, Rules: rules(cfg)}
	svc := calls.NewService(cfg, engine, openai.New(cfg.OpenAIAPIKey), a.Log)
	router := httpserver.NewRouter(a.Log, httpCfg, a.Tel, a.Health)
	mountAPI(router, deps{cfg: cfg, db: db, keys: keys, log: a.Log, engine: engine, calls: svc, sessionTTL: sessionTTL})

	// Shutdown order: stop answering new calls, let running calls finish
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

// deps are what the HTTP API needs.
type deps struct {
	cfg        *config.Config
	db         *pgxpool.Pool
	keys       *fieldcrypto.Keyring
	log        *slog.Logger
	engine     *tasks.Engine
	calls      *calls.Service
	sessionTTL time.Duration
}

// mountAPI mounts the webhooks and the session-protected /v1 API.
func mountAPI(router chi.Router, d deps) {
	me := &tenants.Service{DB: d.db, Log: d.log}
	authSvc := &auth.Service{DB: d.db, Log: d.log, SessionTTL: d.sessionTTL, Me: me.HandleMe}
	patientRepo := &patients.Repo{DB: d.db, Keys: d.keys}
	scenarioRepo := &scenarios.Repo{DB: d.db, Log: d.log}

	d.calls.Routes(router) // webhooks: authenticated by provider signatures
	router.Group(func(r chi.Router) {
		r.Use(httprate.LimitBy(d.cfg.APIRateLimit, time.Minute,
			func(r *http.Request) (string, error) { return httpserver.ClientIP(r), nil },
			httprate.WithLimitHandler(func(w http.ResponseWriter, _ *http.Request) {
				httpjson.WriteError(w, httpjson.Errf(http.StatusTooManyRequests, "rate_limited", "too many requests"))
			}),
		))
		authSvc.Routes(r)
		r.Group(func(r chi.Router) {
			r.Use(authSvc.Require)
			me.Routes(r)
			patientRepo.Routes(r, d.log)
			scenarioRepo.Routes(r)
			d.engine.Routes(r)
		})
	})
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) { httpjson.WriteError(w, httpjson.ErrNotFound) })
}

func rules(cfg *config.Config) tasks.Rules {
	return tasks.Rules{AllowedNumbers: cfg.AllowedNumbers, RestrictDialing: cfg.RestrictDialing, CallHourFrom: cfg.CallHourFrom, CallHourTo: cfg.CallHourTo}
}
