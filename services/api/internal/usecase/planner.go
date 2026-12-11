package usecase

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/neko-codess/satellite-pass-planner/services/api/internal/domain"
)

// PlanSettings tune the planner.
type PlanSettings struct {
	ImagingDuration time.Duration // time the satellite spends on one image (default 60 s)
	MinGap          time.Duration // minimum gap between activities on one satellite (default 120 s)
	MinOffNadir     float64
	MaxOffNadir     float64
	MinElevation    float64
}

func (s *PlanSettings) defaults() {
	if s.ImagingDuration <= 0 {
		s.ImagingDuration = 60 * time.Second
	}
	if s.MinGap < 0 {
		s.MinGap = 0
	} else if s.MinGap == 0 {
		s.MinGap = 120 * time.Second
	}
	if s.MaxOffNadir == 0 {
		s.MinOffNadir, s.MaxOffNadir = 15, 45
	}
	if s.MinElevation == 0 {
		s.MinElevation = 10
	}
}

// Planner builds a conflict-free plan for the imaging requests.
type Planner struct {
	Catalog *Catalog
	Compute *Compute
	Now     func() time.Time
}

// Plan loads requests, access windows and passes, then runs the greedy
// algorithm in BuildPlan.
func (p *Planner) Plan(ctx context.Context, w domain.Window, s PlanSettings) (domain.Plan, error) {
	s.defaults()
	reqs, err := p.Catalog.Requests(ctx)
	if err != nil {
		return domain.Plan{}, err
	}
	access, err := p.Compute.Access(ctx, w, s.MinOffNadir, s.MaxOffNadir)
	if err != nil {
		return domain.Plan{}, err
	}
	passes, err := p.Compute.Passes(ctx, w, s.MinElevation)
	if err != nil {
		return domain.Plan{}, err
	}
	targets, err := p.Catalog.Targets(ctx)
	if err != nil {
		return domain.Plan{}, err
	}
	known := map[string]bool{}
	for _, t := range targets {
		known[t.ID] = true
	}
	plan := BuildPlan(reqs, known, access, passes, s)
	plan.Window = w
	plan.GeneratedAt = p.Now().UTC()
	return plan, nil
}

type slot struct{ start, end time.Time }

func overlaps(a, b slot) bool { return a.start.Before(b.end) && b.start.Before(a.end) }

