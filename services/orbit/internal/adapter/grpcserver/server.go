// Package grpcserver exposes the orbit use cases over gRPC. It only maps
// proto messages to domain types (and back), enforces limits and a
// per-request deadline, and turns errors into gRPC status codes.
package grpcserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	orbitv1 "github.com/neko-codess/satellite-pass-planner/gen/go/orbit/v1"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/domain"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/usecase"
)

// Limits protect the service from requests that would burn CPU for
// minutes. The API service has its own, stricter limits for the browser.
const (
	MaxTLEs        = 100
	MaxGroundPts   = 100
	MaxWindow      = 8 * 24 * time.Hour
	DefaultTimeout = 10 * time.Second
)

// Server implements orbitv1.OrbitServiceServer.
type Server struct {
	orbitv1.UnimplementedOrbitServiceServer
	Orbit   *usecase.Orbit
	Timeout time.Duration // per-request deadline; the client's own deadline wins if earlier
}

func New(o *usecase.Orbit) *Server { return &Server{Orbit: o, Timeout: DefaultTimeout} }

// withDeadline applies the server's own time limit. context.WithTimeout
// keeps whichever deadline is earlier: the client's or ours.
func (s *Server) withDeadline(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, s.Timeout)
}

func (s *Server) ComputeTracks(ctx context.Context, req *orbitv1.ComputeTracksRequest) (*orbitv1.ComputeTracksResponse, error) {
	tles, w, err := commonInput(req.GetTles(), req.GetWindow())
	if err != nil {
		return nil, err
	}
	step := time.Duration(req.GetStepSeconds()) * time.Second
	if step <= 0 {
		step = time.Minute
	}
	ctx, cancel := s.withDeadline(ctx)
	defer cancel()

	tracks, err := s.Orbit.ComputeTracks(ctx, tles, w, step)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &orbitv1.ComputeTracksResponse{Tracks: make([]*orbitv1.Track, len(tracks))}
	for i, tr := range tracks {
		pts := make([]*orbitv1.TrackPoint, len(tr.Points))
		for j, p := range tr.Points {
			pts[j] = &orbitv1.TrackPoint{Time: timestamppb.New(p.Time), LatDeg: p.LatDeg, LonDeg: p.LonDeg, AltKm: p.AltKm}
		}
		out.Tracks[i] = &orbitv1.Track{Satellite: tr.Satellite, Points: pts}
	}
	return out, nil
}

func (s *Server) FindPasses(ctx context.Context, req *orbitv1.FindPassesRequest) (*orbitv1.FindPassesResponse, error) {
	tles, w, err := commonInput(req.GetTles(), req.GetWindow())
	if err != nil {
		return nil, err
	}
	stations, err := groundPoints(req.GetStations())
	if err != nil {
		return nil, err
	}
	if el := req.GetMinElevationDeg(); el < -5 || el > 89 {
		return nil, status.Errorf(codes.InvalidArgument, "min_elevation_deg %g must be between -5 and 89", el)
	}
	ctx, cancel := s.withDeadline(ctx)
	defer cancel()

	passes, err := s.Orbit.FindPasses(ctx, tles, stations, w, req.GetMinElevationDeg())
	if err != nil {
		return nil, toStatus(err)
	}
	out := &orbitv1.FindPassesResponse{Passes: make([]*orbitv1.Pass, len(passes))}
	for i, p := range passes {
		out.Passes[i] = &orbitv1.Pass{
			Satellite:        p.Satellite,
			StationId:        p.StationID,
			Aos:              timestamppb.New(p.AOS),
			Los:              timestamppb.New(p.LOS),
			MaxElevationTime: timestamppb.New(p.MaxElevationTime),
			MaxElevationDeg:  p.MaxElevationDeg,
			ClippedStart:     p.ClippedStart,
			ClippedEnd:       p.ClippedEnd,
		}
	}
	return out, nil
}

