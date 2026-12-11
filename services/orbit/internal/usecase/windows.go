package usecase

import (
	"context"
	"math"
	"time"

	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/domain"
)

// This file holds the two search algorithms shared by passes and access
// windows. They know nothing about satellites: they work on any function
// of time, which makes them easy to test with simple fake functions.
//
//   findWindows: "when is this condition true?"   (step, then bisection)
//   maximize:    "when is this value highest?"   (golden-section search)

// Predicate says whether a condition holds at time t, for example
// "elevation >= 10 degrees".
type Predicate func(t time.Time) (bool, error)

// interval is one stretch of time where a predicate is true.
type interval struct {
	Start, End   time.Time
	ClippedStart bool // condition was already true at the window start
	ClippedEnd   bool // condition was still true at the window end
}

// ctxCheckEvery: how many steps between cancellation checks. Checking is
// cheap, but this keeps it out of the very hottest path.
const ctxCheckEvery = 64

// findWindows finds every interval inside w where inside(t) is true.
//
// Algorithm:
//  1. Sample inside(t) every `step` from w.Start to w.End.
//  2. When two neighbouring samples differ (false->true or true->false),
//     the boundary is somewhere between them.
//  3. Narrow each boundary down with bisection until the gap is at most
//     `precision`.
//
// Why it is safe: if every true-interval lasts longer than `step`, no
// interval can hide between two samples. For LEO passes (minutes long)
// a 30 s step is safe. A pass shorter than the step can be missed; that
// trade-off is documented in DECISIONS.md.
func findWindows(ctx context.Context, w domain.TimeWindow, step, precision time.Duration, inside Predicate) ([]interval, error) {
	if !w.End.After(w.Start) {
		return nil, nil
	}

	prevT := w.Start
	prevIn, err := inside(prevT)
	if err != nil {
		return nil, err
	}

	var out []interval
	var cur *interval
	if prevIn { // already inside when the window opens: clipped start
		cur = &interval{Start: w.Start, ClippedStart: true}
	}

	for i := 1; ; i++ {
		if i%ctxCheckEvery == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err // cancelled or deadline passed: stop now
			}
		}

		t := prevT.Add(step)
		if t.After(w.End) {
			t = w.End // last sample lands exactly on the window end
		}
		in, err := inside(t)
		if err != nil {
			return nil, err
		}

		switch {
		case !prevIn && in: // rising edge: a window starts between prevT and t
			edge, err := bisect(prevT, t, precision, inside)
			if err != nil {
				return nil, err
			}
			cur = &interval{Start: edge}
		case prevIn && !in: // falling edge: the window ends between prevT and t
			edge, err := bisect(prevT, t, precision, inside)
			if err != nil {
				return nil, err
			}
			cur.End = edge
			out = append(out, *cur)
			cur = nil
		}

		if !t.Before(w.End) {
			break
		}
		prevT, prevIn = t, in
	}

	if cur != nil { // still inside when the window closes: clipped end
		cur.End = w.End
		cur.ClippedEnd = true
		out = append(out, *cur)
	}
	return out, nil
}

// bisect finds the moment the predicate changes value between a and b.
// It assumes inside(a) != inside(b). Each round halves the gap, so a 30 s
// gap needs only 5 rounds to get below 1 s (30 -> 15 -> 7.5 -> 3.75 ->
// 1.9 -> 0.94).
//
// It returns the end of the final gap where the predicate is TRUE, so a
// reported window never includes time that is really outside it (error
// at most `precision`, always on the safe side). An earlier version
// returned the midpoint; the gRPC integration test caught it reporting a
// minimum off-nadir of 14.9 deg for a [15, 45] range.
func bisect(a, b time.Time, precision time.Duration, inside Predicate) (time.Time, error) {
	aIn, err := inside(a)
	if err != nil {
		return time.Time{}, err
	}
	for b.Sub(a) > precision {
		mid := a.Add(b.Sub(a) / 2)
		midIn, err := inside(mid)
		if err != nil {
			return time.Time{}, err
		}
		if midIn == aIn {
			a = mid // the change happens in the second half
		} else {
			b = mid // the change happens in the first half
		}
	}
	if aIn {
		return a, nil // falling edge: a is the last moment still inside
	}
	return b, nil // rising edge: b is the first moment inside
}

// ValueFunc is any number that varies with time, e.g. elevation.
type ValueFunc func(t time.Time) (float64, error)

// maximize finds the time in [a, b] where f is highest, and that value.
//
// Step 1, coarse scan: sample every `scan` to find the best sample. This
// protects against functions with more than one bump.
// Step 2, golden-section search in the neighbourhood of the best sample,
// down to `precision`. Golden-section is like bisection, but for the top
// of a hill: compare two inner points, drop the side that cannot contain
// the peak, repeat. The golden ratio lets each round reuse one old point.
func maximize(a, b time.Time, scan, precision time.Duration, f ValueFunc) (time.Time, float64, error) {
	bestT := a
	bestV, err := f(a)
	if err != nil {
		return time.Time{}, 0, err
	}
	for t := a.Add(scan); ; t = t.Add(scan) {
		if t.After(b) {
			t = b
		}
		v, err := f(t)
		if err != nil {
			return time.Time{}, 0, err
		}
		if v > bestV {
			bestT, bestV = t, v
		}
		if !t.Before(b) {
			break
		}
	}

	// Refine in [bestT - scan, bestT + scan], kept inside [a, b].
	lo, hi := bestT.Add(-scan), bestT.Add(scan)
	if lo.Before(a) {
		lo = a
	}
	if hi.After(b) {
		hi = b
	}

	const invPhi = 0.6180339887498949 // 1/golden ratio
	x1 := hi.Add(-time.Duration(invPhi * float64(hi.Sub(lo))))
	x2 := lo.Add(time.Duration(invPhi * float64(hi.Sub(lo))))
	f1, err := f(x1)
	if err != nil {
		return time.Time{}, 0, err
	}
	f2, err := f(x2)
	if err != nil {
		return time.Time{}, 0, err
	}
	for hi.Sub(lo) > precision {
		if f1 < f2 { // peak is right of x1
			lo, x1, f1 = x1, x2, f2
			x2 = lo.Add(time.Duration(invPhi * float64(hi.Sub(lo))))
			if f2, err = f(x2); err != nil {
				return time.Time{}, 0, err
			}
		} else { // peak is left of x2
			hi, x2, f2 = x2, x1, f1
			x1 = hi.Add(-time.Duration(invPhi * float64(hi.Sub(lo))))
			if f1, err = f(x1); err != nil {
				return time.Time{}, 0, err
			}
		}
	}

	t, v := x1, f1
	if f2 > f1 {
		t, v = x2, f2
	}
	if bestV > v { // never return something worse than the scan found
		t, v = bestT, bestV
	}
	return t, v, nil
}

// roundToSecond keeps reported times tidy; internal precision is ~0.5 s.
func roundToSecond(t time.Time) time.Time { return t.Round(time.Second) }

// degrees/radians helpers kept here so geometry.go stays readable.
func deg(rad float64) float64 { return rad * 180 / math.Pi }
func rad(deg float64) float64 { return deg * math.Pi / 180 }
