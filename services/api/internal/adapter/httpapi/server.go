// Package httpapi is the REST API for the browser, plus serving the
// built frontend from the same origin (no CORS needed).
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/neko-codess/satellite-pass-planner/services/api/internal/domain"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/usecase"
)

type Server struct {
	Catalog  *usecase.Catalog
	Compute  *usecase.Compute
	Planner  *usecase.Planner
	Scenario usecase.Scenario
	Web      fs.FS // built frontend; may be nil
	Log      *slog.Logger
	Now      func() time.Time
}

// Handler returns the full HTTP handler with routes and middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/config", s.getConfig)

	mux.HandleFunc("GET /api/satellites", s.listSatellites)
	mux.HandleFunc("POST /api/satellites", s.addSatellite)
	mux.HandleFunc("DELETE /api/satellites/{id}", s.del(s.Catalog.DeleteSatellite))

	mux.HandleFunc("GET /api/stations", s.listStations)
	mux.HandleFunc("POST /api/stations", s.addStation)
	mux.HandleFunc("DELETE /api/stations/{id}", s.del(s.Catalog.DeleteStation))

	mux.HandleFunc("GET /api/targets", s.listTargets)
	mux.HandleFunc("POST /api/targets", s.addTarget)
	mux.HandleFunc("DELETE /api/targets/{id}", s.del(s.Catalog.DeleteTarget))

	mux.HandleFunc("GET /api/requests", s.listRequests)
	mux.HandleFunc("POST /api/requests", s.addRequest)
	mux.HandleFunc("DELETE /api/requests/{id}", s.del(s.Catalog.DeleteRequest))

	mux.HandleFunc("GET /api/tracks", s.tracks)
	mux.HandleFunc("GET /api/passes", s.passes)
	mux.HandleFunc("GET /api/access", s.access)
	mux.HandleFunc("POST /api/plan", s.plan)
	mux.HandleFunc("POST /api/reset", s.reset)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such endpoint")
	})
	mux.Handle("/", s.static())

	return Chain(mux,
		RequestID(),
		AccessLog(s.Log),
		Recover(s.Log),
		SecurityHeaders(),
		RateLimit(20, 40),
		BodyLimit(64<<10),
		Gzip(),
	)
}

// --- helpers -----------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError uses the single error shape from the spec:
// {"error": {"code": "invalid_argument", "message": "..."}}
func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

// fail maps use-case errors to HTTP status codes.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	msg := err.Error()
	switch {
	case errors.Is(err, usecase.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_argument", strings.TrimPrefix(msg, usecase.ErrInvalid.Error()+": "))
	case errors.Is(err, usecase.ErrLimit):
		writeError(w, http.StatusBadRequest, "limit_exceeded", strings.TrimPrefix(msg, usecase.ErrLimit.Error()+": "))
	case errors.Is(err, usecase.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", strings.TrimPrefix(msg, usecase.ErrNotFound.Error()+": "))
	case errors.Is(err, usecase.ErrUpstream):
		writeError(w, http.StatusServiceUnavailable, "unavailable", strings.TrimPrefix(msg, usecase.ErrUpstream.Error()+": "))
	default:
		s.Log.Error("request failed", "request_id", requestID(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return errors.Join(usecase.ErrLimit, errors.New("request body too large"))
		}
		return errors.Join(usecase.ErrInvalid, errors.New("invalid JSON body: "+err.Error()))
	}
	return nil
}

// window reads ?start=&end= (RFC 3339). Defaults: now (to the minute) and
// start + the scenario's default window.
func (s *Server) window(r *http.Request) (domain.Window, error) {
	q := r.URL.Query()
	start := s.Now().UTC().Truncate(time.Minute)
	if v := q.Get("start"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return domain.Window{}, errors.Join(usecase.ErrInvalid, errors.New("start must be an RFC 3339 time, e.g. 2026-12-11T00:00:00Z"))
		}
		start = t.UTC()
	}
	end := start.Add(time.Duration(s.Scenario.Defaults.WindowHours) * time.Hour)
	if v := q.Get("end"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return domain.Window{}, errors.Join(usecase.ErrInvalid, errors.New("end must be an RFC 3339 time"))
		}
		end = t.UTC()
	}
	return domain.Window{Start: start, End: end}, nil
}

func floatParam(r *http.Request, name string, def float64) (float64, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return def, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, errors.Join(usecase.ErrInvalid, errors.New(name+" must be a number"))
	}
	return f, nil
}

// del builds a DELETE handler: 204 No Content on success, 404 if unknown.
func (s *Server) del(fn func(ctx context.Context, id string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(r.Context(), r.PathValue("id")); err != nil {
			s.fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
