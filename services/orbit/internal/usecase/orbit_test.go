package usecase

import (
	"context"
	"errors"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/domain"
)

// fakeProp / fakeSat replace SGP4 in use-case tests. The fake satellite's
// elevation is a repeating smooth "hill": it rises above the horizon
// every `period`, peaking at `peak` degrees. That gives passes at exactly
// known times, so we test the use-case logic, not orbit physics.
type fakeProp struct {
	sats map[string]*fakeSat
}

func (p fakeProp) Load(t domain.TLE) (Satellite, error) {
	s, ok := p.sats[t.Name]
	if !ok {
		return nil, errors.New("unknown satellite")
	}
	return s, nil
}

type fakeSat struct {
	period time.Duration // time between pass peaks
	offset time.Duration // first peak after t0
	peak   float64       // max elevation, degrees
	calls  atomic.Int64
	fail   bool
}

func (s *fakeSat) Epoch() time.Time { return t0 }
func (s *fakeSat) SubPoint(t time.Time) (domain.Geodetic, error) {
	s.calls.Add(1)
	return domain.Geodetic{LatDeg: 0, LonDeg: 0, AltKm: 500}, nil
}
func (s *fakeSat) ECEF(time.Time) (domain.Vec3, domain.Vec3, error) {
	return domain.Vec3{}, domain.Vec3{}, errors.New("not used")
}
func (s *fakeSat) LookAngles(t time.Time, _ domain.GroundPoint) (domain.LookAngles, error) {
	s.calls.Add(1)
	if s.fail {
		return domain.LookAngles{}, errors.New("propagation failed")
	}
	// Distance (in seconds) to the nearest peak.
	x := math.Mod(t.Sub(t0).Seconds()-s.offset.Seconds(), s.period.Seconds())
	if x < 0 {
		x += s.period.Seconds()
	}
	if x > s.period.Seconds()/2 {
		x -= s.period.Seconds()
	}
	// Cosine hill 600 s wide, -30 degrees everywhere else.
	el := -30.0
	if math.Abs(x) < 300 {
		el = -30 + (s.peak+30)*(0.5+0.5*math.Cos(math.Pi*x/300))
	}
	return domain.LookAngles{ElevationDeg: el}, nil
}

func TestFindPasses_FakeSatellite(t *testing.T) {
	sat := &fakeSat{period: 90 * time.Minute, offset: 20 * time.Minute, peak: 60}
	u := NewOrbit(fakeProp{sats: map[string]*fakeSat{"A": sat}})
	w := domain.TimeWindow{Start: t0, End: t0.Add(4 * time.Hour)}

	passes, err := u.FindPasses(context.Background(),
		[]domain.TLE{{Name: "A"}}, []domain.GroundPoint{{ID: "tokyo"}}, w, 10)
	if err != nil {
		t.Fatal(err)
	}
	// Peaks at 20, 110, 200 min (290 is after the 4 h window).
	if len(passes) != 3 {
		t.Fatalf("got %d passes, want 3: %+v", len(passes), passes)
	}
	for i, p := range passes {
		wantPeak := t0.Add(20*time.Minute + time.Duration(i)*90*time.Minute)
		if d := p.MaxElevationTime.Sub(wantPeak).Abs(); d > time.Second {
			t.Errorf("pass %d peak at %s, want %s", i, p.MaxElevationTime, wantPeak)
		}
		if math.Abs(p.MaxElevationDeg-60) > 0.01 {
			t.Errorf("pass %d max elevation %.3f, want 60", i, p.MaxElevationDeg)
		}
		// The hill is symmetric, so AOS and LOS are equally far from the peak.
		if d := (p.MaxElevationTime.Sub(p.AOS) - p.LOS.Sub(p.MaxElevationTime)).Abs(); d > 2*time.Second {
			t.Errorf("pass %d not symmetric around the peak: AOS %s, LOS %s", i, p.AOS, p.LOS)
		}
		if p.Satellite != "A" || p.StationID != "tokyo" {
			t.Errorf("pass %d labelled %s/%s", i, p.Satellite, p.StationID)
		}
	}
}

