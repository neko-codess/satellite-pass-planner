package httpapi

import (
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/neko-codess/satellite-pass-planner/services/api/internal/domain"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/usecase"
)

func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"defaults":   s.Scenario.Defaults,
		"serverTime": s.Now().UTC(),
		"limits": map[string]any{
			"satellites": usecase.MaxSatellites, "stations": usecase.MaxStations,
			"targets": usecase.MaxTargets, "windowHours": int(usecase.MaxWindow.Hours()),
		},
	})
}

// --- catalogue ---------------------------------------------------------------

func (s *Server) listSatellites(w http.ResponseWriter, r *http.Request) {
	sats, err := s.Catalog.Satellites(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	now := s.Now()
	out := make([]satelliteDTO, len(sats))
	for i, x := range sats {
		out[i] = toSatellite(x, now)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) addSatellite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TLE     string `json:"tle"`
		NoradID int    `json:"noradId"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var sat domain.Satellite
	var err error
	switch {
	case strings.TrimSpace(in.TLE) != "":
		sat, err = s.Catalog.AddSatelliteTLE(r.Context(), in.TLE)
	case in.NoradID != 0:
		sat, err = s.Catalog.AddSatelliteNorad(r.Context(), in.NoradID)
	default:
		err = errors.Join(usecase.ErrInvalid, errors.New(`send {"tle": "..."} or {"noradId": 25544}`))
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toSatellite(sat, s.Now()))
}

func (s *Server) listStations(w http.ResponseWriter, r *http.Request) {
	st, err := s.Catalog.Stations(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]stationDTO, len(st))
	for i, x := range st {
		out[i] = toStation(x)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) addStation(w http.ResponseWriter, r *http.Request) {
	var in stationDTO
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	st, err := s.Catalog.AddStation(r.Context(), domain.Station{Name: in.Name, LatDeg: in.Lat, LonDeg: in.Lon, AltM: in.AltM, MinElevationDeg: in.MinElevation})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toStation(st))
}

func (s *Server) listTargets(w http.ResponseWriter, r *http.Request) {
	tg, err := s.Catalog.Targets(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]targetDTO, len(tg))
	for i, x := range tg {
		out[i] = toTarget(x)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) addTarget(w http.ResponseWriter, r *http.Request) {
	var in targetDTO
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	tg, err := s.Catalog.AddTarget(r.Context(), domain.Target{Name: in.Name, LatDeg: in.Lat, LonDeg: in.Lon})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTarget(tg))
}

func (s *Server) listRequests(w http.ResponseWriter, r *http.Request) {
	rq, err := s.Catalog.Requests(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]requestDTO, len(rq))
	for i, x := range rq {
		out[i] = toRequest(x)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) addRequest(w http.ResponseWriter, r *http.Request) {
	var in requestDTO
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	rq, err := s.Catalog.AddRequest(r.Context(), domain.ImagingRequest{TargetID: in.TargetID, Priority: in.Priority, Deadline: in.Deadline})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toRequest(rq))
}

func (s *Server) reset(w http.ResponseWriter, r *http.Request) {
	if err := s.Catalog.Reset(r.Context(), s.Scenario, s.Now()); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset"})
}

// --- computations ------------------------------------------------------------

func (s *Server) tracks(w http.ResponseWriter, r *http.Request) {
	win, err := s.window(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	step, err := floatParam(r, "step", float64(s.Scenario.Defaults.TrackStepSeconds))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tracks, err := s.Compute.Tracks(r.Context(), win, time.Duration(step)*time.Second)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]trackDTO, len(tracks))
	for i, t := range tracks {
		out[i] = toTrack(t)
	}
	writeJSON(w, http.StatusOK, map[string]any{"window": windowDTO{win.Start, win.End}, "tracks": out})
}

func (s *Server) passes(w http.ResponseWriter, r *http.Request) {
	win, err := s.window(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	minEl, err := floatParam(r, "minElevation", 0) // 0: use each station's own minimum
	if err != nil {
		s.fail(w, r, err)
		return
	}
	passes, err := s.Compute.Passes(r.Context(), win, minEl)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]passDTO, len(passes))
	for i, p := range passes {
		out[i] = toPass(p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"window": windowDTO{win.Start, win.End}, "passes": out})
}

func (s *Server) access(w http.ResponseWriter, r *http.Request) {
	win, err := s.window(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	minOff, err1 := floatParam(r, "minOffNadir", s.Scenario.Defaults.MinOffNadir)
	maxOff, err2 := floatParam(r, "maxOffNadir", s.Scenario.Defaults.MaxOffNadir)
	if err := errors.Join(err1, err2); err != nil {
		s.fail(w, r, err)
		return
	}
	wins, err := s.Compute.Access(r.Context(), win, minOff, maxOff)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]accessDTO, len(wins))
	for i, a := range wins {
		out[i] = toAccess(a)
	}
	writeJSON(w, http.StatusOK, map[string]any{"window": windowDTO{win.Start, win.End}, "windows": out})
}

func (s *Server) plan(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Start          time.Time `json:"start"`
		End            time.Time `json:"end"`
		ImagingSeconds int       `json:"imagingSeconds"`
		GapSeconds     int       `json:"gapSeconds"`
		MinOffNadir    float64   `json:"minOffNadir"`
		MaxOffNadir    float64   `json:"maxOffNadir"`
	}
	if r.ContentLength != 0 {
		if err := decode(r, &in); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if in.Start.IsZero() {
		in.Start = s.Now().UTC().Truncate(time.Minute)
	}
	if in.End.IsZero() {
		in.End = in.Start.Add(time.Duration(s.Scenario.Defaults.WindowHours) * time.Hour)
	}
	if in.MaxOffNadir == 0 {
		in.MinOffNadir, in.MaxOffNadir = s.Scenario.Defaults.MinOffNadir, s.Scenario.Defaults.MaxOffNadir
	}
	plan, err := s.Planner.Plan(r.Context(), domain.Window{Start: in.Start.UTC(), End: in.End.UTC()}, usecase.PlanSettings{
		ImagingDuration: time.Duration(in.ImagingSeconds) * time.Second,
		MinGap:          time.Duration(in.GapSeconds) * time.Second,
		MinOffNadir:     in.MinOffNadir, MaxOffNadir: in.MaxOffNadir,
		MinElevation: s.Scenario.Defaults.MinElevation,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toPlan(plan))
}

// --- static frontend ---------------------------------------------------------

// static serves the built React app. Unknown paths get index.html so
// client-side routes work. Hashed assets are cached for a year.
func (s *Server) static() http.Handler {
	if s.Web == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "frontend not built: run `make web` (the API is at /api/)", http.StatusNotFound)
		})
	}
	files := http.FileServerFS(s.Web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(s.Web, p); err != nil {
			r.URL.Path = "/" // SPA fallback
			p = "index.html"
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}
