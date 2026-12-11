package propagation

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/domain"
)

// A real ISS TLE (epoch 2025-05-18). These tests check the wrapper's
// plumbing (units, frames, time zones, errors), not SGP4 accuracy. The
// golden tests against skyfield check accuracy.
var issTLE = domain.TLE{
	Name:  "ISS (ZARYA)",
	Line1: "1 25544U 98067A   25138.37048074  .00007749  00000+0  14567-3 0  9994",
	Line2: "2 25544  51.6369  94.7823 0002558 120.7586  15.7840 15.49587957510533",
}

func loadISS(t *testing.T) *satellite {
	t.Helper()
	sat, err := SGP4{}.Load(issTLE)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return sat.(*satellite)
}

func TestLoad_RejectsBadChecksum(t *testing.T) {
	bad := issTLE
	// Change the last digit (the checksum) of line 1.
	bad.Line1 = bad.Line1[:68] + "0"
	if _, err := (SGP4{}).Load(bad); err == nil {
		t.Fatal("expected an error for a bad checksum, got nil")
	}
}

func TestLoad_RejectsGarbage(t *testing.T) {
	// The old go-satellite library calls log.Fatal on input like this,
	// which would kill the whole server. Ours must return an error.
	garbage := domain.TLE{Name: "x", Line1: "hello", Line2: strings.Repeat("?", 69)}
	if _, err := (SGP4{}).Load(garbage); err == nil {
		t.Fatal("expected an error for garbage input, got nil")
	}
}

func TestEpoch(t *testing.T) {
	sat := loadISS(t)
	// Day 138.37048074 of 2025 = 18 May, 0.37048074 * 24h = 08:53:29.3 UTC.
	want := time.Date(2025, 5, 18, 8, 53, 29, 0, time.UTC)
	if d := sat.Epoch().Sub(want); d < -time.Second || d > time.Second {
		t.Errorf("Epoch = %s, want about %s", sat.Epoch(), want)
	}
}

func TestSubPoint_IsPlausibleForISS(t *testing.T) {
	sat := loadISS(t)
	for _, offset := range []time.Duration{0, 30 * time.Minute, 6 * time.Hour, 24 * time.Hour} {
		g, err := sat.SubPoint(sat.Epoch().Add(offset))
		if err != nil {
			t.Fatalf("SubPoint(+%s): %v", offset, err)
		}
		// The ISS flies at roughly 400-430 km. If this were metres, or the
		// distance from the Earth's centre, it would be far outside.
		if g.AltKm < 380 || g.AltKm > 450 {
			t.Errorf("+%s: altitude %.1f km, want 380-450", offset, g.AltKm)
		}
		// Inclination is 51.6 deg, so the satellite never goes further north
		// or south than that, measured from the Earth's CENTRE (geocentric).
		// Map latitude is GEODETIC (measured against local "up" on the
		// slightly flattened Earth), which is up to ~0.2 deg larger. So the
		// limit is ~51.8, not 51.6. (This test first failed at 51.74!)
		// Radians would show up as tiny values; this checks degrees too.
		if math.Abs(g.LatDeg) > 51.9 {
			t.Errorf("+%s: latitude %.2f, want within +-51.9", offset, g.LatDeg)
		}
		if g.LonDeg < -180 || g.LonDeg >= 180 {
			t.Errorf("+%s: longitude %.2f outside [-180, 180)", offset, g.LonDeg)
		}
	}
}

func TestSubPoint_TimeZoneDoesNotMatter(t *testing.T) {
	// The same instant written in UTC and in Tokyo time must give the same
	// position. Without the .UTC() in eciAt, this would be 9 hours off.
	sat := loadISS(t)
	utc := sat.Epoch().Add(time.Hour)
	tokyo := utc.In(time.FixedZone("JST", 9*60*60))

	a, err := sat.SubPoint(utc)
	if err != nil {
		t.Fatal(err)
	}
	b, err := sat.SubPoint(tokyo)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Errorf("UTC gave %+v, JST gave %+v; want identical", a, b)
	}
}

