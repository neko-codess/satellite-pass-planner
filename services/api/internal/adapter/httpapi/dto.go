package httpapi

import (
	"fmt"
	"math"
	"time"

	"github.com/neko-codess/satellite-pass-planner/services/api/internal/domain"
)

// JSON shapes of the REST API. All times are RFC 3339 UTC strings.
// Keeping DTOs separate from domain types means the JSON contract can't
// change by accident when a domain struct changes.

type satelliteDTO struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	NoradID int       `json:"noradId"`
	Epoch   time.Time `json:"epoch"`
	AgeDays float64   `json:"ageDays"`
	Line1   string    `json:"line1"`
	Line2   string    `json:"line2"`
}

func toSatellite(s domain.Satellite, now time.Time) satelliteDTO {
	return satelliteDTO{ID: s.ID, Name: s.Name, NoradID: s.NoradID, Epoch: s.Epoch.UTC(),
		AgeDays: round(now.Sub(s.Epoch).Hours()/24, 2), Line1: s.Line1, Line2: s.Line2}
}

type stationDTO struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Lat          float64 `json:"lat"`
	Lon          float64 `json:"lon"`
	AltM         float64 `json:"altM"`
	MinElevation float64 `json:"minElevation"`
}

func toStation(s domain.Station) stationDTO {
	return stationDTO{ID: s.ID, Name: s.Name, Lat: s.LatDeg, Lon: s.LonDeg, AltM: s.AltM, MinElevation: s.MinElevationDeg}
}

type targetDTO struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

func toTarget(t domain.Target) targetDTO {
	return targetDTO{ID: t.ID, Name: t.Name, Lat: t.LatDeg, Lon: t.LonDeg}
}

// Track points are compact arrays [unixSeconds, lat, lon, altKm] because a
// 48-hour window has thousands of them per satellite.
type trackDTO struct {
	SatelliteID string       `json:"satelliteId"`
	Points      [][4]float64 `json:"points"`
}

func toTrack(t domain.Track) trackDTO {
	pts := make([][4]float64, len(t.Points))
	for i, p := range t.Points {
		pts[i] = [4]float64{float64(p.Time.Unix()), round(p.LatDeg, 4), round(p.LonDeg, 4), round(p.AltKm, 1)}
	}
	return trackDTO{SatelliteID: t.SatelliteID, Points: pts}
}

type passDTO struct {
	ID               string    `json:"id"`
	SatelliteID      string    `json:"satelliteId"`
	StationID        string    `json:"stationId"`
	AOS              time.Time `json:"aos"`
	LOS              time.Time `json:"los"`
	DurationSec      int       `json:"durationSec"`
	MaxElevation     float64   `json:"maxElevation"`
	MaxElevationTime time.Time `json:"maxElevationTime"`
	ClippedStart     bool      `json:"clippedStart"`
	ClippedEnd       bool      `json:"clippedEnd"`
}

func toPass(p domain.Pass) passDTO {
	return passDTO{
		ID:          fmt.Sprintf("%s|%s|%d", p.SatelliteID, p.StationID, p.AOS.Unix()),
		SatelliteID: p.SatelliteID, StationID: p.StationID,
		AOS: p.AOS.UTC(), LOS: p.LOS.UTC(), DurationSec: int(p.LOS.Sub(p.AOS).Seconds()),
		MaxElevation: round(p.MaxElevationDeg, 2), MaxElevationTime: p.MaxElevationTime.UTC(),
		ClippedStart: p.ClippedStart, ClippedEnd: p.ClippedEnd,
	}
}

type accessDTO struct {
	ID           string    `json:"id"`
	SatelliteID  string    `json:"satelliteId"`
	TargetID     string    `json:"targetId"`
	Start        time.Time `json:"start"`
	End          time.Time `json:"end"`
	DurationSec  int       `json:"durationSec"`
	BestTime     time.Time `json:"bestTime"`
	MinOffNadir  float64   `json:"minOffNadir"`
	LookSide     string    `json:"lookSide"`
	Ascending    bool      `json:"ascending"`
	ClippedStart bool      `json:"clippedStart"`
	ClippedEnd   bool      `json:"clippedEnd"`
}

