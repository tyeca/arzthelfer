// Package httpserver builds hardened HTTP servers with graceful shutdown.
package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/tyeca/arzthelfer/internal/platform/env"
	"github.com/tyeca/arzthelfer/internal/platform/health"
	"github.com/tyeca/arzthelfer/internal/platform/telemetry"
)

// Config of the public listener.
type Config struct {
	Addr            string         // LISTEN_ADDR, e.g. ":8080"
	MetricsAddr     string         // METRICS_ADDR, internal only, e.g. ":9091"; empty disables
	TrustedProxies  []netip.Prefix // TRUSTED_PROXY_CIDRS
	ShutdownTimeout time.Duration  // SHUTDOWN_TIMEOUT
	DrainDelay      time.Duration  // SHUTDOWN_DRAIN_DELAY: time readiness is 503 before closing listeners
}

// defaultTrusted covers loopback and private networks: the service is meant
// to run behind a reverse proxy / load balancer on a private network.
var defaultTrusted = "127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7"

// LoadConfig reads the listener settings. defAddr is the default LISTEN_ADDR.
func LoadConfig(r *env.Reader, defAddr string) Config {
	c := Config{
		Addr:            r.String("LISTEN_ADDR", defAddr),
		MetricsAddr:     r.String("METRICS_ADDR", ":9091"),
		ShutdownTimeout: r.Duration("SHUTDOWN_TIMEOUT", 20*time.Second),
		DrainDelay:      r.Duration("SHUTDOWN_DRAIN_DELAY", 0),
	}
	if c.MetricsAddr == "off" {
		c.MetricsAddr = ""
	}
	for _, s := range splitComma(r.String("TRUSTED_PROXY_CIDRS", defaultTrusted)) {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			r.Fail("TRUSTED_PROXY_CIDRS: %q: %v", s, err)
			continue
		}
		c.TrustedProxies = append(c.TrustedProxies, p)
	}
	return c
}

// NewRouter returns a chi router with the standard middleware stack and the
// /healthz and /readyz probes already mounted.
func NewRouter(log *slog.Logger, cfg Config, tel *telemetry.Telemetry, h *health.Health) chi.Router {
	r := chi.NewRouter()
	r.Use(
		middleware.RequestID,
		TrustedRealIP(cfg.TrustedProxies),
		Recoverer(log),
		SpanRoute,
		AccessLog(log),
		tel.HTTPMetrics(),
		SecurityHeaders,
	)
	r.Get("/healthz", h.Live)
	r.Get("/readyz", h.Ready)
	return r
}

// Run serves handler on cfg.Addr (and metrics on cfg.MetricsAddr) until ctx
// is cancelled, then shuts down gracefully:
//  1. readiness turns 503 and we wait DrainDelay so load balancers notice;
//  2. listeners close and in-flight requests get ShutdownTimeout to finish.
func Run(ctx context.Context, log *slog.Logger, cfg Config, handler http.Handler, tel *telemetry.Telemetry, h *health.Health) error {
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           otelhttp.NewHandler(handler, "http.server"),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	servers := []*http.Server{srv}
	if cfg.MetricsAddr != "" {
		mux := http.NewServeMux()
		mux.Handle("/metrics", tel.MetricsHandler())
		servers = append(servers, &http.Server{
			Addr:              cfg.MetricsAddr,
			Handler:           mux,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      30 * time.Second,
		})
	}

	errc := make(chan error, len(servers))
	var lc net.ListenConfig
	for _, s := range servers {
		ln, err := lc.Listen(ctx, "tcp", s.Addr)
		if err != nil {
			return fmt.Errorf("listen %s: %w", s.Addr, err)
		}
		log.Info("listening", "addr", s.Addr)
		go func() {
			if err := s.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errc <- err
			}
		}()
	}

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down http server")
	h.SetDraining()
	if cfg.DrainDelay > 0 {
		time.Sleep(cfg.DrainDelay)
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
	defer cancel()
	var errs []error
	for _, s := range servers {
		if err := s.Shutdown(sctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func splitComma(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
