// Package tenants: the practice (tenant) and its staff accounts, the /v1/me
// endpoint and provisioning used by the admin command.
package tenants

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tyeca/arzthelfer/internal/modules/auth"
	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/httpjson"
)

// Tenant is the practice as the panel sees it.
type Tenant struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Timezone        string `json:"timezone"`
	CallWindowStart string `json:"call_window_start"` // "08:00"
	CallWindowEnd   string `json:"call_window_end"`
}

// User is a staff account.
type User struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

// Me is the body of GET /v1/me and POST /v1/auth/login.
type Me struct {
	User   User   `json:"user"`
	Tenant Tenant `json:"tenant"`
}

// Service serves /v1/me.
type Service struct {
	DB  *pgxpool.Pool
	Log *slog.Logger
}

// Load returns the principal's user and practice.
func (s *Service) Load(ctx context.Context, p auth.Principal) (Me, error) {
	var me Me
	err := database.WithTenant(ctx, s.DB, p.TenantID, func(tx pgx.Tx) error {
		var start, end time.Time
		if err := tx.QueryRow(ctx, "SELECT id, name, timezone, call_window_start, call_window_end FROM tenants WHERE id = $1", p.TenantID).
			Scan(&me.Tenant.ID, &me.Tenant.Name, &me.Tenant.Timezone, &start, &end); err != nil {
			return err
		}
		me.Tenant.CallWindowStart, me.Tenant.CallWindowEnd = start.Format("15:04"), end.Format("15:04")
		return tx.QueryRow(ctx, "SELECT id, email, display_name, role FROM users WHERE id = $1", p.UserID).
			Scan(&me.User.ID, &me.User.Email, &me.User.DisplayName, &me.User.Role)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return me, httpjson.ErrUnauthorized
	}
	return me, err
}

// HandleMe writes Me for the request's principal.
func (s *Service) HandleMe(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		httpjson.WriteError(w, httpjson.ErrUnauthorized)
		return
	}
	me, err := s.Load(r.Context(), p)
	if err != nil {
		if !errors.Is(err, httpjson.ErrUnauthorized) {
			s.Log.ErrorContext(r.Context(), "load me", "err", err)
		}
		httpjson.WriteError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, me)
}

// Routes mounts GET /v1/me (r must require a session).
func (s *Service) Routes(r chi.Router) { r.Get("/v1/me", s.HandleMe) }

// --- Provisioning (admin command, runs as the schema owner / superuser) ---

// CreateTenant inserts a practice. Runs with the owner connection, because
// app_rw cannot create practices.
func CreateTenant(ctx context.Context, owner *pgxpool.Pool, slug, name string) (string, error) {
	var id string
	err := owner.QueryRow(ctx, `
		INSERT INTO tenants (slug, name) VALUES ($1, $2)
		ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`, slug, name).Scan(&id)
	return id, err
}

// UpsertUser creates or updates a staff account with a password.
func UpsertUser(ctx context.Context, db database.TxBeginner, tenantID, email, displayName, role, password string) (string, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return "", err
	}
	var id string
	err = database.WithTenant(ctx, db, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO users (tenant_id, email, display_name, role, status, password_hash)
			VALUES ($1, $2, $3, $4, 'active', $5)
			ON CONFLICT (tenant_id, email) DO UPDATE
			SET display_name = EXCLUDED.display_name, role = EXCLUDED.role, status = 'active', password_hash = EXCLUDED.password_hash
			RETURNING id`, tenantID, strings.ToLower(strings.TrimSpace(email)), displayName, role, hash).Scan(&id)
	})
	return id, err
}
