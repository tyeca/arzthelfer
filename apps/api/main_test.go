package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tyeca/arzthelfer/internal/config"
	"github.com/tyeca/arzthelfer/internal/modules/auth"
	"github.com/tyeca/arzthelfer/internal/modules/calls"
	"github.com/tyeca/arzthelfer/internal/modules/scenarios"
	"github.com/tyeca/arzthelfer/internal/modules/tasks"
	"github.com/tyeca/arzthelfer/internal/modules/tenants"
	"github.com/tyeca/arzthelfer/internal/platform/database/dbtest"
	"github.com/tyeca/arzthelfer/internal/platform/fieldcrypto"
)

type client struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
}

func (c *client) do(method, path, body string, csrf bool) (int, map[string]any) {
	c.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if csrf {
		req.Header.Set(auth.CSRFHeader, auth.CSRFValue)
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == auth.CookieName {
			c.cookie = ck
		}
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func errCode(body map[string]any) string {
	e, _ := body["error"].(map[string]any)
	s, _ := e["code"].(string)
	return s
}

func TestAPI(t *testing.T) {
	admin := dbtest.New(t)
	ctx := context.Background()
	app := dbtest.PoolAs(t, admin, "app_rw")
	k, i := make([]byte, 32), make([]byte, 32)
	_, _ = rand.Read(k)
	_, _ = rand.Read(i)
	keys, _ := fieldcrypto.ParseKeyring("k1:"+base64.StdEncoding.EncodeToString(k), "k1", base64.StdEncoding.EncodeToString(i))

	mk := func(slug, email string) {
		id, err := tenants.CreateTenant(ctx, admin, slug, "Praxis "+slug)
		if err != nil {
			t.Fatal(err)
		}
		if err := scenarios.EnsureDefaults(ctx, app, id); err != nil {
			t.Fatal(err)
		}
		if _, err := tenants.UpsertUser(ctx, app, id, email, "Admin "+slug, auth.RolePracticeAdmin, "very-secret-password"); err != nil {
			t.Fatal(err)
		}
	}
	mk("praxis-a", "a@praxis.test")
	mk("praxis-b", "b@praxis.test")

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{APIRateLimit: 1000, CallHourFrom: 0, CallHourTo: 24, MaxCallDuration: time.Minute}
	engine := &tasks.Engine{DB: app, Keys: keys, Log: log, Rules: rules(cfg)}
	r := chi.NewRouter()
	mountAPI(r, deps{cfg: cfg, db: app, keys: keys, log: log, engine: engine, calls: calls.NewService(cfg, engine, nil, log)})

	a := &client{t: t, h: r}
	if code, body := a.do("GET", "/v1/me", "", false); code != 401 || errCode(body) != "unauthorized" {
		t.Fatalf("me without session: %d %v", code, body)
	}
	if code, body := a.do("POST", "/v1/auth/login", `{"email":"a@praxis.test","password":"wrong-password-123"}`, true); code != 401 || errCode(body) != "invalid_credentials" {
		t.Fatalf("wrong password: %d %v", code, body)
	}
	if code, _ := a.do("POST", "/v1/auth/login", `{"email":"a@praxis.test","password":"very-secret-password"}`, false); code != 403 {
		t.Fatalf("login without CSRF header: %d", code)
	}
	code, body := a.do("POST", "/v1/auth/login", `{"email":"A@praxis.test","password":"very-secret-password"}`, true)
	if code != 200 || a.cookie == nil || !a.cookie.HttpOnly || !a.cookie.Secure || a.cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("login: %d %v cookie %+v", code, body, a.cookie)
	}
	if body["tenant"].(map[string]any)["name"] != "Praxis praxis-a" {
		t.Fatalf("login body: %v", body)
	}

	// Patients.
	if code, body := a.do("POST", "/v1/patients", `{"full_name":"Max Mustermann","phone":"0170 1234567"}`, false); code != 403 || errCode(body) != "csrf" {
		t.Fatalf("POST without CSRF: %d %v", code, body)
	}
	if code, body := a.do("POST", "/v1/patients", `{"full_name":"Max","phone":"+43 1 234567"}`, true); code != 422 || errCode(body) != "invalid_phone" {
		t.Fatalf("austrian number: %d %v", code, body)
	}
	code, pat := a.do("POST", "/v1/patients", `{"full_name":"Max Mustermann","phone":"0170 1234567"}`, true)
	if code != 201 || pat["phone"] != "+491701234567" || pat["call_consent"] != "unknown" {
		t.Fatalf("create patient: %d %v", code, pat)
	}
	pid := pat["id"].(string)
	if code, body := a.do("POST", "/v1/patients", `{"full_name":"Doppelt","phone":"+491701234567"}`, true); code != 409 || errCode(body) != "duplicate_phone" {
		t.Fatalf("duplicate: %d %v", code, body)
	}
	if code, body := a.do("GET", "/v1/patients?query=muster", "", false); code != 200 || len(body["items"].([]any)) != 1 {
		t.Fatalf("search by name: %d %v", code, body)
	}
	if code, body := a.do("GET", "/v1/patients?query=0170-1234567", "", false); code != 200 || len(body["items"].([]any)) != 1 {
		t.Fatalf("search by phone: %d %v", code, body)
	}

	// Tasks need consent.
	_, sc := a.do("GET", "/v1/scenarios", "", false)
	var reminder string
	for _, it := range sc["items"].([]any) {
		if m := it.(map[string]any); m["key"] == "reminder" {
			reminder = m["id"].(string)
		}
	}
	appt := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	taskBody := `{"patient_id":"` + pid + `","scenario_id":"` + reminder + `","appointment_at":"` + appt + `"}`
	if code, body := a.do("POST", "/v1/tasks", taskBody, true); code != 422 || errCode(body) != "no_consent" {
		t.Fatalf("task without consent: %d %v", code, body)
	}
	if code, body := a.do("POST", "/v1/patients/"+pid+"/consent", `{"status":"granted","source":"paper"}`, true); code != 200 || body["call_consent"] != "granted" {
		t.Fatalf("consent: %d %v", code, body)
	}
	code, task := a.do("POST", "/v1/tasks", taskBody, true)
	if code != 201 || task["status"] != "pending" || task["patient"].(map[string]any)["full_name"] != "Max Mustermann" {
		t.Fatalf("create task: %d %v", code, task)
	}
	if code, body := a.do("GET", "/v1/dashboard", "", false); code != 200 || body["scheduled"].(float64) != 1 {
		t.Fatalf("dashboard: %d %v", code, body)
	}
	if code, body := a.do("POST", "/v1/tasks/"+task["id"].(string)+"/cancel", "", true); code != 200 || body["status"] != "cancelled" {
		t.Fatalf("cancel: %d %v", code, body)
	}

	// Another practice sees nothing of practice A.
	b := &client{t: t, h: r}
	if code, _ := b.do("POST", "/v1/auth/login", `{"email":"b@praxis.test","password":"very-secret-password"}`, true); code != 200 {
		t.Fatalf("login b: %d", code)
	}
	if code, _ := b.do("GET", "/v1/patients/"+pid, "", false); code != 404 {
		t.Fatalf("cross-tenant read: %d", code)
	}
	if code, body := b.do("GET", "/v1/patients", "", false); code != 200 || len(body["items"].([]any)) != 0 {
		t.Fatalf("cross-tenant list: %d %v", code, body)
	}
	if code, _ := b.do("GET", "/v1/patients/not-a-uuid", "", false); code != 404 {
		t.Fatalf("bad id: %d", code)
	}

	// Logout ends the session on the server: the old token no longer works.
	stolen := *a.cookie
	if code, _ := a.do("POST", "/v1/auth/logout", "", true); code != 204 {
		t.Fatalf("logout: %d", code)
	}
	a.cookie = &stolen
	if code, _ := a.do("GET", "/v1/me", "", false); code != 401 {
		t.Fatalf("old session after logout: %d", code)
	}
}
