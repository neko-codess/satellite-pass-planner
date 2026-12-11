package usecase

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/neko-codess/satellite-pass-planner/data"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/domain"
)

// fakeOrbit counts calls and records the minimum elevations it was given.
type fakeOrbit struct {
	calls  atomic.Int64
	minEls chan float64
}

func (f *fakeOrbit) Tracks(context.Context, []domain.Satellite, domain.Window, time.Duration) ([]domain.Track, error) {
	f.calls.Add(1)
	return []domain.Track{{SatelliteID: "x"}}, nil
}
func (f *fakeOrbit) Passes(_ context.Context, _ []domain.Satellite, st []domain.Station, _ domain.Window, minEl float64) ([]domain.Pass, error) {
	f.calls.Add(1)
	if f.minEls != nil {
		f.minEls <- minEl
	}
	var out []domain.Pass
	for _, s := range st {
		out = append(out, domain.Pass{StationID: s.ID, AOS: base})
	}
	return out, nil
}
func (f *fakeOrbit) Access(context.Context, []domain.Satellite, []domain.Target, domain.Window, float64, float64) ([]domain.AccessWindow, error) {
	f.calls.Add(1)
	return nil, nil
}

// memRepo is a minimal Repository for use-case tests.
type memRepo struct {
	sats []domain.Satellite
	st   []domain.Station
	tg   []domain.Target
	rq   []domain.ImagingRequest
}

func (m *memRepo) ListSatellites(context.Context) ([]domain.Satellite, error) {
	return append([]domain.Satellite(nil), m.sats...), nil
}
func (m *memRepo) PutSatellite(_ context.Context, s domain.Satellite) error {
	for i := range m.sats {
		if m.sats[i].ID == s.ID {
			m.sats[i] = s
			return nil
		}
	}
	m.sats = append(m.sats, s)
	return nil
}
func (m *memRepo) DeleteSatellite(context.Context, string) error { return nil }
func (m *memRepo) ListStations(context.Context) ([]domain.Station, error) {
	return append([]domain.Station(nil), m.st...), nil
}
func (m *memRepo) PutStation(_ context.Context, s domain.Station) error {
	m.st = append(m.st, s)
	return nil
}
func (m *memRepo) DeleteStation(context.Context, string) error { return nil }
func (m *memRepo) ListTargets(context.Context) ([]domain.Target, error) {
	return append([]domain.Target(nil), m.tg...), nil
}
func (m *memRepo) PutTarget(_ context.Context, t domain.Target) error {
	m.tg = append(m.tg, t)
	return nil
}
func (m *memRepo) DeleteTarget(context.Context, string) error { return nil }
func (m *memRepo) ListRequests(context.Context) ([]domain.ImagingRequest, error) {
	return append([]domain.ImagingRequest(nil), m.rq...), nil
}
func (m *memRepo) PutRequest(_ context.Context, r domain.ImagingRequest) error {
	m.rq = append(m.rq, r)
	return nil
}
func (m *memRepo) DeleteRequest(context.Context, string) error { return nil }
func (m *memRepo) Replace(_ context.Context, s []domain.Satellite, st []domain.Station, tg []domain.Target, rq []domain.ImagingRequest) error {
	m.sats, m.st, m.tg, m.rq = s, st, tg, rq
	return nil
}

