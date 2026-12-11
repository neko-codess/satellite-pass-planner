package celestrak

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/neko-codess/satellite-pass-planner/data"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/usecase"
)

func TestFetch_CachesThenRefreshes(t *testing.T) {
	var hits atomic.Int64
	iss := strings.Join(strings.Split(data.DemoTLEs, "\n")[:3], "\n")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = fmt.Fprint(w, iss)
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	s := New(true, data.DemoTLEs)
	s.BaseURL, s.Now = srv.URL, func() time.Time { return now }

	for range 3 {
		if _, err := s.FetchTLE(context.Background(), 25544); err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("3 fetches hit CelesTrak %d times, want 1 (cached)", hits.Load())
	}
	now = now.Add(7 * time.Hour)
	if _, err := s.FetchTLE(context.Background(), 25544); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Errorf("after 7 h: %d hits, want 2 (cache expired)", hits.Load())
	}
}

func TestFetch_FallsBackToSnapshot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	s := New(true, data.DemoTLEs)
	s.BaseURL = srv.URL

	text, err := s.FetchTLE(context.Background(), 25544)
	if err != nil || !strings.Contains(text, "25544") {
		t.Fatalf("got %q, %v; want the ISS from the snapshot", text, err)
	}
	if _, err := s.FetchTLE(context.Background(), 11111); !errors.Is(err, usecase.ErrUpstream) {
		t.Errorf("unknown ID while CelesTrak is down: err = %v, want ErrUpstream", err)
	}
}

func TestFetch_Disabled(t *testing.T) {
	s := New(false, data.DemoTLEs)
	if _, err := s.FetchTLE(context.Background(), 25544); err != nil {
		t.Errorf("snapshot satellite: %v", err)
	}
	if _, err := s.FetchTLE(context.Background(), 11111); !errors.Is(err, usecase.ErrInvalid) {
		t.Errorf("unknown ID offline: err = %v, want ErrInvalid", err)
	}
}
