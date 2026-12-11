package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/neko-codess/satellite-pass-planner/data"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/adapter/memory"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/domain"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/usecase"
)

var now = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

// fakeOrbit returns one pass per station and one access window per
// target, so handler tests don't need the orbit service.
type fakeOrbit struct{ fail error }

func (f fakeOrbit) Tracks(_ context.Context, sats []domain.Satellite, w domain.Window, step time.Duration) ([]domain.Track, error) {
	var out []domain.Track
	for _, s := range sats {
		out = append(out, domain.Track{SatelliteID: s.ID, Points: []domain.TrackPoint{{Time: w.Start, LatDeg: 1, LonDeg: 2, AltKm: 500}}})
	}
	return out, f.fail
}
func (f fakeOrbit) Passes(_ context.Context, sats []domain.Satellite, st []domain.Station, w domain.Window, minEl float64) ([]domain.Pass, error) {
	var out []domain.Pass
	for _, s := range st {
		out = append(out, domain.Pass{SatelliteID: sats[0].ID, StationID: s.ID, AOS: w.Start.Add(time.Hour),
			LOS: w.Start.Add(time.Hour + 8*time.Minute), MaxElevationTime: w.Start.Add(time.Hour + 4*time.Minute), MaxElevationDeg: 45})
	}
	return out, f.fail
}
func (f fakeOrbit) Access(_ context.Context, sats []domain.Satellite, tg []domain.Target, w domain.Window, _, _ float64) ([]domain.AccessWindow, error) {
	var out []domain.AccessWindow
	for _, t := range tg {
		out = append(out, domain.AccessWindow{SatelliteID: sats[0].ID, TargetID: t.ID, Start: w.Start.Add(10 * time.Minute),
			End: w.Start.Add(13 * time.Minute), BestTime: w.Start.Add(11*time.Minute + 30*time.Second), MinOffNadirDeg: 22, LookSide: "right"})
	}
	return out, f.fail
}

func newServer(t *testing.T, orbit usecase.OrbitClient) http.Handler {
	t.Helper()
	sc, err := usecase.LoadScenario(data.DemoScenario, data.DemoTLEs)
	if err != nil {
		t.Fatal(err)
	}
	repo := memory.New()
	cat := &usecase.Catalog{Repo: repo}
	if err := cat.Reset(context.Background(), sc, now); err != nil {
		t.Fatal(err)
	}
	comp := &usecase.Compute{Repo: repo, Orbit: orbit}
	s := &Server{
		Catalog: cat, Compute: comp, Scenario: sc,
		Planner: &usecase.Planner{Catalog: cat, Compute: comp, Now: func() time.Time { return now }},
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return now },
	}
	return s.Handler()
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestEndpoints(t *testing.T) {
	h := newServer(t, fakeOrbit{})
	tests := []struct {
		method, path, body string
		wantStatus         int
		wantInBody         string
	}{
		{"GET", "/api/healthz", "", 200, `"ok"`},
		{"GET", "/api/config", "", 200, `"windowHours":48`},
		{"GET", "/api/satellites", "", 200, `"noradId":25544`},
		{"GET", "/api/stations", "", 200, `"svalbard"`},
		{"GET", "/api/targets", "", 200, `"mt-fuji"`},
		{"GET", "/api/requests", "", 200, `"req-mt-fuji"`},
		{"GET", "/api/tracks?start=2026-12-11T00:00:00Z&end=2026-12-11T03:00:00Z", "", 200, `"points":[[`},
		{"GET", "/api/passes?start=2026-12-11T00:00:00Z", "", 200, `"durationSec":480`},
		{"GET", "/api/access", "", 200, `"lookSide":"right"`},
		{"POST", "/api/plan", "", 200, `"metrics"`},
		{"POST", "/api/stations", `{"name":"Cape Town","lat":-33.9,"lon":18.4,"minElevation":10}`, 201, `"id":"cape-town"`},
		{"POST", "/api/targets", `{"name":"Mt Everest","lat":27.99,"lon":86.93}`, 201, `"id":"mt-everest"`},
		{"POST", "/api/requests", `{"targetId":"amazon","priority":2,"deadline":"2026-12-12T00:00:00Z"}`, 201, `"req-amazon"`},
		{"DELETE", "/api/stations/hawaii", "", 204, ""},
		{"POST", "/api/reset", "", 200, `"reset"`},

		// Errors: one JSON shape, the right status code.
		{"DELETE", "/api/stations/nope", "", 404, `"code":"not_found"`},
		{"POST", "/api/stations", `{"name":"x","lat":95,"lon":0}`, 400, `"code":"invalid_argument"`},
		{"POST", "/api/stations", `{"name":"x","unknownField":1}`, 400, `invalid JSON body`},
		{"POST", "/api/satellites", `{"tle":"not a tle"}`, 400, `"code":"invalid_argument"`},
		{"POST", "/api/satellites", `{}`, 400, `noradId`},
		{"GET", "/api/passes?start=yesterday", "", 400, `RFC 3339`},
		{"GET", "/api/passes?start=2026-12-11T00:00:00Z&end=2026-12-25T00:00:00Z", "", 400, `"code":"limit_exceeded"`},
		{"GET", "/api/access?minOffNadir=50&maxOffNadir=10", "", 400, `off-nadir`},
		{"GET", "/api/nothing", "", 404, `"code":"not_found"`},
	}
	for _, tc := range tests {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := do(t, h, tc.method, tc.path, tc.body)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status %d, want %d; body %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.wantInBody) {
				t.Errorf("body %s does not contain %s", rec.Body.String(), tc.wantInBody)
			}
		})
	}
}

