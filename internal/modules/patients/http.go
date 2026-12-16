package patients

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/tyeca/arzthelfer/internal/modules/auth"
	"github.com/tyeca/arzthelfer/internal/platform/httpjson"
	"github.com/tyeca/arzthelfer/internal/platform/httpserver"
)

// Routes mounts /v1/patients (r must already require a session).
func (repo *Repo) Routes(r chi.Router, log *slog.Logger) {
	h := func(f httpjson.HandlerFunc) http.HandlerFunc { return httpjson.Handle(log, f) }
	r.Get("/v1/patients", h(repo.handleList))
	r.Post("/v1/patients", h(repo.handleCreate))
	r.Get("/v1/patients/{id}", h(repo.handleGet))
	r.Patch("/v1/patients/{id}", h(repo.handleUpdate))
	r.Delete("/v1/patients/{id}", h(repo.handleDelete))
	r.Get("/v1/patients/{id}/consents", h(repo.handleConsents))
	r.Post("/v1/patients/{id}/consent", h(repo.handleConsent))
}

func principal(r *http.Request) auth.Principal {
	p, _ := auth.FromContext(r.Context())
	return p
}

func (repo *Repo) handleList(w http.ResponseWriter, r *http.Request) error {
	cur, ok, err := httpjson.ParseCursor(r)
	if err != nil {
		return err
	}
	var c *httpjson.Cursor
	if ok {
		c = &cur
	}
	q := r.URL.Query().Get("query")
	if q == "" {
		q = r.URL.Query().Get("q")
	}
	page, err := repo.List(r.Context(), principal(r), q, httpjson.Limit(r, 50, 200), c)
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusOK, page)
	return nil
}

func (repo *Repo) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var in Input
	if err := httpjson.Decode(w, r, &in); err != nil {
		return err
	}
	p, err := repo.Create(r.Context(), principal(r), in, httpserver.ClientIP(r))
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusCreated, p)
	return nil
}

func (repo *Repo) handleGet(w http.ResponseWriter, r *http.Request) error {
	id, err := httpjson.PathUUID(r, "id")
	if err != nil {
		return err
	}
	p, err := repo.Get(r.Context(), principal(r), id)
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusOK, p)
	return nil
}

func (repo *Repo) handleUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := httpjson.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in Input
	if err := httpjson.Decode(w, r, &in); err != nil {
		return err
	}
	p, err := repo.Update(r.Context(), principal(r), id, in, httpserver.ClientIP(r))
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusOK, p)
	return nil
}

func (repo *Repo) handleDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := httpjson.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := repo.Delete(r.Context(), principal(r), id, httpserver.ClientIP(r)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (repo *Repo) handleConsents(w http.ResponseWriter, r *http.Request) error {
	id, err := httpjson.PathUUID(r, "id")
	if err != nil {
		return err
	}
	list, err := repo.Consents(r.Context(), principal(r), id)
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusOK, httpjson.Page[Consent]{Items: list})
	return nil
}

func (repo *Repo) handleConsent(w http.ResponseWriter, r *http.Request) error {
	id, err := httpjson.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Status string `json:"status"`
		Source string `json:"source"`
	}
	if err := httpjson.Decode(w, r, &in); err != nil {
		return err
	}
	p, err := repo.SetConsent(r.Context(), principal(r), id, in.Status, in.Source, httpserver.ClientIP(r))
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusOK, p)
	return nil
}
