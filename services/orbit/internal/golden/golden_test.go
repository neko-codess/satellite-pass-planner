// Package golden compares the orbit service with skyfield, an independent
// astronomy library. This is the project's correctness proof.
//
// Reference data: testdata/golden/*.json, made by tools/reference/generate.py
// from the same TLE snapshot (data/demo-tles.txt) and stations.
//
// Tolerances (from SPEC 9.2):
//   - sub-satellite point within 1 km
//   - AOS / LOS within 5 seconds
//   - max elevation within 0.1 degrees
package golden

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/neko-codess/satellite-pass-planner/internal/tletext"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/domain"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/propagation"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/usecase"
)

func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
}

func readJSON(t *testing.T, rel string, v any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(), rel))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
}

func loadTLEs(t *testing.T) []domain.TLE {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(), "data", "demo-tles.txt"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := tletext.Parse(string(b))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]domain.TLE, len(parsed))
	for i, p := range parsed {
		out[i] = domain.TLE{Name: p.Name, Line1: p.Line1, Line2: p.Line2}
	}
	return out
}

type meta struct {
	Start           time.Time `json:"start"`
	Hours           int       `json:"hours"`
	MinElevationDeg float64   `json:"minElevationDeg"`
}

// surfaceDistanceKm is the great-circle distance between two lat/lon points.
func surfaceDistanceKm(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371.0
	p1, p2 := lat1*math.Pi/180, lat2*math.Pi/180
	dp, dl := p2-p1, (lon2-lon1)*math.Pi/180
	a := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * r * math.Asin(math.Sqrt(a))
}

func TestGolden_SubPoints(t *testing.T) {
	var ref struct {
		Points []struct {
			Satellite string    `json:"satellite"`
			Time      time.Time `json:"time"`
			LatDeg    float64   `json:"latDeg"`
			LonDeg    float64   `json:"lonDeg"`
			AltKm     float64   `json:"altKm"`
		} `json:"points"`
	}
	readJSON(t, "testdata/golden/subpoints.json", &ref)

	sats := map[string]usecase.Satellite{}
	for _, tle := range loadTLEs(t) {
		s, err := propagation.SGP4{}.Load(tle)
		if err != nil {
			t.Fatal(err)
		}
		sats[tle.Name] = s
	}

	var worstGround, worstAlt float64
	for _, p := range ref.Points {
		got, err := sats[p.Satellite].SubPoint(p.Time)
		if err != nil {
			t.Fatal(err)
		}
		d := surfaceDistanceKm(p.LatDeg, p.LonDeg, got.LatDeg, got.LonDeg)
		da := math.Abs(p.AltKm - got.AltKm)
		worstGround, worstAlt = math.Max(worstGround, d), math.Max(worstAlt, da)
		if d > 1 || da > 1 {
			t.Errorf("%s at %s: ground error %.3f km, altitude error %.3f km (limit 1 km)",
				p.Satellite, p.Time.Format(time.RFC3339), d, da)
		}
	}
	t.Logf("%d sub-points: worst ground error %.3f km, worst altitude error %.3f km",
		len(ref.Points), worstGround, worstAlt)
}

func TestGolden_Passes(t *testing.T) {
	var ref struct {
		meta
		Passes []struct {
			Satellite        string    `json:"satellite"`
			StationID        string    `json:"stationId"`
			AOS              time.Time `json:"aos"`
			LOS              time.Time `json:"los"`
			MaxElevationTime time.Time `json:"maxElevationTime"`
			MaxElevationDeg  float64   `json:"maxElevationDeg"`
		} `json:"passes"`
	}
	readJSON(t, "testdata/golden/passes.json", &ref)

	var scenario struct {
		Stations []struct {
			ID   string  `json:"id"`
			Lat  float64 `json:"lat"`
			Lon  float64 `json:"lon"`
			AltM float64 `json:"altM"`
		} `json:"stations"`
	}
	readJSON(t, "data/demo-scenario.json", &scenario)
	var stations []domain.GroundPoint
	for _, s := range scenario.Stations {
		stations = append(stations, domain.GroundPoint{ID: s.ID, LatDeg: s.Lat, LonDeg: s.Lon, AltM: s.AltM})
	}

	u := usecase.NewOrbit(propagation.SGP4{})
	w := domain.TimeWindow{Start: ref.Start, End: ref.Start.Add(time.Duration(ref.Hours) * time.Hour)}
	got, err := u.FindPasses(context.Background(), loadTLEs(t), stations, w, ref.MinElevationDeg)
	if err != nil {
		t.Fatal(err)
	}

	// Match each reference pass with ours: same satellite and station,
	// AOS within a minute (a wrong match would be ~90 minutes off).
	used := make([]bool, len(got))
	var worstAOS, worstLOS, worstEl time.Duration
	var worstElDeg float64
	for _, r := range ref.Passes {
		idx := -1
		for i, g := range got {
			if !used[i] && g.Satellite == r.Satellite && g.StationID == r.StationID &&
				g.AOS.Sub(r.AOS).Abs() < time.Minute {
				idx = i
				break
			}
		}
		if idx < 0 {
			t.Errorf("missing pass: %s over %s, AOS %s", r.Satellite, r.StationID, r.AOS.Format(time.RFC3339))
			continue
		}
		used[idx] = true
		g := got[idx]

		dAOS, dLOS := g.AOS.Sub(r.AOS).Abs(), g.LOS.Sub(r.LOS).Abs()
		dEl := math.Abs(g.MaxElevationDeg - r.MaxElevationDeg)
		worstAOS, worstLOS = max(worstAOS, dAOS), max(worstLOS, dLOS)
		worstEl = max(worstEl, g.MaxElevationTime.Sub(r.MaxElevationTime).Abs())
		worstElDeg = math.Max(worstElDeg, dEl)

		if dAOS > 5*time.Second || dLOS > 5*time.Second {
			t.Errorf("%s over %s at %s: AOS off by %s, LOS off by %s (limit 5 s)",
				r.Satellite, r.StationID, r.AOS.Format(time.RFC3339), dAOS, dLOS)
		}
		if dEl > 0.1 {
			t.Errorf("%s over %s at %s: max elevation %.3f, reference %.3f (limit 0.1 deg)",
				r.Satellite, r.StationID, r.AOS.Format(time.RFC3339), g.MaxElevationDeg, r.MaxElevationDeg)
		}
	}

	// Anything we found that skyfield did not, apart from passes clipped
	// by the window edges (the script skips those), is a false pass.
	for i, g := range got {
		if !used[i] && !g.ClippedStart && !g.ClippedEnd {
			t.Errorf("extra pass not in reference: %s over %s, AOS %s", g.Satellite, g.StationID, g.AOS.Format(time.RFC3339))
		}
	}

	t.Logf("%d reference passes matched. Worst: AOS %s, LOS %s, max-elevation time %s, max elevation %.4f deg",
		len(ref.Passes), worstAOS, worstLOS, worstEl, worstElDeg)
}