func TestOrbitDown_Returns503(t *testing.T) {
	h := newServer(t, fakeOrbit{fail: usecase.ErrUpstream})
	rec := do(t, h, "GET", "/api/passes", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", rec.Code)
	}
	var body struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Code != "unavailable" {
		t.Errorf("body %s: want error code unavailable", rec.Body.String())
	}
}

func TestRateLimit(t *testing.T) {
	h := newServer(t, fakeOrbit{})
	limited := 0
	for range 100 {
		req := httptest.NewRequest("GET", "/api/healthz", nil)
		req.RemoteAddr = "203.0.113.7:1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited == 0 {
		t.Error("100 instant requests from one IP were never rate limited")
	}
	// A different client is not affected.
	req := httptest.NewRequest("GET", "/api/healthz", nil)
	req.RemoteAddr = "198.51.100.9:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Errorf("other client got %d", rec.Code)
	}
}

func TestGzip(t *testing.T) {
	h := newServer(t, fakeOrbit{})
	req := httptest.NewRequest("GET", "/api/satellites", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Error("response not gzipped")
	}
}

func TestRequestID(t *testing.T) {
	h := newServer(t, fakeOrbit{})
	rec := do(t, h, "GET", "/api/healthz", "")
	if len(rec.Header().Get("X-Request-ID")) != 16 {
		t.Errorf("X-Request-ID = %q, want a 16-char id", rec.Header().Get("X-Request-ID"))
	}
}

// Many readers and writers at once, including reset. Run with -race:
// it fails if the memory repository has a data race.
func TestConcurrentRequests(t *testing.T) {
	h := newServer(t, fakeOrbit{})
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var req *http.Request
			switch i % 4 {
			case 0:
				req = httptest.NewRequest("POST", "/api/reset", nil)
			case 1:
				req = httptest.NewRequest("POST", "/api/targets", strings.NewReader(`{"name":"T","lat":1,"lon":2}`))
			default:
				req = httptest.NewRequest("GET", "/api/stations", nil)
			}
			req.RemoteAddr = "10.0.0." + string(rune('0'+i%10)) + ":1"
			h.ServeHTTP(httptest.NewRecorder(), req)
		}()
	}
	wg.Wait()
}