func demoRepo(t *testing.T) *memRepo {
	t.Helper()
	sc, err := LoadScenario(data.DemoScenario, data.DemoTLEs)
	if err != nil {
		t.Fatal(err)
	}
	r := &memRepo{}
	if err := (&Catalog{Repo: r}).Reset(context.Background(), sc, base); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPasses_GroupsStationsByMinElevation(t *testing.T) {
	// Demo stations: Svalbard has min 5, the rest 10. With request
	// minElevation 0 that is two groups (5 and 10) -> two orbit calls.
	// With minElevation 20, every station is raised to 20 -> one call.
	repo := demoRepo(t)
	w := domain.Window{Start: base, End: base.Add(time.Hour)}

	f := &fakeOrbit{minEls: make(chan float64, 10)}
	c := &Compute{Repo: repo, Orbit: f}
	if _, err := c.Passes(context.Background(), w, 0); err != nil {
		t.Fatal(err)
	}
	if n := f.calls.Load(); n != 2 {
		t.Errorf("minElevation 0: %d orbit calls, want 2", n)
	}

	f2 := &fakeOrbit{minEls: make(chan float64, 10)}
	c2 := &Compute{Repo: repo, Orbit: f2}
	passes, err := c2.Passes(context.Background(), w, 20)
	if err != nil {
		t.Fatal(err)
	}
	if n := f2.calls.Load(); n != 1 || <-f2.minEls != 20 {
		t.Errorf("minElevation 20: want one call with 20")
	}
	if len(passes) != 4 {
		t.Errorf("got %d passes, want one per station (4)", len(passes))
	}
}

func TestCompute_CacheHitsAndExpires(t *testing.T) {
	repo := demoRepo(t)
	f := &fakeOrbit{}
	now := base
	cache := NewTTLCache(5 * time.Minute)
	cache.Now = func() time.Time { return now }
	c := &Compute{Repo: repo, Orbit: f, Cache: cache}
	w := domain.Window{Start: base, End: base.Add(time.Hour)}

	for range 3 {
		if _, err := c.Tracks(context.Background(), w, time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.calls.Load(); n != 1 {
		t.Errorf("3 identical requests made %d orbit calls, want 1 (cached)", n)
	}
	now = now.Add(6 * time.Minute)
	if _, err := c.Tracks(context.Background(), w, time.Minute); err != nil {
		t.Fatal(err)
	}
	if n := f.calls.Load(); n != 2 {
		t.Errorf("after expiry: %d calls, want 2", n)
	}
	if _, err := c.Tracks(context.Background(), w, 2*time.Minute); err != nil {
		t.Fatal(err)
	}
	if n := f.calls.Load(); n != 3 {
		t.Errorf("different step: %d calls, want 3 (different cache key)", n)
	}
}

func TestCompute_Validation(t *testing.T) {
	c := &Compute{Repo: demoRepo(t), Orbit: &fakeOrbit{}}
	ctx := context.Background()
	tests := []struct {
		name string
		err  error
		want error
	}{
		{"end before start", func() error {
			_, e := c.Passes(ctx, domain.Window{Start: base, End: base.Add(-time.Hour)}, 10)
			return e
		}(), ErrInvalid},
		{"window over 7 days", func() error {
			_, e := c.Passes(ctx, domain.Window{Start: base, End: base.Add(8 * 24 * time.Hour)}, 10)
			return e
		}(), ErrLimit},
		{"min elevation 95", func() error {
			_, e := c.Passes(ctx, domain.Window{Start: base, End: base.Add(time.Hour)}, 95)
			return e
		}(), ErrInvalid},
		{"off-nadir min > max", func() error {
			_, e := c.Access(ctx, domain.Window{Start: base, End: base.Add(time.Hour)}, 40, 10)
			return e
		}(), ErrInvalid},
		{"track step 1 s", func() error {
			_, e := c.Tracks(ctx, domain.Window{Start: base, End: base.Add(time.Hour)}, time.Second)
			return e
		}(), ErrInvalid},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if !errors.Is(tc.err, tc.want) {
				t.Errorf("err = %v, want %v", tc.err, tc.want)
			}
		})
	}
}

func TestCatalog(t *testing.T) {
	ctx := context.Background()
	repo := demoRepo(t)
	c := &Catalog{Repo: repo}

	st, err := c.AddStation(ctx, domain.Station{Name: "Tokyo", LatDeg: 35, LonDeg: 139, MinElevationDeg: 10})
	if err != nil {
		t.Fatal(err)
	}
	if st.ID != "tokyo-2" {
		t.Errorf("duplicate name got ID %q, want tokyo-2", st.ID)
	}
	if _, err := c.AddStation(ctx, domain.Station{Name: "x", LatDeg: 91}); !errors.Is(err, ErrInvalid) {
		t.Errorf("lat 91: err = %v, want ErrInvalid", err)
	}
	if _, err := c.AddTarget(ctx, domain.Target{Name: "  "}); !errors.Is(err, ErrInvalid) {
		t.Errorf("blank name: err = %v, want ErrInvalid", err)
	}
	if _, err := c.AddRequest(ctx, domain.ImagingRequest{TargetID: "mt-fuji", Priority: 0, Deadline: base}); !errors.Is(err, ErrInvalid) {
		t.Errorf("priority 0: err = %v, want ErrInvalid", err)
	}
	if _, err := c.AddRequest(ctx, domain.ImagingRequest{TargetID: "nope", Priority: 1, Deadline: base}); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown target: err = %v, want ErrInvalid", err)
	}

	// Re-adding an existing satellite updates it (no duplicate, no limit hit).
	before := len(repo.sats)
	iss := repo.sats[0]
	if _, err := c.AddSatelliteTLE(ctx, iss.Name+"\n"+iss.Line1+"\n"+iss.Line2); err != nil {
		t.Fatal(err)
	}
	if len(repo.sats) != before {
		t.Errorf("re-adding a satellite changed the count from %d to %d", before, len(repo.sats))
	}
	if _, err := c.AddSatelliteTLE(ctx, "garbage"); !errors.Is(err, ErrInvalid) {
		t.Errorf("garbage TLE: err = %v, want ErrInvalid", err)
	}
	if _, err := c.AddSatelliteNorad(ctx, 25544); !errors.Is(err, ErrInvalid) {
		t.Errorf("NORAD with no source: err = %v, want ErrInvalid", err)
	}
}
