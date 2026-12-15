// Package redisclient opens an instrumented Redis client.
package redisclient

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
)

// Open connects using a redis:// or rediss:// (TLS) URL, e.g.
// rediss://:password@redis.internal:6379/0. In production always use
// rediss:// and a password (or ACL user) — Redis must never be reachable
// from the internet.
func Open(ctx context.Context, url string) (*redis.Client, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		// Never echo the URL: it contains the password.
		return nil, errors.New("REDIS_URL: invalid connection string")
	}
	opts.DialTimeout = 5 * time.Second
	opts.ReadTimeout = 10 * time.Second // > the blocking read used by the queue
	opts.WriteTimeout = 5 * time.Second
	rdb := redis.NewClient(opts)
	if err := redisotel.InstrumentTracing(rdb); err != nil {
		return nil, err
	}
	pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := rdb.Ping(pctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("connect redis: %w", err)
	}
	return rdb, nil
}
