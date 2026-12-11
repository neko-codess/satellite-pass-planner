package grpcserver

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/timestamppb"

	orbitv1 "github.com/neko-codess/satellite-pass-planner/gen/go/orbit/v1"
	"github.com/neko-codess/satellite-pass-planner/internal/tletext"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/propagation"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/usecase"
)

// Integration test: the real server runs on an in-memory connection
// (bufconn) and is called through the real generated client, so requests
// go through protobuf encoding and the gRPC stack, without a network port.
func newClient(t *testing.T) orbitv1.OrbitServiceClient {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(grpc.UnaryInterceptor(LoggingAndRecovery(slog.New(slog.NewTextHandler(io.Discard, nil)))))
	orbitv1.RegisterOrbitServiceServer(srv, New(usecase.NewOrbit(propagation.SGP4{})))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return orbitv1.NewOrbitServiceClient(conn)
}

func demoTLEs(t *testing.T) []*orbitv1.Tle {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "..", "data", "demo-tles.txt"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := tletext.Parse(string(b))
	if err != nil {
		t.Fatal(err)
	}
	var out []*orbitv1.Tle
	for _, p := range parsed {
		out = append(out, &orbitv1.Tle{Name: p.Name, Line1: p.Line1, Line2: p.Line2})
	}
	return out
}

var start = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

func window(h int) *orbitv1.TimeWindow {
	return &orbitv1.TimeWindow{Start: timestamppb.New(start), End: timestamppb.New(start.Add(time.Duration(h) * time.Hour))}
}

func TestGRPC_EndToEnd(t *testing.T) {
	c := newClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tles := demoTLEs(t)

	tracks, err := c.ComputeTracks(ctx, &orbitv1.ComputeTracksRequest{Tles: tles, Window: window(3), StepSeconds: 60})
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks.GetTracks()) != len(tles) || len(tracks.GetTracks()[0].GetPoints()) != 181 {
		t.Errorf("tracks: got %d tracks, %d points; want %d, 181", len(tracks.GetTracks()), len(tracks.GetTracks()[0].GetPoints()), len(tles))
	}

	passes, err := c.FindPasses(ctx, &orbitv1.FindPassesRequest{
		Tles:            tles,
		Stations:        []*orbitv1.GroundPoint{{Id: "tokyo", LatDeg: 35.68, LonDeg: 139.77}},
		Window:          window(24),
		MinElevationDeg: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(passes.GetPasses()) == 0 {
		t.Error("expected passes over Tokyo in 24 h")
	}
	for _, p := range passes.GetPasses() {
		if !p.GetLos().AsTime().After(p.GetAos().AsTime()) || p.GetMaxElevationDeg() < 10 {
			t.Errorf("bad pass %+v", p)
		}
	}

	access, err := c.FindAccess(ctx, &orbitv1.FindAccessRequest{
		Tles:           tles,
		Targets:        []*orbitv1.GroundPoint{{Id: "mt-fuji", LatDeg: 35.36, LonDeg: 138.73}},
		Window:         window(48),
		MinOffNadirDeg: 15,
		MaxOffNadirDeg: 45,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(access.GetWindows()) == 0 {
		t.Error("expected access windows for Mt Fuji in 48 h")
	}
	for _, a := range access.GetWindows() {
		if a.GetMinOffNadirDeg() < 15-0.01 || a.GetMinOffNadirDeg() > 45+0.01 {
			t.Errorf("min off-nadir %.2f outside [15, 45]", a.GetMinOffNadirDeg())
		}
		if a.GetLookSide() != "left" && a.GetLookSide() != "right" {
			t.Errorf("look side %q", a.GetLookSide())
		}
	}
}

func TestGRPC_InvalidArgument(t *testing.T) {
	c := newClient(t)
	ctx := context.Background()
	tles := demoTLEs(t)
	bad := &orbitv1.Tle{Name: "broken", Line1: "1 nope", Line2: "2 nope"}

	tests := []struct {
		name string
		call func() error
	}{
		{"no TLEs", func() error {
			_, err := c.FindPasses(ctx, &orbitv1.FindPassesRequest{Window: window(1)})
			return err
		}},
		{"missing window", func() error {
			_, err := c.FindPasses(ctx, &orbitv1.FindPassesRequest{Tles: tles})
			return err
		}},
		{"window too long", func() error {
			_, err := c.FindPasses(ctx, &orbitv1.FindPassesRequest{Tles: tles, Window: window(24 * 30)})
			return err
		}},
		{"malformed TLE", func() error {
			_, err := c.FindPasses(ctx, &orbitv1.FindPassesRequest{Tles: []*orbitv1.Tle{bad}, Window: window(1)})
			return err
		}},
		{"bad latitude", func() error {
			_, err := c.FindPasses(ctx, &orbitv1.FindPassesRequest{Tles: tles, Window: window(1),
				Stations: []*orbitv1.GroundPoint{{Id: "x", LatDeg: 120}}})
			return err
		}},
		{"bad off-nadir range", func() error {
			_, err := c.FindAccess(ctx, &orbitv1.FindAccessRequest{Tles: tles, Window: window(1),
				MinOffNadirDeg: 40, MaxOffNadirDeg: 10})
			return err
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if code := status.Code(tc.call()); code != codes.InvalidArgument {
				t.Errorf("code = %s, want InvalidArgument", code)
			}
		})
	}
}

func TestGRPC_ClientDeadline(t *testing.T) {
	// A deadline that is already too short must come back as
	// DeadlineExceeded, not hang or return partial results.
	c := newClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	_, err := c.FindPasses(ctx, &orbitv1.FindPassesRequest{
		Tles:            demoTLEs(t),
		Stations:        []*orbitv1.GroundPoint{{Id: "a"}, {Id: "b", LatDeg: 50}, {Id: "c", LatDeg: -50}},
		Window:          window(24 * 7),
		MinElevationDeg: 10,
	})
	if code := status.Code(err); code != codes.DeadlineExceeded {
		t.Fatalf("code = %s, want DeadlineExceeded", code)
	}
}