// BuildPlan is the greedy planner. It is a pure function (no I/O), so
// it is easy to test with small hand-made inputs.
//
//  1. Sort requests by priority (1 first), then earliest deadline.
//  2. For each request, try its access windows in time order. Take the
//     first one where:
//     a. the imaging slot ends before the deadline,
//     b. the satellite has no other activity within MinGap of the slot,
//     c. a later pass of the same satellite ends before the deadline, and
//     its station is not already used by ANOTHER satellite at that time.
//  3. Reserve the imaging slot (satellite) and the downlink pass (station).
//  4. If nothing works, record the reason from the furthest step reached.
//
// Greedy is simple and explainable but not optimal: an early choice can
// block a better combination later. See DECISIONS.md.
func BuildPlan(reqs []domain.ImagingRequest, knownTargets map[string]bool,
	access []domain.AccessWindow, passes []domain.Pass, s PlanSettings) domain.Plan {

	s.defaults()
	order := append([]domain.ImagingRequest(nil), reqs...)
	sort.SliceStable(order, func(i, j int) bool {
		if order[i].Priority != order[j].Priority {
			return order[i].Priority < order[j].Priority
		}
		return order[i].Deadline.Before(order[j].Deadline)
	})

	sortedAccess := append([]domain.AccessWindow(nil), access...)
	sort.Slice(sortedAccess, func(i, j int) bool { return sortedAccess[i].Start.Before(sortedAccess[j].Start) })
	sortedPasses := append([]domain.Pass(nil), passes...)
	sort.Slice(sortedPasses, func(i, j int) bool { return sortedPasses[i].AOS.Before(sortedPasses[j].AOS) })

	busySat := map[string][]slot{}           // satellite -> imaging slots
	stationUse := map[string][]domain.Pass{} // station -> reserved downlink passes

	plan := domain.Plan{ByPriority: map[int][2]int{}}
	for _, r := range order {
		bp := plan.ByPriority[r.Priority]
		bp[0]++
		plan.ByPriority[r.Priority] = bp

		reject := func(reason, msg string) {
			plan.Rejected = append(plan.Rejected, domain.RejectedRequest{
				RequestID: r.ID, TargetID: r.TargetID, Priority: r.Priority, Reason: reason, Message: msg,
			})
		}
		if !knownTargets[r.TargetID] {
			reject(domain.ReasonUnknownTarget, fmt.Sprintf("target %q no longer exists", r.TargetID))
			continue
		}

		var sawAccess, sawFreeSatellite, sawDownlink bool
		var done bool
		for _, a := range sortedAccess {
			if a.TargetID != r.TargetID {
				continue
			}
			img := imagingSlot(a, s.ImagingDuration)
			if img.end.Sub(img.start) < s.ImagingDuration || img.end.After(r.Deadline) {
				continue // window too short, or too late
			}
			sawAccess = true

			// (b) satellite free, with a safety gap on both sides
			guarded := slot{img.start.Add(-s.MinGap), img.end.Add(s.MinGap)}
			busy := false
			for _, b := range busySat[a.SatelliteID] {
				busy = busy || overlaps(guarded, b)
			}
			if busy {
				continue
			}
			sawFreeSatellite = true

			// (c) a downlink pass after imaging, finished before the deadline,
			// on a station not used by another satellite at that time.
			for _, p := range sortedPasses {
				if p.SatelliteID != a.SatelliteID || p.AOS.Before(img.end) || p.LOS.After(r.Deadline) {
					continue
				}
				sawDownlink = true
				conflict := false
				for _, used := range stationUse[p.StationID] {
					if used.SatelliteID != p.SatelliteID && overlaps(slot{p.AOS, p.LOS}, slot{used.AOS, used.LOS}) {
						conflict = true
					}
				}
				if conflict {
					continue
				}
				// Reserve and record.
				busySat[a.SatelliteID] = append(busySat[a.SatelliteID], img)
				stationUse[p.StationID] = append(stationUse[p.StationID], p)
				plan.Scheduled = append(plan.Scheduled, domain.ScheduledRequest{
					RequestID: r.ID, TargetID: r.TargetID, Priority: r.Priority,
					SatelliteID: a.SatelliteID, ImagingStart: img.start, ImagingEnd: img.end,
					OffNadirDeg: a.MinOffNadirDeg, LookSide: a.LookSide, Downlink: p,
				})
				bp := plan.ByPriority[r.Priority]
				bp[1]++
				plan.ByPriority[r.Priority] = bp
				done = true
				break
			}
			if done {
				break
			}
		}
		if done {
			continue
		}
		switch {
		case !sawAccess:
			reject(domain.ReasonNoAccess, "no imaging opportunity ends before the deadline")
		case !sawFreeSatellite:
			reject(domain.ReasonSatelliteBusy, "every possible satellite is busy with higher-priority imaging at those times")
		case !sawDownlink:
			reject(domain.ReasonNoDownlink, "no ground contact after imaging and before the deadline to send the image down")
		default:
			reject(domain.ReasonStationBusy, "the only usable ground contacts are taken by other satellites")
		}
	}
	sort.Slice(plan.Scheduled, func(i, j int) bool { return plan.Scheduled[i].ImagingStart.Before(plan.Scheduled[j].ImagingStart) })
	return plan
}

// imagingSlot centres the imaging on the best (lowest off-nadir) moment,
// shifted to stay inside the access window.
func imagingSlot(a domain.AccessWindow, d time.Duration) slot {
	start := a.BestTime.Add(-d / 2)
	if start.Before(a.Start) {
		start = a.Start
	}
	end := start.Add(d)
	if end.After(a.End) {
		end = a.End
		start = end.Add(-d)
		if start.Before(a.Start) {
			start = a.Start
		}
	}
	return slot{start, end}
}
