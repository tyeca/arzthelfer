// Package logging builds the structured JSON logger shared by all services.
//
// Every line carries the service name and version, and the trace/span IDs of
// the active OpenTelemetry span when the *Context logging methods are used,
// so logs in Loki can be joined with traces.
//
// Data protection: never log patient names, phone numbers, transcripts or
// medical content at Info level in production. Use IDs instead.
package logging

import (
	"context"
	"io"
	"log/slog"
	"strings"

	"go.opentelemetry.io/otel/trace"

	"github.com/tyeca/arzthelfer/internal/platform/buildinfo"
)

// New returns a JSON logger. level is debug|info|warn|error (default info).
func New(w io.Writer, service, level string) *slog.Logger {
	var lv slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "warn", "warning":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lv})
	return slog.New(traceHandler{h}).With(
		"service", service,
		"version", buildinfo.Version,
	)
}

// traceHandler adds trace_id and span_id from the context.
type traceHandler struct{ slog.Handler }

func (h traceHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	return h.Handler.Handle(ctx, r)
}

func (h traceHandler) WithAttrs(as []slog.Attr) slog.Handler {
	return traceHandler{h.Handler.WithAttrs(as)}
}

func (h traceHandler) WithGroup(name string) slog.Handler {
	return traceHandler{h.Handler.WithGroup(name)}
}
