// Command orbit runs the orbit gRPC service.
//
// Config (environment variables):
//
//	PORT  port to listen on (default 50051). Cloud Run sets this.
package main

import (
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	orbitv1 "github.com/neko-codess/satellite-pass-planner/gen/go/orbit/v1"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/adapter/grpcserver"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/propagation"
	"github.com/neko-codess/satellite-pass-planner/services/orbit/internal/usecase"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	port := os.Getenv("PORT")
	if port == "" {
		port = "50051"
	}
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Error("listen", "err", err)
		os.Exit(1)
	}

	// Wiring: the only place that knows all the concrete types.
	orbit := usecase.NewOrbit(propagation.SGP4{})
	srv := grpc.NewServer(grpc.UnaryInterceptor(grpcserver.LoggingAndRecovery(log)))
	orbitv1.RegisterOrbitServiceServer(srv, grpcserver.New(orbit))

	hs := health.NewServer() // standard gRPC health check, used by probes
	healthpb.RegisterHealthServer(srv, hs)

	// Graceful shutdown: Cloud Run and docker send SIGTERM before stopping.
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		log.Info("shutting down")
		hs.Shutdown()
		srv.GracefulStop()
	}()

	log.Info("orbit service listening", "port", port)
	if err := srv.Serve(lis); err != nil {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
}
