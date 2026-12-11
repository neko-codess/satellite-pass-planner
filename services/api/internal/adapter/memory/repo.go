// Package memory is the default Repository: maps guarded by a RWMutex.
// HTTP handlers run concurrently, so every access takes the lock
// (many readers at once, or one writer). The store is shared by all
// visitors of the demo; "reset" restores the scenario.
package memory

import (
	"context"
	"fmt"
	"sync"

	"github.com/neko-codess/satellite-pass-planner/services/api/internal/domain"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/usecase"
)

type Repo struct {
	mu   sync.RWMutex
	sats map[string]domain.Satellite
	st   map[string]domain.Station
	tg   map[string]domain.Target
	rq   map[string]domain.ImagingRequest
}

var _ usecase.Repository = (*Repo)(nil)

func New() *Repo {
	return &Repo{
		sats: map[string]domain.Satellite{},
		st:   map[string]domain.Station{},
		tg:   map[string]domain.Target{},
		rq:   map[string]domain.ImagingRequest{},
	}
}

// The helpers take a function that returns the map, and call it only
// while holding the lock: Replace swaps the map fields, so even reading
// the field r.sats outside the lock would be a data race.
func list[T any](r *Repo, get func() map[string]T) []T {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m := get()
	out := make([]T, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func put[T any](r *Repo, get func() map[string]T, id string, v T) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	get()[id] = v
	return nil
}

func del[T any](r *Repo, get func() map[string]T, kind, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := get()
	if _, ok := m[id]; !ok {
		return fmt.Errorf("%w: %s %q", usecase.ErrNotFound, kind, id)
	}
	delete(m, id)
	return nil
}

func (r *Repo) ListSatellites(context.Context) ([]domain.Satellite, error) {
	return list(r, r.satsMap), nil
}
func (r *Repo) PutSatellite(_ context.Context, s domain.Satellite) error {
	return put(r, r.satsMap, s.ID, s)
}
func (r *Repo) DeleteSatellite(_ context.Context, id string) error {
	return del(r, r.satsMap, "satellite", id)
}

func (r *Repo) ListStations(context.Context) ([]domain.Station, error) { return list(r, r.stMap), nil }
func (r *Repo) PutStation(_ context.Context, s domain.Station) error   { return put(r, r.stMap, s.ID, s) }
func (r *Repo) DeleteStation(_ context.Context, id string) error {
	return del(r, r.stMap, "station", id)
}

func (r *Repo) ListTargets(context.Context) ([]domain.Target, error) { return list(r, r.tgMap), nil }
func (r *Repo) PutTarget(_ context.Context, t domain.Target) error   { return put(r, r.tgMap, t.ID, t) }
func (r *Repo) DeleteTarget(_ context.Context, id string) error {
	if err := del(r, r.tgMap, "target", id); err != nil {
		return err
	}
	// Requests for a deleted target are removed too.
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, q := range r.rq {
		if q.TargetID == id {
			delete(r.rq, k)
		}
	}
	return nil
}

func (r *Repo) ListRequests(context.Context) ([]domain.ImagingRequest, error) {
	return list(r, r.rqMap), nil
}
func (r *Repo) PutRequest(_ context.Context, q domain.ImagingRequest) error {
	return put(r, r.rqMap, q.ID, q)
}
func (r *Repo) DeleteRequest(_ context.Context, id string) error {
	return del(r, r.rqMap, "request", id)
}

func (r *Repo) Replace(_ context.Context, sats []domain.Satellite, st []domain.Station, tg []domain.Target, rq []domain.ImagingRequest) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sats, r.st, r.tg, r.rq = map[string]domain.Satellite{}, map[string]domain.Station{}, map[string]domain.Target{}, map[string]domain.ImagingRequest{}
	for _, s := range sats {
		r.sats[s.ID] = s
	}
	for _, s := range st {
		r.st[s.ID] = s
	}
	for _, t := range tg {
		r.tg[t.ID] = t
	}
	for _, q := range rq {
		r.rq[q.ID] = q
	}
	return nil
}

func (r *Repo) satsMap() map[string]domain.Satellite    { return r.sats }
func (r *Repo) stMap() map[string]domain.Station        { return r.st }
func (r *Repo) tgMap() map[string]domain.Target         { return r.tg }
func (r *Repo) rqMap() map[string]domain.ImagingRequest { return r.rq }
