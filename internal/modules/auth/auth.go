// Package auth implements staff login for the practice panel: argon2id
// passwords, opaque session tokens in an HttpOnly cookie (only a SHA-256 of
// the token is stored), CSRF protection and roles.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tyeca/arzthelfer/internal/platform/database"
	"github.com/tyeca/arzthelfer/internal/platform/httpjson"
	"github.com/tyeca/arzthelfer/internal/platform/httpserver"
)

// CookieName: the __Host- prefix makes browsers accept the cookie only with
// Secure, Path=/ and no Domain, so a sibling subdomain cannot set or read it.
const CookieName = "__Host-session"

// CSRFHeader must be present (with CSRFValue) on every state-changing
// request. Browsers do not let another site send custom headers without a
// CORS preflight, which this API never grants.
const (
	CSRFHeader = "X-Requested-With"
	CSRFValue  = "arzthelfer"
)

// Roles.
const (
	RolePracticeAdmin = "practice_admin"
	RoleStaff         = "staff"
)

// Principal is the authenticated staff member of a request.
type Principal struct {
	UserID    string
	TenantID  string
	Role      string
	SessionID string
}

type ctxKey struct{}

// FromContext returns the principal set by Service.Require.
func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// WithPrincipal stores p in ctx (used by tests and by Require).
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// Service handles login and sessions.
type Service struct {
	DB         *pgxpool.Pool
	Log        *slog.Logger
	SessionTTL time.Duration // default 12h
	Now        func() time.Time
	// Me writes the "Me" body (set by the tenants module), so a login
	// answers with the same body as GET /v1/me.
	Me http.HandlerFunc

	dummyOnce sync.Once
	dummyHash string
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) ttl() time.Duration {
	if s.SessionTTL <= 0 {
		return 12 * time.Hour
	}
	return s.SessionTTL
}

// ErrInvalidCredentials is returned for any failed login, without saying
// whether the email exists.
var ErrInvalidCredentials = errors.New("invalid email or password")

// Login checks the credentials and creates a session. It returns the raw
// token for the cookie.
func (s *Service) Login(ctx context.Context, email, password, clientIP string) (string, Principal, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var (
		userID, tenantID, userStatus, tenantStatus string
		hash                                       *string
	)
	err := database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT user_id, tenant_id, password_hash, user_status, tenant_status FROM auth_lookup_login($1)", email).
			Scan(&userID, &tenantID, &hash, &userStatus, &tenantStatus)
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && hash == nil) {
		// Spend the same time as a real check, so response times do not
		// reveal which emails have accounts.
		_, _ = VerifyPassword(s.dummy(), password)
		return "", Principal{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", Principal{}, err
	}
	ok, verr := VerifyPassword(*hash, password)
	if verr != nil || !ok || userStatus != "active" || tenantStatus != "active" {
		return "", Principal{}, ErrInvalidCredentials
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", Principal{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	p := Principal{UserID: userID, TenantID: tenantID}
	err = database.WithTenant(ctx, s.DB, tenantID, func(tx pgx.Tx) error {
		var ip *netip.Addr
		if a, perr := netip.ParseAddr(clientIP); perr == nil {
			ip = &a
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO sessions (tenant_id, user_id, token_hash, expires_at, client_ip)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			tenantID, userID, tokenHash(token), s.now().Add(s.ttl()), ip).Scan(&p.SessionID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "UPDATE users SET last_login_at = now() WHERE id = $1 RETURNING role", userID).Scan(&p.Role); err != nil {
			return err
		}
		// Old sessions of this user are cleaned up on each login.
		if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE user_id = $1 AND expires_at < now()", userID); err != nil {
			return err
		}
		return Audit(ctx, tx, p, "auth.login", "user", userID, clientIP, nil)
	})
	if err != nil {
		return "", Principal{}, err
	}
	return token, p, nil
}

func (s *Service) dummy() string {
	s.dummyOnce.Do(func() {
		s.dummyHash, _ = HashPassword("dummy-password-for-timing")
	})
	return s.dummyHash
}

// Authenticate resolves a session token.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	if token == "" || len(token) > 100 {
		return Principal{}, httpjson.ErrUnauthorized
	}
	var p Principal
	var expires time.Time
	err := database.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT session_id, user_id, tenant_id, role, expires_at FROM auth_lookup_session($1)", tokenHash(token)).
			Scan(&p.SessionID, &p.UserID, &p.TenantID, &p.Role, &expires)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, httpjson.ErrUnauthorized
	}
	return p, err
}

// Logout deletes the session.
func (s *Service) Logout(ctx context.Context, p Principal, clientIP string) error {
	return database.WithTenant(ctx, s.DB, p.TenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE id = $1", p.SessionID); err != nil {
			return err
		}
		return Audit(ctx, tx, p, "auth.logout", "user", p.UserID, clientIP, nil)
	})
}

