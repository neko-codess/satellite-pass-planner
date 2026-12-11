// Package propagation adapts the github.com/akhenakh/sgp4 library to the
// usecase.Propagator interface.
//
// This is the only place in the orbit service that knows about the SGP4
// library. Everything that can go wrong at the library boundary is
// handled here, with tests:
//   - time:    we always pass UTC (the library reads calendar fields).
//   - units:   ground altitude goes in as metres, satellite altitude
//     comes out in km, angles come out in degrees.
//   - longitude: normalised to [-180, 180) for the map and the proto.
package propagation

import (
	"fmt"
	"math"
	"time"

	"github.com/akhenakh/sgp4"

	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/domain"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/usecase"
)

// SGP4 implements usecase.Propagator.
type SGP4 struct{}

// Compile-time check: if SGP4 stops matching the interface, the build fails
// here with a clear message instead of somewhere in main.go.
var _ usecase.Propagator = SGP4{}

// Load parses the TLE (checking line lengths and checksums) and returns a
// satellite model. Bad input returns an error; it never crashes the server.
func (SGP4) Load(t domain.TLE) (usecase.Satellite, error) {
	tle, err := sgp4.ParseTLELines([]string{t.Line1, t.Line2})
	if err != nil {
		return nil, fmt.Errorf("parse TLE %q: %w", t.Name, err)
	}
	// Run SGP4 initialisation once now, so model errors (e.g. a deep-space
	// orbit this library does not support) show up at load time.
	if _, err := tle.Initialize(); err != nil {
		return nil, fmt.Errorf("init TLE %q: %w", t.Name, err)
	}
	return &satellite{tle: tle}, nil
}

type satellite struct {
	tle *sgp4.TLE
}

func (s *satellite) Epoch() time.Time { return s.tle.EpochTime().UTC() }

// eciAt propagates the orbit to time t. The result is in the TEME frame
// (Earth-centred, not rotating with the Earth), in km and km/s.
func (s *satellite) eciAt(t time.Time) (sgp4.Eci, error) {
	// .UTC() matters: the library builds the Julian date from the calendar
	// fields (hour, minute...). A time.Time in Tokyo time would be read as
	// if 09:00 JST were 09:00 UTC: a 9-hour error.
	eci, err := s.tle.FindPositionAtTime(t.UTC())
	if err != nil {
		return sgp4.Eci{}, fmt.Errorf("propagate to %s: %w", t.UTC().Format(time.RFC3339), err)
	}
	return eci, nil
}

func (s *satellite) SubPoint(t time.Time) (domain.Geodetic, error) {
	eci, err := s.eciAt(t)
	if err != nil {
		return domain.Geodetic{}, err
	}
	// ToGeodetic rotates TEME -> Earth-fixed using sidereal time (GMST),
	// then converts to lat/lon on the ellipsoid. Output: degrees and km.
	lat, lon, altKm := eci.ToGeodetic()
	return domain.Geodetic{
		LatDeg: lat,
		LonDeg: NormalizeLongitude(lon),
		AltKm:  altKm,
	}, nil
}

func (s *satellite) LookAngles(t time.Time, from domain.GroundPoint) (domain.LookAngles, error) {
	eci, err := s.eciAt(t)
	if err != nil {
		return domain.LookAngles{}, err
	}
	sv := sgp4.StateVector{
		X: eci.Position.X, Y: eci.Position.Y, Z: eci.Position.Z,
		VX: eci.Velocity.X, VY: eci.Velocity.Y, VZ: eci.Velocity.Z,
	}
	obs, err := sv.GetLookAngle(&sgp4.Location{
		Latitude:  from.LatDeg,
		Longitude: from.LonDeg,
		Altitude:  from.AltM, // the library wants METRES here, unlike everywhere else
	}, t.UTC())
	if err != nil {
		return domain.LookAngles{}, fmt.Errorf("look angles from %q: %w", from.ID, err)
	}
	return domain.LookAngles{
		AzimuthDeg:   obs.LookAngles.Azimuth,
		ElevationDeg: obs.LookAngles.Elevation,
		RangeKm:      obs.LookAngles.Range,
	}, nil
}

// earthRotationRadPerSec is the Earth's rotation rate (WGS-84).
const earthRotationRadPerSec = 7.2921151467e-5

// ECEF rotates the TEME state into the Earth-fixed frame.
//
// Position: rotate about the Z axis (the Earth's spin axis) by GMST, the
// angle the Earth has turned. Velocity: rotate the same way, then subtract
// the ground's own motion (omega x r), so the result is the velocity
// relative to the rotating Earth. That is what "direction of travel over
// the ground" means for the look side.
func (s *satellite) ECEF(t time.Time) (pos, vel domain.Vec3, err error) {
	eci, err := s.eciAt(t)
	if err != nil {
		return domain.Vec3{}, domain.Vec3{}, err
	}
	g := eci.GreenwichSiderealTime()
	c, sn := math.Cos(g), math.Sin(g)
	p, v := eci.Position, eci.Velocity

	pos = domain.Vec3{
		X: c*p.X + sn*p.Y,
		Y: -sn*p.X + c*p.Y,
		Z: p.Z,
	}
	vel = domain.Vec3{
		X: c*v.X + sn*v.Y + earthRotationRadPerSec*pos.Y,
		Y: -sn*v.X + c*v.Y - earthRotationRadPerSec*pos.X,
		Z: v.Z,
	}
	return pos, vel, nil
}

// NormalizeLongitude maps any longitude in degrees to [-180, 180).
// Examples: 190 -> -170, -190 -> 170, 180 -> -180, 540 -> -180.
func NormalizeLongitude(lonDeg float64) float64 {
	l := math.Mod(lonDeg+180, 360) // Go's Mod keeps the sign: result in (-360, 360)
	if l < 0 {
		l += 360 // now in [0, 360)
	}
	return l - 180 // now in [-180, 180)
}
