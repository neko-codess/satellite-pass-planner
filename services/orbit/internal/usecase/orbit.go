package usecase

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sort"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/domain"
)

// Orbit is the orbit service's use-case layer: ground tracks, passes and
// imaging access windows for many satellites at once.
type Orbit struct {
	Prop Propagator

	// Workers caps how many satellites are computed at the same time.
	// 0 means runtime.NumCPU(). 1 means strictly sequential (used by the
	// benchmark as the baseline).
	Workers int

	PassStep      time.Duration // coarse step for passes (default 30 s)
	AccessStep    time.Duration // coarse step for access windows (default 10 s)
	Precision     time.Duration // bisection precision for edges (default 1 s)
	PeakScanStep  time.Duration // scan step when looking for max elevation (default 5 s)
	PeakPrecision time.Duration // golden-section precision (default 100 ms)
}

// NewOrbit returns an Orbit with the default settings.
func NewOrbit(p Propagator) *Orbit {
	return &Orbit{
		Prop:          p,
		PassStep:      30 * time.Second,
		AccessStep:    10 * time.Second,
		Precision:     time.Second,
		PeakScanStep:  5 * time.Second,
		PeakPrecision: 100 * time.Millisecond,
	}
}

// ErrInvalidInput marks errors caused by the caller's input (bad TLE,
// bad window). The gRPC adapter maps it to codes.InvalidArgument.
var ErrInvalidInput = errors.New("invalid input")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, fmt.Sprintf(format, args...))
}

func checkWindow(w domain.TimeWindow) error {
	if !w.End.After(w.Start) {
		return invalid("window end %s must be after start %s", w.End.Format(time.RFC3339), w.Start.Format(time.RFC3339))
	}
	return nil
}

