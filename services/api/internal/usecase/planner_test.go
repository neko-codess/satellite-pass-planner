package usecase

import (
	"testing"
	"time"

	"github.com/neko-codess/satellite-pass-planner/services/api/internal/domain"
)

var base = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

func mins(m float64) time.Time { return base.Add(time.Duration(m * float64(time.Minute))) }

// aw builds an access window [from, to] minutes, best at the middle.
func aw(sat, target string, from, to float64) domain.AccessWindow {
	return domain.AccessWindow{SatelliteID: sat, TargetID: target, Start: mins(from), End: mins(to),
		BestTime: mins((from + to) / 2), MinOffNadirDeg: 20, LookSide: "right"}
}

func ps(sat, station string, from, to float64) domain.Pass {
	return domain.Pass{SatelliteID: sat, StationID: station, AOS: mins(from), LOS: mins(to), MaxElevationDeg: 40}
}

func rq(id, target string, prio int, deadlineMin float64) domain.ImagingRequest {
	return domain.ImagingRequest{ID: id, TargetID: target, Priority: prio, Deadline: mins(deadlineMin)}
}

// Each case is a tiny hand-made world built to trigger one outcome.
func TestBuildPlan(t *testing.T) {
	targets := map[string]bool{"fuji": true, "bay": true}

	tests := []struct {
		name       string
		reqs       []domain.ImagingRequest
		access     []domain.AccessWindow
		passes     []domain.Pass
		wantSched  map[string]string // request -> satellite
		wantReason map[string]string // request -> rejection reason
	}{
		{
			name:      "simple: image, then downlink before the deadline",
			reqs:      []domain.ImagingRequest{rq("r1", "fuji", 1, 300)},
			access:    []domain.AccessWindow{aw("A", "fuji", 10, 15)},
			passes:    []domain.Pass{ps("A", "tokyo", 60, 70)},
			wantSched: map[string]string{"r1": "A"},
		},
		{
			name:       "no access before the deadline",
			reqs:       []domain.ImagingRequest{rq("r1", "fuji", 1, 30)},
			access:     []domain.AccessWindow{aw("A", "fuji", 100, 105)},
			passes:     []domain.Pass{ps("A", "tokyo", 200, 210)},
			wantReason: map[string]string{"r1": domain.ReasonNoAccess},
		},
		{
			name:       "access window shorter than the imaging time",
			reqs:       []domain.ImagingRequest{rq("r1", "fuji", 1, 300)},
			access:     []domain.AccessWindow{aw("A", "fuji", 10, 10.5)}, // 30 s
			passes:     []domain.Pass{ps("A", "tokyo", 60, 70)},
			wantReason: map[string]string{"r1": domain.ReasonNoAccess},
		},
		{
			name: "satellite busy: higher priority request takes the only slot",
			reqs: []domain.ImagingRequest{rq("low", "bay", 3, 300), rq("high", "fuji", 1, 300)},
			// Fuji and the bay are close: the same pass sees both, 1 minute apart.
			access:     []domain.AccessWindow{aw("A", "fuji", 10, 14), aw("A", "bay", 11, 15)},
			passes:     []domain.Pass{ps("A", "tokyo", 60, 70)},
			wantSched:  map[string]string{"high": "A"},
			wantReason: map[string]string{"low": domain.ReasonSatelliteBusy},
		},
		{
			name:       "no downlink: the only pass is before imaging",
			reqs:       []domain.ImagingRequest{rq("r1", "fuji", 1, 300)},
			access:     []domain.AccessWindow{aw("A", "fuji", 100, 105)},
			passes:     []domain.Pass{ps("A", "tokyo", 10, 20)},
			wantReason: map[string]string{"r1": domain.ReasonNoDownlink},
		},
		{
			name:       "no downlink: the pass ends after the deadline",
			reqs:       []domain.ImagingRequest{rq("r1", "fuji", 1, 65)},
			access:     []domain.AccessWindow{aw("A", "fuji", 10, 15)},
			passes:     []domain.Pass{ps("A", "tokyo", 60, 70)},
			wantReason: map[string]string{"r1": domain.ReasonNoDownlink},
		},
		{
			name: "station conflict: another satellite already holds the station",
			reqs: []domain.ImagingRequest{rq("first", "fuji", 1, 300), rq("second", "bay", 2, 300)},
			access: []domain.AccessWindow{
				aw("A", "fuji", 10, 15),
				aw("B", "bay", 20, 25),
			},
			passes: []domain.Pass{
				ps("A", "tokyo", 60, 70),
				ps("B", "tokyo", 65, 75), // overlaps A's downlink at the same station
			},
			wantSched:  map[string]string{"first": "A"},
			wantReason: map[string]string{"second": domain.ReasonStationBusy},
		},
		{
			name: "same satellite can reuse its own downlink pass",
			reqs: []domain.ImagingRequest{rq("r1", "fuji", 1, 300), rq("r2", "bay", 1, 300)},
			access: []domain.AccessWindow{
				aw("A", "fuji", 10, 15),
				aw("A", "bay", 30, 35),
			},
			passes:    []domain.Pass{ps("A", "tokyo", 60, 70)},
			wantSched: map[string]string{"r1": "A", "r2": "A"},
		},
		{
			name: "falls back to the second window when the first is busy",
			reqs: []domain.ImagingRequest{rq("high", "fuji", 1, 300), rq("low", "bay", 2, 300)},
			access: []domain.AccessWindow{
				aw("A", "fuji", 10, 14),
				aw("A", "bay", 11, 15),   // busy because of "high"
				aw("A", "bay", 100, 105), // later window works
			},
			passes:    []domain.Pass{ps("A", "tokyo", 150, 160)},
			wantSched: map[string]string{"high": "A", "low": "A"},
		},
		{
			name:       "unknown target",
			reqs:       []domain.ImagingRequest{rq("r1", "deleted", 1, 300)},
			wantReason: map[string]string{"r1": domain.ReasonUnknownTarget},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			plan := BuildPlan(tc.reqs, targets, tc.access, tc.passes, PlanSettings{})

			gotSched := map[string]string{}
			for _, s := range plan.Scheduled {
				gotSched[s.RequestID] = s.SatelliteID
				if s.ImagingEnd.Sub(s.ImagingStart) != time.Minute {
					t.Errorf("%s: imaging lasts %s, want 1m", s.RequestID, s.ImagingEnd.Sub(s.ImagingStart))
				}
				if s.Downlink.AOS.Before(s.ImagingEnd) {
					t.Errorf("%s: downlink starts before imaging ends", s.RequestID)
				}
			}
			gotReason := map[string]string{}
			for _, r := range plan.Rejected {
				gotReason[r.RequestID] = r.Reason
				if r.Message == "" {
					t.Errorf("%s: rejection has no message", r.RequestID)
				}
			}
			if !equalMaps(gotSched, tc.wantSched) {
				t.Errorf("scheduled = %v, want %v", gotSched, tc.wantSched)
			}
			if !equalMaps(gotReason, tc.wantReason) {
				t.Errorf("rejected = %v, want %v", gotReason, tc.wantReason)
			}
		})
	}
}

func TestBuildPlan_PriorityMetrics(t *testing.T) {
	plan := BuildPlan(
		[]domain.ImagingRequest{rq("a", "fuji", 1, 300), rq("b", "fuji", 2, 5)},
		map[string]bool{"fuji": true},
		[]domain.AccessWindow{aw("A", "fuji", 10, 15)},
		[]domain.Pass{ps("A", "tokyo", 60, 70)},
		PlanSettings{})
	if plan.ByPriority[1] != [2]int{1, 1} || plan.ByPriority[2] != [2]int{1, 0} {
		t.Errorf("by priority = %v, want 1:[1 1] 2:[1 0]", plan.ByPriority)
	}
}

func equalMaps(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
