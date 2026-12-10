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
