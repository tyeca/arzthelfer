// Package httpjson has the JSON request/response helpers of the /v1 API:
// strict decoding with a size limit, one error format and cursor pagination.
package httpjson

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

// MaxBody is the default request body limit.
const MaxBody = 64 << 10

// Error is the API error body: {"error": {"code": "...", "message": "..."}}.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Errf builds an API error.
func Errf(status int, code, format string, args ...any) *Error {
	return &Error{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

// Common errors.
var (
	ErrNotFound     = &Error{Status: http.StatusNotFound, Code: "not_found", Message: "not found"}
	ErrUnauthorized = &Error{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "login required"}
	ErrForbidden    = &Error{Status: http.StatusForbidden, Code: "forbidden", Message: "not allowed for your role"}
)

// Write sends v as JSON.
func Write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// WriteError sends err in the API error format. Errors that are not *Error
// become a 500 without details (the caller logs them).
func WriteError(w http.ResponseWriter, err error) {
	var e *Error
	if !errors.As(err, &e) {
		e = &Error{Status: http.StatusInternalServerError, Code: "internal", Message: "internal error"}
	}
	Write(w, e.Status, map[string]*Error{"error": e})
}

// Decode reads a JSON body strictly (unknown fields are an error).
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return Errf(http.StatusBadRequest, "invalid_json", "invalid JSON body: %s", err.Error())
	}
	if dec.More() {
		return Errf(http.StatusBadRequest, "invalid_json", "only one JSON object is allowed")
	}
	return nil
}

// Page is a list response.
type Page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

// Limit reads ?limit= (1..max, default def).
func Limit(r *http.Request, def, maxN int) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n <= 0 {
		return def
	}
	return min(n, maxN)
}

// Cursor is a keyset position: (created_at, id) of the last item.
type Cursor struct {
	At time.Time
	ID string
}

// EncodeCursor makes an opaque cursor string.
func EncodeCursor(at time.Time, id string) *string {
	s := base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "|" + id))
	return &s
}

// ParseCursor reads ?cursor=. ok is false when there is none.
func ParseCursor(r *http.Request) (c Cursor, ok bool, err error) {
	raw := r.URL.Query().Get("cursor")
	if raw == "" {
		return c, false, nil
	}
	b, derr := base64.RawURLEncoding.DecodeString(raw)
	at, id, found := strings.Cut(string(b), "|")
	if derr != nil || !found {
		return c, false, Errf(http.StatusBadRequest, "invalid_cursor", "invalid cursor")
	}
	t, perr := time.Parse(time.RFC3339Nano, at)
	if perr != nil {
		return c, false, Errf(http.StatusBadRequest, "invalid_cursor", "invalid cursor")
	}
	return Cursor{At: t, ID: id}, true, nil
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsUUID reports whether s is a UUID in canonical form.
func IsUUID(s string) bool { return uuidRe.MatchString(s) }

// PathUUID returns the UUID URL parameter name, or ErrNotFound.
func PathUUID(r *http.Request, name string) (string, error) {
	id := chi.URLParam(r, name)
	if !IsUUID(id) {
		return "", ErrNotFound
	}
	return strings.ToLower(id), nil
}

// HandlerFunc is a handler that returns an error instead of writing it.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// Handle adapts h: an *Error is sent as is, anything else is logged and
// answered with a generic 500 (no internals leak to the client).
func Handle(log *slog.Logger, h HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := h(w, r)
		if err == nil {
			return
		}
		var e *Error
		if !errors.As(err, &e) {
			log.ErrorContext(r.Context(), "request failed", "err", err, "path", r.URL.Path)
		}
		WriteError(w, err)
	}
}
