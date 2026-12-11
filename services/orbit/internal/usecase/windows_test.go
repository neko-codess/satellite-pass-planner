package usecase

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/domain"
)

var t0 = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

func at(sec float64) time.Time { return t0.Add(time.Duration(sec * float64(time.Second))) }

// trueBetween builds a predicate that is true inside the given
// [start, end) second ranges. It lets us test the window finder against
// exactly known answers, no orbit maths involved.
func trueBetween(ranges ...[2]float64) Predicate {
	return func(t time.Time) (bool, error) {
		s := t.Sub(t0).Seconds()
		for _, r := range ranges {
			if s >= r[0] && s < r[1] {
				return true, nil
			}
		}
		return false, nil
	}
}

func TestFindWindows(t *testing.T) {
	w := domain.TimeWindow{Start: t0, End: at(3600)}
	tests := []struct {
		name string
		pred Predicate
		want []interval
	}{
		{
			name: "never true: no windows",
			pred: trueBetween(),
			want: nil,
		},
		{
			name: "one window in the middle",
			pred: trueBetween([2]float64{1000.4, 1400.7}),
			want: []interval{{Start: at(1000.4), End: at(1400.7)}},
		},
		{
			name: "two windows",
			pred: trueBetween([2]float64{100, 400}, [2]float64{2000, 2500}),
			want: []interval{{Start: at(100), End: at(400)}, {Start: at(2000), End: at(2500)}},
		},
		{
			name: "already true at window start: clipped start",
			pred: trueBetween([2]float64{-100, 250}),
			want: []interval{{Start: at(0), End: at(250), ClippedStart: true}},
		},
		{
			name: "still true at window end: clipped end",
			pred: trueBetween([2]float64{3500, 9999}),
			want: []interval{{Start: at(3500), End: at(3600), ClippedEnd: true}},
		},
		{
			name: "true for the whole window: clipped both sides",
			pred: trueBetween([2]float64{-1, 9999}),
			want: []interval{{Start: at(0), End: at(3600), ClippedStart: true, ClippedEnd: true}},
		},
		{
			name: "shorter than the step but spans a sample: found",
			pred: trueBetween([2]float64{55, 65}), // contains the sample at 60 s
			want: []interval{{Start: at(55), End: at(65)}},
		},
		{
			name: "shorter than the step and between samples: missed (known limit)",
			pred: trueBetween([2]float64{35, 50}), // samples at 30 and 60 are both false
			want: nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := findWindows(context.Background(), w, 30*time.Second, time.Second, tc.pred)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %d windows %+v, want %d", len(got), got, len(tc.want))
			}
			for i := range got {
				g, wnt := got[i], tc.want[i]
				// Bisection is accurate to the precision (1 s), and always
				// errs on the inside: never earlier start, never later end.
				if d := g.Start.Sub(wnt.Start); d < 0 || d > time.Second {
					t.Errorf("window %d start off by %s (want 0..1 s later)", i, d)
				}
				if d := wnt.End.Sub(g.End); d < 0 || d > time.Second {
					t.Errorf("window %d end off by %s (want 0..1 s earlier)", i, d)
				}
				if g.ClippedStart != wnt.ClippedStart || g.ClippedEnd != wnt.ClippedEnd {
					t.Errorf("window %d clipped = (%v, %v), want (%v, %v)",
						i, g.ClippedStart, g.ClippedEnd, wnt.ClippedStart, wnt.ClippedEnd)
				}
			}
		})
	}
}

func TestFindWindows_StopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := domain.TimeWindow{Start: t0, End: at(86400)}
	_, err := findWindows(ctx, w, time.Second, time.Second, trueBetween())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestFindWindows_PassesErrorsThrough(t *testing.T) {
	boom := errors.New("boom")
	w := domain.TimeWindow{Start: t0, End: at(600)}
	_, err := findWindows(context.Background(), w, 30*time.Second, time.Second,
		func(time.Time) (bool, error) { return false, boom })
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
}

func TestBisect_Rounds(t *testing.T) {
	// Count how many times the predicate is called: from a 30 s gap to
	// under 1 s should take 5 halvings (plus one call for the start point).
	calls := 0
	pred := func(t time.Time) (bool, error) {
		calls++
		return t.Sub(t0) >= 17*time.Second, nil
	}
	got, err := bisect(t0, at(30), time.Second, pred)
	if err != nil {
		t.Fatal(err)
	}
	// Rising edge: the result must be inside (>= 17 s) and within 1 s.
	if d := got.Sub(at(17)); d < 0 || d > time.Second {
		t.Errorf("edge at %s, want 17..18 s", got.Sub(t0))
	}
	if calls != 6 {
		t.Errorf("predicate called %d times, want 6 (1 + 5 halvings)", calls)
	}
}

func TestMaximize(t *testing.T) {
	tests := []struct {
		name  string
		peak  float64 // seconds
		a, b  float64
		wantT float64
	}{
		{"peak in the middle", 300.3, 0, 600, 300.3},
		{"peak near the start", 2, 0, 600, 2},
		{"peak after the end: max at the end", 900, 0, 600, 600},
		{"peak before the start: max at the start", -50, 0, 600, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// A smooth hill like an elevation curve: highest at tc.peak.
			f := func(t time.Time) (float64, error) {
				x := t.Sub(t0).Seconds() - tc.peak
				return 80 * math.Exp(-x*x/(2*120*120)), nil
			}
			gotT, _, err := maximize(at(tc.a), at(tc.b), 5*time.Second, 100*time.Millisecond, f)
			if err != nil {
				t.Fatal(err)
			}
			if d := math.Abs(gotT.Sub(t0).Seconds() - tc.wantT); d > 0.2 {
				t.Errorf("peak at %.2f s, want %.2f s", gotT.Sub(t0).Seconds(), tc.wantT)
			}
		})
	}
}
