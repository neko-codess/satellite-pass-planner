// Command api runs the REST API and serves the frontend.
//
// Config (environment variables):
//
//	PORT               port to listen on (default 8080). Cloud Run sets this.
//	ORBIT_ADDR         orbit service address (default localhost:50051;
//	                   on Cloud Run: orbit-xxxx.a.run.app:443)
//	ORBIT_TLS          "true" to use TLS for gRPC (Cloud Run), default false
//	CELESTRAK_ENABLED  "true" to fetch TLEs by NORAD ID from CelesTrak
//	                   (falls back to the embedded snapshot), default false
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/neko-codess/satellite-pass-planner/data"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/adapter/celestrak"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/adapter/httpapi"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/adapter/memory"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/adapter/orbitclient"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/usecase"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/web"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	scenario, err := usecase.LoadScenario(data.DemoScenario, data.DemoTLEs)
	if err != nil {
		return err
	}

	orbit, conn, err := orbitclient.Dial(env("ORBIT_ADDR", "localhost:50051"), env("ORBIT_TLS", "false") == "true")
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	// Wiring: the only place that knows every concrete type.
	repo := memory.New()
	catalog := &usecase.Catalog{Repo: repo, TLEs: celestrak.New(env("CELESTRAK_ENABLED", "false") == "true", data.DemoTLEs)}
	if err := catalog.Reset(context.Background(), scenario, time.Now()); err != nil {
		return err
	}
	compute := &usecase.Compute{Repo: repo, Orbit: orbit, Cache: usecase.NewTTLCache(5 * time.Minute)}
	srv := &httpapi.Server{
		Catalog: catalog, Compute: compute, Scenario: scenario,
		Planner: &usecase.Planner{Catalog: catalog, Compute: compute, Now: time.Now},
		Web:     web.FS(), Log: log, Now: time.Now,
	}

	httpSrv := &http.Server{
		Addr:              ":" + env("PORT", "8080"),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	log.Info("api listening", "addr", httpSrv.Addr, "frontend", web.FS() != nil)
	if err := httpSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