func tokenHash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// Require authenticates the request (session cookie) and enforces the CSRF
// header on state-changing methods.
func (s *Service) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get(CSRFHeader) != CSRFValue {
			httpjson.WriteError(w, httpjson.Errf(http.StatusForbidden, "csrf", "missing %s header", CSRFHeader))
			return
		}
		c, err := r.Cookie(CookieName)
		if err != nil {
			httpjson.WriteError(w, httpjson.ErrUnauthorized)
			return
		}
		p, err := s.Authenticate(r.Context(), c.Value)
		if err != nil {
			if !errors.Is(err, httpjson.ErrUnauthorized) {
				s.Log.ErrorContext(r.Context(), "session lookup", "err", err)
			}
			httpjson.WriteError(w, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
	})
}

// RequireRole allows only the given roles (after Require).
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := FromContext(r.Context())
			if !ok {
				httpjson.WriteError(w, httpjson.ErrUnauthorized)
				return
			}
			for _, role := range roles {
				if p.Role == role {
					next.ServeHTTP(w, r)
					return
				}
			}
			httpjson.WriteError(w, httpjson.ErrForbidden)
		})
	}
}

// Routes mounts /v1/auth/login and /v1/auth/logout. /v1/me lives in the
// tenants module because it returns practice data.
func (s *Service) Routes(r chi.Router) {
	limited := func(n int, key func(*http.Request) (string, error)) func(http.Handler) http.Handler {
		return httprate.LimitBy(n, time.Minute, key,
			httprate.WithLimitHandler(func(w http.ResponseWriter, _ *http.Request) {
				httpjson.WriteError(w, httpjson.Errf(http.StatusTooManyRequests, "rate_limited", "too many login attempts, try again in a minute"))
			}))
	}
	byIP := func(r *http.Request) (string, error) { return "login-ip:" + httpserver.ClientIP(r), nil }
	r.With(limited(20, byIP)).Post("/v1/auth/login", s.handleLogin)
	r.With(s.Require).Post("/v1/auth/logout", s.handleLogout)
}

// loginLimiter throttles guesses on one account from many IPs.
var loginLimiter = httprate.NewRateLimiter(10, 15*time.Minute)

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get(CSRFHeader) != CSRFValue {
		httpjson.WriteError(w, httpjson.Errf(http.StatusForbidden, "csrf", "missing %s header", CSRFHeader))
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpjson.Decode(w, r, &req); err != nil {
		httpjson.WriteError(w, err)
		return
	}
	if loginLimiter.OnLimit(w, r, "login-email:"+strings.ToLower(strings.TrimSpace(req.Email))) {
		httpjson.WriteError(w, httpjson.Errf(http.StatusTooManyRequests, "rate_limited", "too many login attempts for this account, try again later"))
		return
	}
	ip := httpserver.ClientIP(r)
	token, p, err := s.Login(r.Context(), req.Email, req.Password, ip)
	if errors.Is(err, ErrInvalidCredentials) {
		s.Log.InfoContext(r.Context(), "login failed", "client_ip", ip)
		httpjson.WriteError(w, httpjson.Errf(http.StatusUnauthorized, "invalid_credentials", "E-Mail oder Passwort ist falsch"))
		return
	}
	if err != nil {
		s.Log.ErrorContext(r.Context(), "login", "err", err)
		httpjson.WriteError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: token, Path: "/",
		Expires: s.now().Add(s.ttl()), MaxAge: int(s.ttl().Seconds()),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	if s.Me == nil {
		httpjson.Write(w, http.StatusOK, map[string]string{"user_id": p.UserID})
		return
	}
	s.Me(w, r.WithContext(WithPrincipal(r.Context(), p)))
}

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	if err := s.Logout(r.Context(), p, httpserver.ClientIP(r)); err != nil {
		s.Log.ErrorContext(r.Context(), "logout", "err", err)
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

// Audit appends an entry to the audit log inside tx. details must not
// contain personal data (no names, numbers or call content).
func Audit(ctx context.Context, tx pgx.Tx, p Principal, action, entityType, entityID, clientIP string, details map[string]any) error {
	actorType, actorID := "user", &p.UserID
	if p.UserID == "" {
		actorType, actorID = "system", nil
	}
	var ip *netip.Addr
	if a, err := netip.ParseAddr(clientIP); err == nil {
		ip = &a
	}
	if details == nil {
		details = map[string]any{}
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO audit_log (tenant_id, actor_type, actor_id, action, entity_type, entity_id, client_ip, details)
		VALUES (current_tenant_id(), $1, $2, $3, $4, $5, $6, $7)`,
		actorType, actorID, action, entityType, entityID, ip, details)
	return err
}
