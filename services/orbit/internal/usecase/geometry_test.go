package usecase

import (
	"math"
	"testing"

	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/domain"
)

// Hand-built geometry: a satellite 700 km above (lat 0, lon 0), moving
// north. Targets are placed east or west of the ground track, so the
// right answers are known from a picture.
func TestGeometry(t *testing.T) {
	satPos, _ := groundToECEF(domain.GroundPoint{LatDeg: 0, LonDeg: 0, AltM: 700_000})
	north := domain.Vec3{Z: 7.5}
	south := domain.Vec3{Z: -7.5}

	tests := []struct {
		name         string
		vel          domain.Vec3
		target       domain.GroundPoint
		wantSide     domain.LookSide
		wantAsc      bool
		wantOffNadir float64 // degrees, approximate
		wantVisible  bool
	}{
		{
			name:     "moving north, target east: right",
			vel:      north,
			target:   domain.GroundPoint{LatDeg: 0, LonDeg: 3},
			wantSide: domain.LookRight, wantAsc: true, wantVisible: true,
			wantOffNadir: 25, // ~334 km away from 700 km up
		},
		{
			name:     "moving north, target west: left",
			vel:      north,
			target:   domain.GroundPoint{LatDeg: 0, LonDeg: -3},
			wantSide: domain.LookLeft, wantAsc: true, wantVisible: true,
			wantOffNadir: 25,
		},
		{
			name:     "moving south, target east: left",
			vel:      south,
			target:   domain.GroundPoint{LatDeg: 0, LonDeg: 3},
			wantSide: domain.LookLeft, wantAsc: false, wantVisible: true,
			wantOffNadir: 25,
		},
		{
			name:     "target directly below: off-nadir 0",
			vel:      north,
			target:   domain.GroundPoint{LatDeg: 0, LonDeg: 0},
			wantSide: domain.LookLeft /* undefined straight down; not checked */, wantAsc: true, wantVisible: true,
			wantOffNadir: 0,
		},
		{
			name:     "target on the other side of the Earth: not visible",
			vel:      north,
			target:   domain.GroundPoint{LatDeg: 0, LonDeg: 180},
			wantSide: "", wantAsc: true, wantVisible: false,
			wantOffNadir: -1, // not checked
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tgtPos, tgtUp := groundToECEF(tc.target)
			g := geometry(satPos, tc.vel, tgtPos, tgtUp)

			if visible := g.ElevationDeg > 0; visible != tc.wantVisible {
				t.Fatalf("visible = %v (elevation %.1f), want %v", visible, g.ElevationDeg, tc.wantVisible)
			}
			if !tc.wantVisible {
				return
			}
			if g.Ascending != tc.wantAsc {
				t.Errorf("ascending = %v, want %v", g.Ascending, tc.wantAsc)
			}
			if tc.wantOffNadir > 0 && g.Side != tc.wantSide {
				t.Errorf("side = %s, want %s", g.Side, tc.wantSide)
			}
			if tc.wantOffNadir >= 0 && math.Abs(g.OffNadirDeg-tc.wantOffNadir) > 1.5 {
				t.Errorf("off-nadir = %.2f, want about %.0f", g.OffNadirDeg, tc.wantOffNadir)
			}
		})
	}
}

func TestGroundToECEF_EquatorAndPole(t *testing.T) {
	eq, _ := groundToECEF(domain.GroundPoint{LatDeg: 0, LonDeg: 0})
	if math.Abs(eq.X-6378.137) > 1e-6 || math.Abs(eq.Y) > 1e-6 || math.Abs(eq.Z) > 1e-6 {
		t.Errorf("equator/prime meridian = %+v, want (6378.137, 0, 0)", eq)
	}
	pole, up := groundToECEF(domain.GroundPoint{LatDeg: 90})
	// The polar radius is ~21 km shorter than the equatorial one (flattening).
	if math.Abs(pole.Z-6356.752) > 0.01 {
		t.Errorf("north pole Z = %.3f, want 6356.752", pole.Z)
	}
	if math.Abs(up.Z-1) > 1e-9 {
		t.Errorf("up at the pole = %+v, want (0, 0, 1)", up)
	}
}