func TestLookAngles_StationDirectlyBelow(t *testing.T) {
	// Put a station exactly under the satellite. Then the satellite must be
	// (almost) straight overhead, and its range must be about its altitude.
	// This one test catches several classic bugs at once:
	//   - degrees vs radians (elevation would not be ~90),
	//   - TEME vs Earth-fixed mix-ups (the station would be in the wrong place),
	//   - metres vs km for the station altitude (range would be off by ~km).
	sat := loadISS(t)
	when := sat.Epoch().Add(2 * time.Hour)

	sub, err := sat.SubPoint(when)
	if err != nil {
		t.Fatal(err)
	}
	station := domain.GroundPoint{ID: "below", LatDeg: sub.LatDeg, LonDeg: sub.LonDeg, AltM: 0}

	la, err := sat.LookAngles(when, station)
	if err != nil {
		t.Fatal(err)
	}
	if la.ElevationDeg < 89 {
		t.Errorf("elevation %.3f deg, want about 90 (overhead)", la.ElevationDeg)
	}
	if math.Abs(la.RangeKm-sub.AltKm) > 1 {
		t.Errorf("range %.2f km, want about altitude %.2f km", la.RangeKm, sub.AltKm)
	}
}

func TestLookAngles_StationOnOtherSideOfEarth(t *testing.T) {
	// From the opposite side of the planet the satellite is below the horizon.
	sat := loadISS(t)
	when := sat.Epoch().Add(2 * time.Hour)
	sub, err := sat.SubPoint(when)
	if err != nil {
		t.Fatal(err)
	}
	antipode := domain.GroundPoint{ID: "antipode", LatDeg: -sub.LatDeg, LonDeg: NormalizeLongitude(sub.LonDeg + 180)}

	la, err := sat.LookAngles(when, antipode)
	if err != nil {
		t.Fatal(err)
	}
	if la.ElevationDeg > -80 {
		t.Errorf("elevation %.1f deg, want about -90 (straight down through the Earth)", la.ElevationDeg)
	}
}

func TestNormalizeLongitude(t *testing.T) {
	tests := []struct {
		name string
		in   float64
		want float64
	}{
		{"already in range", 139.7, 139.7},
		{"zero", 0, 0},
		{"just past +180 wraps to the west", 190, -170},
		{"just past -180 wraps to the east", -190, 170},
		{"+180 becomes -180 (range is [-180, 180))", 180, -180},
		{"-180 stays -180", -180, -180},
		{"full turn", 360, 0},
		{"one and a half turns", 540, -180},
		{"large negative", -725, -5},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := NormalizeLongitude(tc.in); math.Abs(got-tc.want) > 1e-9 {
				t.Errorf("NormalizeLongitude(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestECEF_MatchesSubPoint(t *testing.T) {
	// The Earth-fixed position must point at the same longitude as the
	// sub-satellite point (longitude is the same for geocentric and
	// geodetic coordinates), and its length must be Earth radius + altitude.
	sat := loadISS(t)
	when := sat.Epoch().Add(3 * time.Hour)
	pos, vel, err := sat.ECEF(when)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := sat.SubPoint(when)
	if err != nil {
		t.Fatal(err)
	}
	lon := math.Atan2(pos.Y, pos.X) * 180 / math.Pi
	if d := math.Abs(NormalizeLongitude(lon - sub.LonDeg)); d > 0.01 {
		t.Errorf("ECEF longitude %.4f, sub-point longitude %.4f", lon, sub.LonDeg)
	}
	r := math.Sqrt(pos.X*pos.X + pos.Y*pos.Y + pos.Z*pos.Z)
	if r < 6356+380 || r > 6378+450 {
		t.Errorf("|pos| = %.1f km, want Earth radius + ~420 km", r)
	}
	// Speed relative to the ground: a bit under the ~7.66 km/s inertial speed.
	v := math.Sqrt(vel.X*vel.X + vel.Y*vel.Y + vel.Z*vel.Z)
	if v < 7.0 || v > 7.7 {
		t.Errorf("ground-relative speed %.3f km/s, want ~7.2-7.6", v)
	}
}
