package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/neko-codess/satellite-pass-planner/services/api/internal/domain"
)

// MaxWindow is the longest planning window the public demo accepts.
const MaxWindow = 7 * 24 * time.Hour

// Compute runs orbit computations for the whole catalogue, through the
// OrbitClient, with a short-lived cache.
//
// Caching is safe because orbit results are deterministic: the same
// TLEs, stations, window and parameters always give the same answer.
type Compute struct {
	Repo  Repository
	Orbit OrbitClient
	Cache *TTLCache
}

func CheckWindow(w domain.Window) error {
	if !w.End.After(w.Start) {
		return fmt.Errorf("%w: end must be after start", ErrInvalid)
	}
	if w.End.Sub(w.Start) > MaxWindow {
		return fmt.Errorf("%w: window is at most 7 days", ErrLimit)
	}
	return nil
}

func (c *Compute) Tracks(ctx context.Context, w domain.Window, step time.Duration) ([]domain.Track, error) {
	if err := CheckWindow(w); err != nil {
		return nil, err
	}
	if step < 10*time.Second || step > time.Hour {
		return nil, fmt.Errorf("%w: step must be between 10 s and 1 h", ErrInvalid)
	}
	if w.End.Sub(w.Start)/step > 5000 {
		return nil, fmt.Errorf("%w: too many track points; use a larger step", ErrLimit)
	}
	sats, err := c.Repo.ListSatellites(ctx)
	if err != nil || len(sats) == 0 {
		return nil, err
	}
	return cached(c.Cache, key("tracks", sats, w, step), func() ([]domain.Track, error) {
		return c.Orbit.Tracks(ctx, sats, w, step)
	})
}

// Passes computes passes for every satellite over every station. Each
// station has its own minimum elevation; the request's minElevationDeg
// can only raise it. Stations sharing the same effective minimum go in
// one orbit call; different groups run concurrently.
func (c *Compute) Passes(ctx context.Context, w domain.Window, minElevationDeg float64) ([]domain.Pass, error) {
	if err := CheckWindow(w); err != nil {
		return nil, err
	}
	if minElevationDeg < 0 || minElevationDeg > 89 {
		return nil, fmt.Errorf("%w: minElevation must be between 0 and 89", ErrInvalid)
	}
	sats, err := c.Repo.ListSatellites(ctx)
	if err != nil {
		return nil, err
	}
	stations, err := c.Repo.ListStations(ctx)
	if err != nil || len(sats) == 0 || len(stations) == 0 {
		return nil, err
	}
	return cached(c.Cache, key("passes", sats, stations, w, minElevationDeg), func() ([]domain.Pass, error) {
		groups := map[float64][]domain.Station{}
		for _, s := range stations {
			eff := math.Max(s.MinElevationDeg, minElevationDeg)
			groups[eff] = append(groups[eff], s)
		}
		g, gctx := errgroup.WithContext(ctx)
		results := make([][]domain.Pass, len(groups))
		i := 0
		for minEl, st := range groups {
			// Copy the counter: `i` lives OUTSIDE the loop, so every
			// goroutine would otherwise share (and race on) the same
			// variable. Go 1.22's per-iteration variables only cover minEl
			// and st here. The race detector caught this one.
			slotIdx := i
			g.Go(func() error {
				p, err := c.Orbit.Passes(gctx, sats, st, w, minEl)
				results[slotIdx] = p
				return err
			})
			i++
		}
		if err := g.Wait(); err != nil {
			return nil, err
		}
		var all []domain.Pass
		for _, r := range results {
			all = append(all, r...)
		}
		sort.Slice(all, func(i, j int) bool { return all[i].AOS.Before(all[j].AOS) })
		return all, nil
	})
}

func (c *Compute) Access(ctx context.Context, w domain.Window, minOff, maxOff float64) ([]domain.AccessWindow, error) {
	if err := CheckWindow(w); err != nil {
		return nil, err
	}
	if minOff < 0 || maxOff <= minOff || maxOff > 70 {
		return nil, fmt.Errorf("%w: off-nadir range must satisfy 0 <= min < max <= 70", ErrInvalid)
	}
	sats, err := c.Repo.ListSatellites(ctx)
	if err != nil {
		return nil, err
	}
	targets, err := c.Repo.ListTargets(ctx)
	if err != nil || len(sats) == 0 || len(targets) == 0 {
		return nil, err
	}
	return cached(c.Cache, key("access", sats, targets, w, minOff, maxOff), func() ([]domain.AccessWindow, error) {
		return c.Orbit.Access(ctx, sats, targets, w, minOff, maxOff)
	})
}

// --- cache -------------------------------------------------------------------

// TTLCache is a tiny in-memory cache with expiry. Enough for one
// instance; several instances would each keep their own copy (a shared
// cache such as Redis would fix that, at the cost of more infrastructure).
type TTLCache struct {
	TTL time.Duration
	Now func() time.Time

	mu      sync.Mutex
	entries map[string]cacheEntry
}

type cacheEntry struct {
	value   any
	expires time.Time
}

func NewTTLCache(ttl time.Duration) *TTLCache {
	return &TTLCache{TTL: ttl, Now: time.Now, entries: map[string]cacheEntry{}}
}

func (c *TTLCache) get(k string) (any, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[k]
	if !ok || c.Now().After(e.expires) {
		delete(c.entries, k)
		return nil, false
	}
	return e.value, true
}

func (c *TTLCache) put(k string, v any) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.Now()
	for key, e := range c.entries { // drop expired entries so memory stays bounded
		if now.After(e.expires) {
			delete(c.entries, key)
		}
	}
	c.entries[k] = cacheEntry{value: v, expires: now.Add(c.TTL)}
}

func cached[T any](c *TTLCache, k string, compute func() ([]T, error)) ([]T, error) {
	if v, ok := c.get(k); ok {
		return v.([]T), nil
	}
	v, err := compute()
	if err != nil {
		return nil, err
	}
	c.put(k, v)
	return v, nil
}

// key hashes every input that affects the result.
func key(parts ...any) string {
	b, _ := json.Marshal(parts)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
