// Package orbitclient implements usecase.OrbitClient with the generated
// gRPC client for the orbit service.
package orbitclient

import (
	"context"
	"crypto/tls"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	orbitv1 "github.com/neko-codess/satellite-pass-planner/gen/go/orbit/v1"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/domain"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/usecase"
)

// CallTimeout is the API side's deadline for one orbit call. The orbit
// server has its own 10 s limit; whichever is earlier wins.
const CallTimeout = 15 * time.Second

type Client struct {
	rpc orbitv1.OrbitServiceClient
}

var _ usecase.OrbitClient = (*Client)(nil)

// Dial connects to the orbit service. useTLS is true on Cloud Run, where
// gRPC is reached over TLS on port 443; false for local plaintext.
func Dial(addr string, useTLS bool) (*Client, *grpc.ClientConn, error) {
	creds := insecure.NewCredentials()
	if useTLS {
		creds = credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, nil, err
	}
	return New(conn), conn, nil
}

func New(cc grpc.ClientConnInterface) *Client { return &Client{rpc: orbitv1.NewOrbitServiceClient(cc)} }

// The satellite ID (NORAD number) is sent as the TLE name, so results
// map back to catalogue entries without ambiguity.
func tles(sats []domain.Satellite) []*orbitv1.Tle {
	out := make([]*orbitv1.Tle, len(sats))
	for i, s := range sats {
		out[i] = &orbitv1.Tle{Name: s.ID, Line1: s.Line1, Line2: s.Line2}
	}
	return out
}

func window(w domain.Window) *orbitv1.TimeWindow {
	return &orbitv1.TimeWindow{Start: timestamppb.New(w.Start), End: timestamppb.New(w.End)}
}

// mapErr turns gRPC status codes into the use-case errors the HTTP layer
// understands.
func mapErr(err error) error {
	switch status.Code(err) {
	case codes.InvalidArgument:
		return fmt.Errorf("%w: %s", usecase.ErrInvalid, status.Convert(err).Message())
	case codes.DeadlineExceeded:
		return fmt.Errorf("%w: orbit computation timed out", usecase.ErrUpstream)
	default:
		return fmt.Errorf("%w: orbit service: %s", usecase.ErrUpstream, status.Convert(err).Message())
	}
}

func (c *Client) Tracks(ctx context.Context, sats []domain.Satellite, w domain.Window, step time.Duration) ([]domain.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	resp, err := c.rpc.ComputeTracks(ctx, &orbitv1.ComputeTracksRequest{Tles: tles(sats), Window: window(w), StepSeconds: int32(step / time.Second)})
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Track, len(resp.GetTracks()))
	for i, tr := range resp.GetTracks() {
		pts := make([]domain.TrackPoint, len(tr.GetPoints()))
		for j, p := range tr.GetPoints() {
			pts[j] = domain.TrackPoint{Time: p.GetTime().AsTime(), LatDeg: p.GetLatDeg(), LonDeg: p.GetLonDeg(), AltKm: p.GetAltKm()}
		}
		out[i] = domain.Track{SatelliteID: tr.GetSatellite(), Points: pts}
	}
	return out, nil
}

func (c *Client) Passes(ctx context.Context, sats []domain.Satellite, st []domain.Station, w domain.Window, minEl float64) ([]domain.Pass, error) {
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	pts := make([]*orbitv1.GroundPoint, len(st))
	for i, s := range st {
		pts[i] = &orbitv1.GroundPoint{Id: s.ID, LatDeg: s.LatDeg, LonDeg: s.LonDeg, AltM: s.AltM}
	}
	resp, err := c.rpc.FindPasses(ctx, &orbitv1.FindPassesRequest{Tles: tles(sats), Stations: pts, Window: window(w), MinElevationDeg: minEl})
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Pass, len(resp.GetPasses()))
	for i, p := range resp.GetPasses() {
		out[i] = domain.Pass{
			SatelliteID: p.GetSatellite(), StationID: p.GetStationId(),
			AOS: p.GetAos().AsTime(), LOS: p.GetLos().AsTime(),
			MaxElevationTime: p.GetMaxElevationTime().AsTime(), MaxElevationDeg: p.GetMaxElevationDeg(),
			ClippedStart: p.GetClippedStart(), ClippedEnd: p.GetClippedEnd(),
		}
	}
	return out, nil
}

func (c *Client) Access(ctx context.Context, sats []domain.Satellite, tg []domain.Target, w domain.Window, minOff, maxOff float64) ([]domain.AccessWindow, error) {
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	pts := make([]*orbitv1.GroundPoint, len(tg))
	for i, t := range tg {
		pts[i] = &orbitv1.GroundPoint{Id: t.ID, LatDeg: t.LatDeg, LonDeg: t.LonDeg}
	}
	resp, err := c.rpc.FindAccess(ctx, &orbitv1.FindAccessRequest{Tles: tles(sats), Targets: pts, Window: window(w), MinOffNadirDeg: minOff, MaxOffNadirDeg: maxOff})
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.AccessWindow, len(resp.GetWindows()))
	for i, a := range resp.GetWindows() {
		out[i] = domain.AccessWindow{
			SatelliteID: a.GetSatellite(), TargetID: a.GetTargetId(),
			Start: a.GetStart().AsTime(), End: a.GetEnd().AsTime(), BestTime: a.GetBestTime().AsTime(),
			MinOffNadirDeg: a.GetMinOffNadirDeg(), LookSide: a.GetLookSide(), Ascending: a.GetAscending(),
			ClippedStart: a.GetClippedStart(), ClippedEnd: a.GetClippedEnd(),
		}
	}
	return out, nil
}
