// Package usecase holds the API service's logic: the catalogue, the
// orbit computations (with caching) and the planner.
//
// It depends only on domain and on the interfaces below. Concrete
// implementations (memory store, gRPC client, CelesTrak fetcher) live in
// adapter/ and are wired together in cmd/api/main.go. Tests use fakes.
package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/neko-codess/satellite-pass-planner/services/api/internal/domain"
)

// Repository stores the catalogue. The default is in memory; a database
// implementation could replace it without changing this package.
type Repository interface {
	ListSatellites(ctx context.Context) ([]domain.Satellite, error)
	PutSatellite(ctx context.Context, s domain.Satellite) error
	DeleteSatellite(ctx context.Context, id string) error

	ListStations(ctx context.Context) ([]domain.Station, error)
	PutStation(ctx context.Context, s domain.Station) error
	DeleteStation(ctx context.Context, id string) error

	ListTargets(ctx context.Context) ([]domain.Target, error)
	PutTarget(ctx context.Context, t domain.Target) error
	DeleteTarget(ctx context.Context, id string) error

	ListRequests(ctx context.Context) ([]domain.ImagingRequest, error)
	PutRequest(ctx context.Context, r domain.ImagingRequest) error
	DeleteRequest(ctx context.Context, id string) error

	// Replace swaps the whole catalogue at once (used by "reset demo").
	Replace(ctx context.Context, sats []domain.Satellite, st []domain.Station, tg []domain.Target, rq []domain.ImagingRequest) error
}

// OrbitClient computes orbit results. In production it is a gRPC client
// to the orbit service; in tests it is a fake.
type OrbitClient interface {
	Tracks(ctx context.Context, sats []domain.Satellite, w domain.Window, step time.Duration) ([]domain.Track, error)
	Passes(ctx context.Context, sats []domain.Satellite, st []domain.Station, w domain.Window, minElevationDeg float64) ([]domain.Pass, error)
	Access(ctx context.Context, sats []domain.Satellite, tg []domain.Target, w domain.Window, minOffNadirDeg, maxOffNadirDeg float64) ([]domain.AccessWindow, error)
}

// TLESource fetches the latest TLE text for a NORAD catalogue number.
type TLESource interface {
	FetchTLE(ctx context.Context, noradID int) (string, error)
}

// Errors the HTTP layer maps to status codes.
var (
	ErrInvalid  = errors.New("invalid argument") // 400
	ErrNotFound = errors.New("not found")        // 404
	ErrLimit    = errors.New("limit exceeded")   // 400
	ErrUpstream = errors.New("upstream failure") // 502/503
	ErrConflict = errors.New("already exists")   // 409
)
