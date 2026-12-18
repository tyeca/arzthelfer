package tasks

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/tyeca/arzthelfer/internal/modules/auth"
	"github.com/tyeca/arzthelfer/internal/platform/httpjson"
	"github.com/tyeca/arzthelfer/internal/platform/httpserver"
)

// Routes mounts /v1/tasks, /v1/calls and /v1/dashboard (r must require a session).
func (e *Engine) Routes(r chi.Router) {
	h := func(f httpjson.HandlerFunc) http.HandlerFunc { return httpjson.Handle(e.Log, f) }
	r.Get("/v1/dashboard", h(e.handleDashboard))
	r.Get("/v1/tasks", h(e.handleList))
	r.Post("/v1/tasks", h(e.handleCreate))
	r.Get("/v1/tasks/{id}", h(e.handleGet))
	r.Post("/v1/tasks/{id}/cancel", h(e.handleCancel))
	r.Post("/v1/tasks/{id}/resolve", h(e.handleResolve))
	r.Get("/v1/calls", h(e.handleCalls))
	r.Get("/v1/calls/{id}", h(e.handleCall))
}

func principal(r *http.Request) auth.Principal {
	p, _ := auth.FromContext(r.Context())
	return p
}

func cursor(r *http.Request) (*httpjson.Cursor, error) {
	c, ok, err := httpjson.ParseCursor(r)
	if err != nil || !ok {
		return nil, err
	}
	return &c, nil
}

func (e *Engine) handleDashboard(w http.ResponseWriter, r *http.Request) error {
	d, err := e.Dashboard(r.Context(), principal(r))
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusOK, d)
	return nil
}

func (e *Engine) handleList(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	f := TaskFilter{PatientID: q.Get("patient_id"), Limit: httpjson.Limit(r, 50, 200)}
	if s := q.Get("status"); s != "" {
		f.Status = strings.Split(s, ",")
	}
	switch q.Get("needs_staff") {
	case "true", "1":
		v := true
		f.NeedsStaff = &v
	case "false", "0":
		v := false
		f.NeedsStaff = &v
	}
	var err error
	if f.Cursor, err = cursor(r); err != nil {
		return err
	}
	page, err := e.List(r.Context(), principal(r), f)
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusOK, page)
	return nil
}

func (e *Engine) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var in CreateInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		return err
	}
	t, err := e.Create(r.Context(), principal(r), in, r.Header.Get("Idempotency-Key"), httpserver.ClientIP(r))
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusCreated, t)
	return nil
}

func (e *Engine) handleGet(w http.ResponseWriter, r *http.Request) error {
	id, err := httpjson.PathUUID(r, "id")
	if err != nil {
		return err
	}
	t, err := e.Get(r.Context(), principal(r), id)
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusOK, t)
	return nil
}

func (e *Engine) handleCancel(w http.ResponseWriter, r *http.Request) error {
	id, err := httpjson.PathUUID(r, "id")
	if err != nil {
		return err
	}
	t, err := e.Cancel(r.Context(), principal(r), id, httpserver.ClientIP(r))
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusOK, t)
	return nil
}

func (e *Engine) handleResolve(w http.ResponseWriter, r *http.Request) error {
	id, err := httpjson.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Note string `json:"note"`
	}
	if r.ContentLength != 0 {
		if err := httpjson.Decode(w, r, &in); err != nil {
			return err
		}
	}
	t, err := e.Resolve(r.Context(), principal(r), id, in.Note, httpserver.ClientIP(r))
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusOK, t)
	return nil
}

func (e *Engine) handleCalls(w http.ResponseWriter, r *http.Request) error {
	f := CallFilter{TaskID: r.URL.Query().Get("task_id"), Outcome: r.URL.Query().Get("outcome"), Limit: httpjson.Limit(r, 50, 200)}
	var err error
	if f.Cursor, err = cursor(r); err != nil {
		return err
	}
	page, err := e.Calls(r.Context(), principal(r), f)
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusOK, page)
	return nil
}

func (e *Engine) handleCall(w http.ResponseWriter, r *http.Request) error {
	id, err := httpjson.PathUUID(r, "id")
	if err != nil {
		return err
	}
	c, err := e.Call(r.Context(), principal(r), id)
	if err != nil {
		return err
	}
	httpjson.Write(w, http.StatusOK, c)
	return nil
}