func toAccess(a domain.AccessWindow) accessDTO {
	return accessDTO{
		ID:          fmt.Sprintf("%s|%s|%d", a.SatelliteID, a.TargetID, a.Start.Unix()),
		SatelliteID: a.SatelliteID, TargetID: a.TargetID,
		Start: a.Start.UTC(), End: a.End.UTC(), DurationSec: int(a.End.Sub(a.Start).Seconds()),
		BestTime: a.BestTime.UTC(), MinOffNadir: round(a.MinOffNadirDeg, 2),
		LookSide: a.LookSide, Ascending: a.Ascending, ClippedStart: a.ClippedStart, ClippedEnd: a.ClippedEnd,
	}
}

type requestDTO struct {
	ID       string    `json:"id"`
	TargetID string    `json:"targetId"`
	Priority int       `json:"priority"`
	Deadline time.Time `json:"deadline"`
}

func toRequest(r domain.ImagingRequest) requestDTO {
	return requestDTO{ID: r.ID, TargetID: r.TargetID, Priority: r.Priority, Deadline: r.Deadline.UTC()}
}

type scheduledDTO struct {
	RequestID    string    `json:"requestId"`
	TargetID     string    `json:"targetId"`
	Priority     int       `json:"priority"`
	SatelliteID  string    `json:"satelliteId"`
	ImagingStart time.Time `json:"imagingStart"`
	ImagingEnd   time.Time `json:"imagingEnd"`
	OffNadir     float64   `json:"offNadir"`
	LookSide     string    `json:"lookSide"`
	Downlink     passDTO   `json:"downlink"`
}

type rejectedDTO struct {
	RequestID string `json:"requestId"`
	TargetID  string `json:"targetId"`
	Priority  int    `json:"priority"`
	Reason    string `json:"reason"`
	Message   string `json:"message"`
}

type priorityStat struct {
	Priority  int `json:"priority"`
	Requested int `json:"requested"`
	Scheduled int `json:"scheduled"`
}

type planDTO struct {
	Window      windowDTO      `json:"window"`
	GeneratedAt time.Time      `json:"generatedAt"`
	Scheduled   []scheduledDTO `json:"scheduled"`
	Rejected    []rejectedDTO  `json:"rejected"`
	Metrics     struct {
		Requested  int            `json:"requested"`
		Scheduled  int            `json:"scheduled"`
		ByPriority []priorityStat `json:"byPriority"`
	} `json:"metrics"`
}

type windowDTO struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

func toPlan(p domain.Plan) planDTO {
	out := planDTO{Window: windowDTO{p.Window.Start.UTC(), p.Window.End.UTC()}, GeneratedAt: p.GeneratedAt,
		Scheduled: []scheduledDTO{}, Rejected: []rejectedDTO{}}
	for _, s := range p.Scheduled {
		out.Scheduled = append(out.Scheduled, scheduledDTO{
			RequestID: s.RequestID, TargetID: s.TargetID, Priority: s.Priority, SatelliteID: s.SatelliteID,
			ImagingStart: s.ImagingStart.UTC(), ImagingEnd: s.ImagingEnd.UTC(),
			OffNadir: round(s.OffNadirDeg, 2), LookSide: s.LookSide, Downlink: toPass(s.Downlink),
		})
	}
	for _, r := range p.Rejected {
		out.Rejected = append(out.Rejected, rejectedDTO(r))
	}
	out.Metrics.ByPriority = []priorityStat{}
	for prio := 1; prio <= 5; prio++ {
		if v, ok := p.ByPriority[prio]; ok {
			out.Metrics.ByPriority = append(out.Metrics.ByPriority, priorityStat{prio, v[0], v[1]})
			out.Metrics.Requested += v[0]
			out.Metrics.Scheduled += v[1]
		}
	}
	return out
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}
