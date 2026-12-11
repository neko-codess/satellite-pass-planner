// Package domain holds the API service's data types. Standard library only.
package domain

import "time"

// Satellite is a catalogue entry: a TLE plus identity.
// ID is the NORAD catalogue number as a string (e.g. "25544").
type Satellite struct {
	ID      string
	Name    string
	NoradID int
	Line1   string
	Line2   string
	Epoch   time.Time
}

// Station is a ground station that can contact satellites.
type Station struct {
	ID              string
	Name            string
	LatDeg          float64
	LonDeg          float64
	AltM            float64
	MinElevationDeg float64
}

// Target is a point of interest to image.
type Target struct {
	ID     string
	Name   string
	LatDeg float64
	LonDeg float64
}

// Window is a planning window [Start, End) in UTC.
type Window struct {
	Start time.Time
	End   time.Time
}

type TrackPoint struct {
	Time   time.Time
	LatDeg float64
	LonDeg float64
	AltKm  float64
}

type Track struct {
	SatelliteID string
	Points      []TrackPoint
}

type Pass struct {
	SatelliteID      string
	StationID        string
	AOS              time.Time
	LOS              time.Time
	MaxElevationTime time.Time
	MaxElevationDeg  float64
	ClippedStart     bool
	ClippedEnd       bool
}

type AccessWindow struct {
	SatelliteID    string
	TargetID       string
	Start          time.Time
	End            time.Time
	BestTime       time.Time
	MinOffNadirDeg float64
	LookSide       string // "left" | "right"
	Ascending      bool
	ClippedStart   bool
	ClippedEnd     bool
}

// ImagingRequest asks for one image of a target before a deadline.
// Priority 1 is the most important, 5 the least (like "P1" incidents).
type ImagingRequest struct {
	ID       string
	TargetID string
	Priority int
	Deadline time.Time
}

// Rejection reasons for requests the planner could not schedule.
const (
	ReasonNoAccess      = "no_access_before_deadline"
	ReasonSatelliteBusy = "satellite_busy"
	ReasonNoDownlink    = "no_downlink_before_deadline"
	ReasonStationBusy   = "station_conflict"
	ReasonUnknownTarget = "unknown_target"
)

// ScheduledRequest is a request the planner fitted into the plan.
type ScheduledRequest struct {
	RequestID    string
	TargetID     string
	Priority     int
	SatelliteID  string
	ImagingStart time.Time
	ImagingEnd   time.Time
	OffNadirDeg  float64
	LookSide     string
	Downlink     Pass // the contact used to send the image to the ground
}

// RejectedRequest is a request the planner could not fit, with the reason.
type RejectedRequest struct {
	RequestID string
	TargetID  string
	Priority  int
	Reason    string
	Message   string
}

type Plan struct {
	Window      Window
	Scheduled   []ScheduledRequest
	Rejected    []RejectedRequest
	ByPriority  map[int][2]int // priority -> [requested, scheduled]
	GeneratedAt time.Time
}
