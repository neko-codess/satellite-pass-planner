// Package usecase holds the orbit service's logic: tracks, passes and
// access windows.
//
// Clean Architecture rule: this package depends on domain and on the
// interfaces below. It never imports an SGP4 library directly. The
// propagation package implements these interfaces, and main.go wires them
// together. Tests use small fakes instead.
package usecase

import (
	"time"

	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/domain"
)

// Propagator turns a TLE into a model of one satellite that can be asked
// about any moment in time.
type Propagator interface {
	// Load parses and validates the TLE once (line lengths, checksums).
	// It returns an error instead of crashing on bad input.
	Load(tle domain.TLE) (Satellite, error)
}

// Satellite answers "where is it?" questions for one satellite.
// All times must be UTC; implementations convert them for the library.
type Satellite interface {
	// Epoch is the moment the TLE describes, used to show TLE age.
	Epoch() time.Time

	// SubPoint is the point on the ground directly below the satellite,
	// and the satellite's altitude, at time t.
	SubPoint(t time.Time) (domain.Geodetic, error)

	// LookAngles is where the satellite appears in the sky from the
	// given ground point at time t. The pass finder uses ElevationDeg.
	LookAngles(t time.Time, from domain.GroundPoint) (domain.LookAngles, error)

	// ECEF is the satellite's position (km) and velocity relative to the
	// rotating Earth (km/s), both in the Earth-fixed frame. Access windows
	// use it for off-nadir angle, look side and ascending/descending.
	ECEF(t time.Time) (pos, vel domain.Vec3, err error)
}
