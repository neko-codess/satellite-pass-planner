package golden

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/neko-codess/satellite-pass-planner/internal/tletext"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/domain"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/propagation"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/usecase"
)

// Benchmark: 100 real Earth-observation satellites (CelesTrak "resource"
// group snapshot), 4 stations, 24 hours. Same input, two settings:
//   - Sequential: Workers = 1 (one satellite at a time)
//   - Concurrent: Workers = 0 (= runtime.NumCPU())
//
// Run: make bench

const benchSatellites = 100

func benchInput(b *testing.B) ([]domain.TLE, []domain.GroundPoint, domain.TimeWindow) {
	b.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(), "testdata", "bench-tles.txt"))
	if err != nil {
		b.Fatal(err)
	}
	parsed, err := tletext.Parse(string(raw))
	if err != nil {
		b.Fatal(err)
	}
	var tles []domain.TLE
	for _, p := range parsed {
		tle := domain.TLE{Name: p.Name, Line1: p.Line1, Line2: p.Line2}
		if _, err := (propagation.SGP4{}).Load(tle); err != nil {
			continue // skip anything this library can't propagate (e.g. deep space)
		}
		tles = append(tles, tle)
		if len(tles) == benchSatellites {
			break
		}
	}
	if len(tles) < benchSatellites {
		b.Fatalf("only %d usable TLEs", len(tles))
	}
	stations := []domain.GroundPoint{
		{ID: "tokyo", LatDeg: 35.68, LonDeg: 139.77},
		{ID: "svalbard", LatDeg: 78.23, LonDeg: 15.39},
		{ID: "hawaii", LatDeg: 19.82, LonDeg: -155.47},
		{ID: "kiruna", LatDeg: 67.86, LonDeg: 20.96},
	}
	start := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	return tles, stations, domain.TimeWindow{Start: start, End: start.Add(24 * time.Hour)}
}

func benchmarkFindPasses(b *testing.B, workers int) {
	tles, stations, w := benchInput(b)
	u := usecase.NewOrbit(propagation.SGP4{})
	u.Workers = workers
	b.ResetTimer()
	for b.Loop() {
		if _, err := u.FindPasses(context.Background(), tles, stations, w, 10); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFindPasses_Sequential(b *testing.B) { benchmarkFindPasses(b, 1) }
func BenchmarkFindPasses_Concurrent(b *testing.B) { benchmarkFindPasses(b, 0) }
