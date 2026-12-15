// Command migrate applies database migrations. Run it once per release,
// before the new api/worker/scheduler versions start:
//
//	migrate up | down | status
//
// It connects with MIGRATE_DATABASE_URL (the schema owner), never with the
// restricted runtime users.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/tyeca/arzthelfer/internal/platform/app"
	"github.com/tyeca/arzthelfer/internal/platform/database"
)

func main() { app.Main("migrate", run) }

func run(ctx context.Context, a *app.App) error {
	url := a.Env.RequiredSecret("MIGRATE_DATABASE_URL")
	if err := a.Env.Err(); err != nil {
		return err
	}
	cmd := "up"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	db, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	defer db.Close()

	switch cmd {
	case "up":
		return database.MigrateUp(ctx, db, a.Log)
	case "down":
		return database.MigrateDown(ctx, db, a.Log)
	case "status":
		st, err := database.MigrationStatus(ctx, db)
		if err != nil {
			return err
		}
		for _, s := range st {
			a.Log.Info("migration", "version", s.Source.Version, "file", s.Source.Path, "state", s.State)
		}
		return nil
	default:
		return fmt.Errorf("unknown command %q (use up, down or status)", cmd)
	}
}
