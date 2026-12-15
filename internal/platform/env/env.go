// Package env reads typed settings from environment variables.
//
// Secrets may be given either directly (NAME=value) or as a path to a file
// (NAME_FILE=/run/secrets/name), which is how Docker and Kubernetes secrets
// are mounted. The file form wins when both are set.
package env

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Reader collects all problems instead of failing on the first one, so a
// misconfigured service reports every bad variable in a single log line.
type Reader struct {
	errs []error
}

// Err returns all collected errors (nil if there were none).
func (r *Reader) Err() error { return errors.Join(r.errs...) }

// Fail records a custom validation error.
func (r *Reader) Fail(format string, args ...any) {
	r.errs = append(r.errs, fmt.Errorf(format, args...))
}

// String returns the variable or def when it is unset or empty.
func (r *Reader) String(name, def string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return def
}

// Required returns the variable or records an error when it is empty.
func (r *Reader) Required(name string) string {
	v := r.String(name, "")
	if v == "" {
		r.Fail("%s is required", name)
	}
	return v
}

// Secret reads NAME_FILE (file contents, trimmed) or NAME.
func (r *Reader) Secret(name string) string {
	if path := strings.TrimSpace(os.Getenv(name + "_FILE")); path != "" {
		b, err := os.ReadFile(path) //nolint:gosec // the path is set by the operator, not by a request
		if err != nil {
			r.Fail("%s_FILE: %w", name, err)
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	return strings.TrimSpace(os.Getenv(name))
}

// RequiredSecret is Secret that records an error when the value is empty.
func (r *Reader) RequiredSecret(name string) string {
	v := r.Secret(name)
	if v == "" {
		r.Fail("%s (or %s_FILE) is required", name, name)
	}
	return v
}

func (r *Reader) Int(name string, def int) int {
	v := r.String(name, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		r.Fail("%s: not an integer: %q", name, v)
		return def
	}
	return n
}

func (r *Reader) Bool(name string, def bool) bool {
	v := r.String(name, "")
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		r.Fail("%s: not a boolean: %q", name, v)
		return def
	}
	return b
}

// Duration accepts Go durations ("30s", "5m").
func (r *Reader) Duration(name string, def time.Duration) time.Duration {
	v := r.String(name, "")
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		r.Fail("%s: not a duration (e.g. 30s, 5m): %q", name, v)
		return def
	}
	return d
}

// List splits a comma-separated variable, dropping empty items.
func (r *Reader) List(name string) []string {
	var out []string
	for _, s := range strings.Split(os.Getenv(name), ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