// forEachSatellite runs fn for every TLE concurrently and returns all
// results in one flat slice.
//
// The concurrency pattern (errgroup fan-out):
//   - errgroup.WithContext: if any goroutine returns an error, ctx is
//     cancelled so the others stop early (they check ctx.Err() in their
//     loops), and Wait returns that first error.
//   - SetLimit(workers): at most `workers` goroutines run at once. Without
//     it, 1000 satellites would start 1000 goroutines that just fight for
//     the same CPU cores.
//   - results[i]: each goroutine writes ONLY its own slot. Different
//     goroutines never touch the same memory, so no mutex is needed.
//     g.Wait() makes all writes visible to the code after it.
//   - The caller sorts the flat result, because goroutines finish in an
//     unpredictable order.
func forEachSatellite[T any](ctx context.Context, workers int, p Propagator, tles []domain.TLE,
	fn func(ctx context.Context, tle domain.TLE, sat Satellite) ([]T, error)) ([]T, error) {

	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(workers)

	results := make([][]T, len(tles)) // one slot per satellite
	for i, tle := range tles {
		// Since Go 1.22 each iteration has its own i and tle, so the
		// closure below captures the right values.
		g.Go(func() error {
			sat, err := p.Load(tle)
			if err != nil {
				return fmt.Errorf("%w: satellite %q: %v", ErrInvalidInput, tle.Name, err)
			}
			out, err := fn(ctx, tle, sat)
			if err != nil {
				return fmt.Errorf("satellite %q: %w", tle.Name, err)
			}
			results[i] = out
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}

	var flat []T
	for _, r := range results {
		flat = append(flat, r...)
	}
	return flat, nil
}

// FindPasses returns every pass of every satellite over every station,
// sorted by AOS.
func (u *Orbit) FindPasses(ctx context.Context, tles []domain.TLE, stations []domain.GroundPoint,
	w domain.TimeWindow, minElevationDeg float64) ([]domain.Pass, error) {

	if err := checkWindow(w); err != nil {
		return nil, err
	}
	passes, err := forEachSatellite(ctx, u.Workers, u.Prop, tles,
		func(ctx context.Context, tle domain.TLE, sat Satellite) ([]domain.Pass, error) {
			var out []domain.Pass
			for _, st := range stations {
				p, err := u.passesForStation(ctx, tle.Name, sat, st, w, minElevationDeg)
				if err != nil {
					return nil, fmt.Errorf("station %q: %w", st.ID, err)
				}
				out = append(out, p...)
			}
			return out, nil
		})
	if err != nil {
		return nil, err
	}
	sort.Slice(passes, func(i, j int) bool {
		if !passes[i].AOS.Equal(passes[j].AOS) {
			return passes[i].AOS.Before(passes[j].AOS)
		}
		return passes[i].Satellite+passes[i].StationID < passes[j].Satellite+passes[j].StationID
	})
	return passes, nil
}

// passesForStation is the pass finder for one satellite and one station.
//
//  1. findWindows steps through the window every PassStep (30 s) and
//     finds where elevation crosses the minimum, refined by bisection to
//     ~1 s. Passes already in progress at the edges are flagged clipped.
//  2. maximize finds the highest elevation inside each pass.
func (u *Orbit) passesForStation(ctx context.Context, satName string, sat Satellite,
	st domain.GroundPoint, w domain.TimeWindow, minEl float64) ([]domain.Pass, error) {

	elevation := func(t time.Time) (float64, error) {
		la, err := sat.LookAngles(t, st)
		return la.ElevationDeg, err
	}
	above := func(t time.Time) (bool, error) {
		e, err := elevation(t)
		return e >= minEl, err
	}

	windows, err := findWindows(ctx, w, u.PassStep, u.Precision, above)
	if err != nil {
		return nil, err
	}

	out := make([]domain.Pass, 0, len(windows))
	for _, iv := range windows {
		tMax, eMax, err := maximize(iv.Start, iv.End, u.PeakScanStep, u.PeakPrecision, elevation)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.Pass{
			Satellite:        satName,
			StationID:        st.ID,
			AOS:              roundToSecond(iv.Start),
			LOS:              roundToSecond(iv.End),
			MaxElevationTime: roundToSecond(tMax),
			MaxElevationDeg:  eMax,
			ClippedStart:     iv.ClippedStart,
			ClippedEnd:       iv.ClippedEnd,
		})
	}
	return out, nil
}

// FindAccess returns every imaging access window of every satellite over
// every target, sorted by start time.
func (u *Orbit) FindAccess(ctx context.Context, tles []domain.TLE, targets []domain.GroundPoint,
	w domain.TimeWindow, minOffNadirDeg, maxOffNadirDeg float64) ([]domain.AccessWindow, error) {

	if err := checkWindow(w); err != nil {
		return nil, err
	}
	if minOffNadirDeg < 0 || maxOffNadirDeg <= minOffNadirDeg || maxOffNadirDeg > 90 {
		return nil, invalid("off-nadir range [%g, %g] must satisfy 0 <= min < max <= 90", minOffNadirDeg, maxOffNadirDeg)
	}
	wins, err := forEachSatellite(ctx, u.Workers, u.Prop, tles,
		func(ctx context.Context, tle domain.TLE, sat Satellite) ([]domain.AccessWindow, error) {
			var out []domain.AccessWindow
			for _, tg := range targets {
				a, err := u.accessForTarget(ctx, tle.Name, sat, tg, w, minOffNadirDeg, maxOffNadirDeg)
				if err != nil {
					return nil, fmt.Errorf("target %q: %w", tg.ID, err)
				}
				out = append(out, a...)
			}
			return out, nil
		})
	if err != nil {
		return nil, err
	}
	sort.Slice(wins, func(i, j int) bool {
		if !wins[i].Start.Equal(wins[j].Start) {
			return wins[i].Start.Before(wins[j].Start)
		}
		return wins[i].Satellite+wins[i].TargetID < wins[j].Satellite+wins[j].TargetID
	})
	return wins, nil
}

// accessForTarget finds imaging windows: target above the horizon and the
// off-nadir angle inside [minOff, maxOff]. Same step-and-bisect approach
// as passes, with a finer step (10 s) because off-nadir changes quickly
// and windows near the edge of the range can be short.
func (u *Orbit) accessForTarget(ctx context.Context, satName string, sat Satellite,
	tg domain.GroundPoint, w domain.TimeWindow, minOff, maxOff float64) ([]domain.AccessWindow, error) {

	tgtPos, tgtUp := groundToECEF(tg)
	geom := func(t time.Time) (imagingGeometry, error) {
		pos, vel, err := sat.ECEF(t)
		if err != nil {
			return imagingGeometry{}, err
		}
		return geometry(pos, vel, tgtPos, tgtUp), nil
	}
	inside := func(t time.Time) (bool, error) {
		g, err := geom(t)
		return g.ElevationDeg > 0 && g.OffNadirDeg >= minOff && g.OffNadirDeg <= maxOff, err
	}
	// maximize finds the highest value, so negate to find the smallest angle.
	negOffNadir := func(t time.Time) (float64, error) {
		g, err := geom(t)
		return -g.OffNadirDeg, err
	}

	windows, err := findWindows(ctx, w, u.AccessStep, u.Precision, inside)
	if err != nil {
		return nil, err
	}
	out := make([]domain.AccessWindow, 0, len(windows))
	for _, iv := range windows {
		tBest, negOff, err := maximize(iv.Start, iv.End, u.PeakScanStep, u.PeakPrecision, negOffNadir)
		if err != nil {
			return nil, err
		}
		g, err := geom(tBest)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.AccessWindow{
			Satellite:      satName,
			TargetID:       tg.ID,
			Start:          roundToSecond(iv.Start),
			End:            roundToSecond(iv.End),
			MinOffNadirDeg: -negOff,
			BestTime:       roundToSecond(tBest),
			LookSide:       g.Side,
			Ascending:      g.Ascending,
			ClippedStart:   iv.ClippedStart,
			ClippedEnd:     iv.ClippedEnd,
		})
	}
	return out, nil
}

// MaxTrackPoints protects the service from huge track requests.
const MaxTrackPoints = 20000

// ComputeTracks samples each satellite's sub-satellite point every step.
func (u *Orbit) ComputeTracks(ctx context.Context, tles []domain.TLE, w domain.TimeWindow, step time.Duration) ([]domain.Track, error) {
	if err := checkWindow(w); err != nil {
		return nil, err
	}
	if step < time.Second {
		return nil, invalid("step must be at least 1 s, got %s", step)
	}
	if n := int(w.End.Sub(w.Start)/step) + 1; n > MaxTrackPoints {
		return nil, invalid("%d points per satellite is over the limit of %d; use a larger step", n, MaxTrackPoints)
	}
	return forEachSatellite(ctx, u.Workers, u.Prop, tles,
		func(ctx context.Context, tle domain.TLE, sat Satellite) ([]domain.Track, error) {
			tr := domain.Track{Satellite: tle.Name}
			for i, t := 0, w.Start; !t.After(w.End); i, t = i+1, t.Add(step) {
				if i%ctxCheckEvery == 0 {
					if err := ctx.Err(); err != nil {
						return nil, err
					}
				}
				g, err := sat.SubPoint(t)
				if err != nil {
					return nil, err
				}
				tr.Points = append(tr.Points, domain.TrackPoint{Time: t, Geodetic: g})
			}
			return []domain.Track{tr}, nil
		})
}