func TestFindPasses_SortedAcrossSatellites(t *testing.T) {
	u := NewOrbit(fakeProp{sats: map[string]*fakeSat{
		"late":  {period: 100 * time.Minute, offset: 50 * time.Minute, peak: 40},
		"early": {period: 100 * time.Minute, offset: 10 * time.Minute, peak: 40},
	}})
	w := domain.TimeWindow{Start: t0, End: t0.Add(3 * time.Hour)}
	passes, err := u.FindPasses(context.Background(),
		[]domain.TLE{{Name: "late"}, {Name: "early"}}, []domain.GroundPoint{{ID: "s"}}, w, 10)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(passes); i++ {
		if passes[i].AOS.Before(passes[i-1].AOS) {
			t.Fatalf("passes not sorted by AOS at index %d", i)
		}
	}
	if passes[0].Satellite != "early" {
		t.Errorf("first pass from %q, want early", passes[0].Satellite)
	}
}

func TestFindPasses_OneSatelliteFails(t *testing.T) {
	// One failing satellite fails the whole request, with its name in the
	// error. The others are cancelled through the shared context.
	sats := map[string]*fakeSat{"bad": {period: time.Hour, peak: 50, fail: true}}
	tles := []domain.TLE{{Name: "bad"}}
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		sats[n] = &fakeSat{period: time.Hour, peak: 50}
		tles = append(tles, domain.TLE{Name: n})
	}
	u := NewOrbit(fakeProp{sats: sats})
	w := domain.TimeWindow{Start: t0, End: t0.Add(48 * time.Hour)}
	_, err := u.FindPasses(context.Background(), tles, []domain.GroundPoint{{ID: "s"}}, w, 10)
	if err == nil || !contains(err.Error(), `satellite "bad"`) {
		t.Fatalf("err = %v, want an error naming satellite \"bad\"", err)
	}
}

func TestFindPasses_UnknownTLEIsInvalidInput(t *testing.T) {
	u := NewOrbit(fakeProp{sats: map[string]*fakeSat{}})
	w := domain.TimeWindow{Start: t0, End: t0.Add(time.Hour)}
	_, err := u.FindPasses(context.Background(), []domain.TLE{{Name: "x"}}, nil, w, 10)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
}

func TestFindPasses_DeadlineStopsWork(t *testing.T) {
	sats := map[string]*fakeSat{}
	var tles []domain.TLE
	for _, n := range []string{"a", "b", "c", "d"} {
		sats[n] = &fakeSat{period: time.Hour, peak: 50}
		tles = append(tles, domain.TLE{Name: n})
	}
	u := NewOrbit(fakeProp{sats: sats})
	u.PassStep = time.Second // lots of work: 1 year at 1 s steps
	w := domain.TimeWindow{Start: t0, End: t0.Add(365 * 24 * time.Hour)}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := u.FindPasses(ctx, tles, []domain.GroundPoint{{ID: "s"}}, w, 10)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("took %s after a 50 ms deadline; workers did not stop", took)
	}
}

func TestFindPasses_BadWindow(t *testing.T) {
	u := NewOrbit(fakeProp{})
	_, err := u.FindPasses(context.Background(), nil, nil, domain.TimeWindow{Start: t0, End: t0}, 10)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
}

func TestComputeTracks_PointCountAndLimit(t *testing.T) {
	u := NewOrbit(fakeProp{sats: map[string]*fakeSat{"A": {period: time.Hour}}})
	w := domain.TimeWindow{Start: t0, End: t0.Add(time.Hour)}
	tracks, err := u.ComputeTracks(context.Background(), []domain.TLE{{Name: "A"}}, w, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 1 || len(tracks[0].Points) != 61 { // 0..60 minutes inclusive
		t.Fatalf("got %d tracks / %d points, want 1 / 61", len(tracks), len(tracks[0].Points))
	}
	_, err = u.ComputeTracks(context.Background(), []domain.TLE{{Name: "A"}},
		domain.TimeWindow{Start: t0, End: t0.Add(7 * 24 * time.Hour)}, time.Second)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput for too many points", err)
	}
}

func TestFindAccess_BadRange(t *testing.T) {
	u := NewOrbit(fakeProp{})
	w := domain.TimeWindow{Start: t0, End: t0.Add(time.Hour)}
	for _, r := range [][2]float64{{-1, 10}, {30, 20}, {10, 95}} {
		if _, err := u.FindAccess(context.Background(), nil, nil, w, r[0], r[1]); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("range %v: err = %v, want ErrInvalidInput", r, err)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
