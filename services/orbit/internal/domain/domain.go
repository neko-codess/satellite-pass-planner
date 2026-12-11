// Package domain holds the orbit service's plain data types.
// It imports nothing from the project, only the standard library.
//
// Units are part of every field name (Deg, Km, M) so a unit mix-up is
// visible when reading the code.
package domain

import "time"

// TLE is a Two-Line Element set: a snapshot of one satellite's orbit at
// its epoch. It does not change as the satellite moves; SGP4 uses it to
// predict the position at any time.
type TLE struct {
	Name  string
	Line1 string
	Line2 string
}

// GroundPoint is a fixed place on the Earth: a ground station or an
// imaging target. Note the altitude is in metres, not kilometres.
type GroundPoint struct {
	ID     string
	LatDeg float64
	LonDeg float64 // east positive
	AltM   float64
}

// Geodetic is a position as latitude, longitude and altitude above the
// Earth's ellipsoid. For a satellite this is its sub-satellite point plus
// its height.
type Geodetic struct {
	LatDeg float64
	LonDeg float64 // normalised to [-180, 180)
	AltKm  float64
}

// LookAngles is where a satellite appears in the sky, seen from a ground
// point.
type LookAngles struct {
	AzimuthDeg   float64 // compass direction: 0 = north, 90 = east
	ElevationDeg float64 // angle above the horizon: 0 = horizon, 90 = overhead
	RangeKm      float64 // straight-line distance to the satellite
}

// TimeWindow is a half-open interval [Start, End) in UTC.
type TimeWindow struct {
	Start time.Time
	End   time.Time
}

// Vec3 is a 3D vector in km (positions) or km/s (velocities).
type Vec3 struct{ X, Y, Z float64 }

// TrackPoint is one sample of a ground track.
type TrackPoint struct {
	Time time.Time
	Geodetic
}

// Track is the ground track of one satellite over a window.
type Track struct {
	Satellite string
	Points    []TrackPoint
}

// Pass is one contact between a satellite and a ground station: the time
// the satellite is above the station's minimum elevation.
type Pass struct {
	Satellite        string
	StationID        string
	AOS              time.Time // acquisition of signal: rises above the minimum
	LOS              time.Time // loss of signal: drops below the minimum
	MaxElevationTime time.Time
	MaxElevationDeg  float64
	ClippedStart     bool // already in progress at the window start (AOS is the window start)
	ClippedEnd       bool // still in progress at the window end (LOS is the window end)
}

// LookSide is which side of the ground track a target is on, facing the
// direction of travel.
type LookSide string

const (
	LookLeft  LookSide = "left"
	LookRight LookSide = "right"
)

// AccessWindow is a period when a satellite can image a target: the target
// is above the horizon and inside the allowed off-nadir range.
type AccessWindow struct {
	Satellite      string
	TargetID       string
	Start          time.Time
	End            time.Time
	MinOffNadirDeg float64   // best (smallest) off-nadir angle in the window
	BestTime       time.Time // when the smallest off-nadir angle happens
	LookSide       LookSide  // at BestTime
	Ascending      bool      // moving north at BestTime
	ClippedStart   bool
	ClippedEnd     bool
}