func (s *Server) FindAccess(ctx context.Context, req *orbitv1.FindAccessRequest) (*orbitv1.FindAccessResponse, error) {
	tles, w, err := commonInput(req.GetTles(), req.GetWindow())
	if err != nil {
		return nil, err
	}
	targets, err := groundPoints(req.GetTargets())
	if err != nil {
		return nil, err
	}
	ctx, cancel := s.withDeadline(ctx)
	defer cancel()

	wins, err := s.Orbit.FindAccess(ctx, tles, targets, w, req.GetMinOffNadirDeg(), req.GetMaxOffNadirDeg())
	if err != nil {
		return nil, toStatus(err)
	}
	out := &orbitv1.FindAccessResponse{Windows: make([]*orbitv1.AccessWindow, len(wins))}
	for i, a := range wins {
		out.Windows[i] = &orbitv1.AccessWindow{
			Satellite:      a.Satellite,
			TargetId:       a.TargetID,
			Start:          timestamppb.New(a.Start),
			End:            timestamppb.New(a.End),
			MinOffNadirDeg: a.MinOffNadirDeg,
			LookSide:       string(a.LookSide),
			Ascending:      a.Ascending,
			BestTime:       timestamppb.New(a.BestTime),
			ClippedStart:   a.ClippedStart,
			ClippedEnd:     a.ClippedEnd,
		}
	}
	return out, nil
}

// --- mapping and validation -------------------------------------------

func commonInput(pbTLEs []*orbitv1.Tle, pbW *orbitv1.TimeWindow) ([]domain.TLE, domain.TimeWindow, error) {
	if len(pbTLEs) == 0 {
		return nil, domain.TimeWindow{}, status.Error(codes.InvalidArgument, "at least one TLE is required")
	}
	if len(pbTLEs) > MaxTLEs {
		return nil, domain.TimeWindow{}, status.Errorf(codes.InvalidArgument, "%d TLEs is over the limit of %d", len(pbTLEs), MaxTLEs)
	}
	if pbW == nil || pbW.GetStart() == nil || pbW.GetEnd() == nil {
		return nil, domain.TimeWindow{}, status.Error(codes.InvalidArgument, "window with start and end is required")
	}
	w := domain.TimeWindow{Start: pbW.GetStart().AsTime(), End: pbW.GetEnd().AsTime()}
	if d := w.End.Sub(w.Start); d <= 0 || d > MaxWindow {
		return nil, domain.TimeWindow{}, status.Errorf(codes.InvalidArgument, "window must be positive and at most %s", MaxWindow)
	}
	tles := make([]domain.TLE, len(pbTLEs))
	for i, t := range pbTLEs {
		tles[i] = domain.TLE{Name: t.GetName(), Line1: t.GetLine1(), Line2: t.GetLine2()}
	}
	return tles, w, nil
}

func groundPoints(pb []*orbitv1.GroundPoint) ([]domain.GroundPoint, error) {
	if len(pb) > MaxGroundPts {
		return nil, status.Errorf(codes.InvalidArgument, "%d ground points is over the limit of %d", len(pb), MaxGroundPts)
	}
	out := make([]domain.GroundPoint, len(pb))
	for i, g := range pb {
		if g.GetLatDeg() < -90 || g.GetLatDeg() > 90 || g.GetLonDeg() < -180 || g.GetLonDeg() > 180 {
			return nil, status.Errorf(codes.InvalidArgument, "ground point %q has invalid coordinates", g.GetId())
		}
		out[i] = domain.GroundPoint{ID: g.GetId(), LatDeg: g.GetLatDeg(), LonDeg: g.GetLonDeg(), AltM: g.GetAltM()}
	}
	return out, nil
}

// toStatus maps use-case errors to gRPC status codes.
func toStatus(err error) error {
	switch {
	case errors.Is(err, usecase.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "computation took longer than the deadline")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request cancelled")
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

// --- interceptors ---------------------------------------------------------

// LoggingAndRecovery logs every call (method, code, duration) as JSON and
// turns a panic into codes.Internal instead of crashing the process.
func LoggingAndRecovery(log *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, h grpc.UnaryHandler) (resp any, err error) {
		start := time.Now()
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic", "method", info.FullMethod, "panic", fmt.Sprint(r), "stack", string(debug.Stack()))
				err = status.Error(codes.Internal, "internal error")
			}
			log.Info("rpc", "method", info.FullMethod, "code", status.Code(err).String(),
				"duration_ms", time.Since(start).Milliseconds())
		}()
		return h(ctx, req)
	}
}
