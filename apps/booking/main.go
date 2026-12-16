// Command booking serves the intro-call booking of the public website
// (arzthelfer.com/termin/): free slots and bookings with e-mail confirmation.
package main

import (
	"context"
	"time"
	_ "time/tzdata" // Europe/Berlin in a minimal container

	"github.com/tyeca/arzthelfer/internal/modules/booking"
	"github.com/tyeca/arzthelfer/internal/platform/app"
	"github.com/tyeca/arzthelfer/internal/platform/httpserver"
)

func main() { app.Main("booking", run) }

func run(ctx context.Context, a *app.App) error {
	httpCfg := httpserver.LoadConfig(a.Env, ":8080")
	cfg := booking.LoadConfig(a.Env)
	if err := a.Env.Err(); err != nil {
		return err
	}
	store, err := booking.OpenStore(cfg.DataFile)
	if err != nil {
		return err
	}
	mailer := booking.NewMailer(cfg.SMTP)
	if mailer == nil {
		a.Log.Warn("SMTP_HOST is empty: bookings are stored, but nobody gets an e-mail")
	}
	svc := booking.NewService(cfg, store, mailer, a.Log)
	svc.Purge()
	go func() {
		t := time.NewTicker(24 * time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				svc.Purge()
			}
		}
	}()

	router := httpserver.NewRouter(a.Log, httpCfg, a.Tel, a.Health)
	svc.Routes(router)
	defer func() {
		wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		svc.Wait(wctx) // queued e-mails
	}()
	a.Log.Info("booking ready", "hosts", len(cfg.Hosts), "mail", mailer != nil)
	return httpserver.Run(ctx, a.Log, httpCfg, router, a.Tel, a.Health)
}
