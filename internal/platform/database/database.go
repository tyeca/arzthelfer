// Package database provides the PostgreSQL connection pool (pgx), tenant
// scoped transactions for Row-Level Security, and embedded migrations.
package database

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Open creates a pool from a PostgreSQL URL. Pool tuning goes into the URL
// (pool_max_conns, pool_min_conns, pool_max_conn_lifetime, ...).
// In production use sslmode=verify-full against the managed database.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// Never echo the URL: it contains the password.
		return nil, errors.New("DATABASE_URL: invalid connection string")
	}
	cfg.ConnConfig.Tracer = otelpgx.NewTracer(otelpgx.WithDisableSQLStatementInAttributes())
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	if _, ok := cfg.ConnConfig.RuntimeParams["application_name"]; !ok {
		cfg.ConnConfig.RuntimeParams["application_name"] = "arzthelfer"
	}
	// Defence in depth: a runaway query cannot hold locks forever.
	if _, ok := cfg.ConnConfig.RuntimeParams["statement_timeout"]; !ok {
		cfg.ConnConfig.RuntimeParams["statement_timeout"] = "30000"
	}
	if _, ok := cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"]; !ok {
		cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "60000"
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	return pool, nil
}

// TxBeginner is implemented by *pgxpool.Pool and pgx.Tx.
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ErrNoTenant is returned when a tenant-scoped transaction has no valid tenant.
var ErrNoTenant = errors.New("database: invalid or missing tenant id")

// WithTenant runs fn in a transaction in which Row-Level Security limits
// every query to tenantID. The setting is transaction-local, so a pooled
// connection never leaks one practice's scope into another request.
// fn's error rolls the transaction back.
func WithTenant(ctx context.Context, db TxBeginner, tenantID string, fn func(tx pgx.Tx) error) error {
	if !uuidRe.MatchString(tenantID) {
		return ErrNoTenant
	}
	return InTx(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID); err != nil {
			return fmt.Errorf("set tenant: %w", err)
		}
		return fn(tx)
	})
}

// InTx runs fn in a transaction, committing on success.
func InTx(ctx context.Context, db TxBeginner, fn func(tx pgx.Tx) error) (err error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// IsUUID reports whether s is a UUID in canonical form.
func IsUUID(s string) bool { return uuidRe.MatchString(s) }
