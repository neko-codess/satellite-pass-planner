// Package celestrak fetches TLEs from CelesTrak, caches them for 6 hours,
// and falls back to the embedded snapshot when CelesTrak cannot be
// reached, so the demo never breaks because of an external service.
package celestrak

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/neko-codess/satellite-pass-planner/internal/tletext"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/usecase"
)

const (
	DefaultBaseURL = "https://celestrak.org/NORAD/elements/gp.php"
	cacheTTL       = 6 * time.Hour
	fetchTimeout   = 8 * time.Second
	maxBody        = 64 << 10
)

type Source struct {
	BaseURL  string
	Client   *http.Client
	Enabled  bool           // false: snapshot only (no network)
	Snapshot map[int]string // NORAD ID -> TLE text, from the embedded file
	Now      func() time.Time

	mu    sync.Mutex
	cache map[int]cached
}

type cached struct {
	text    string
	fetched time.Time
}

var _ usecase.TLESource = (*Source)(nil)

// New builds a source with the embedded snapshot as fallback.
func New(enabled bool, snapshotText string) *Source {
	snap := map[int]string{}
	if parsed, err := tletext.Parse(snapshotText); err == nil {
		for _, t := range parsed {
			if id, err := t.NoradID(); err == nil {
				snap[id] = t.Name + "\n" + t.Line1 + "\n" + t.Line2
			}
		}
	}
	return &Source{
		BaseURL: DefaultBaseURL, Client: &http.Client{Timeout: fetchTimeout},
		Enabled: enabled, Snapshot: snap, Now: time.Now, cache: map[int]cached{},
	}
}

func (s *Source) FetchTLE(ctx context.Context, id int) (string, error) {
	s.mu.Lock()
	c, ok := s.cache[id]
	s.mu.Unlock()
	if ok && s.Now().Sub(c.fetched) < cacheTTL {
		return c.text, nil
	}

	if s.Enabled {
		text, err := s.fetch(ctx, id)
		if err == nil {
			s.mu.Lock()
			s.cache[id] = cached{text: text, fetched: s.Now()}
			s.mu.Unlock()
			return text, nil
		}
		// fall through to the snapshot
	}
	if snap, ok := s.Snapshot[id]; ok {
		return snap, nil
	}
	if !s.Enabled {
		return "", fmt.Errorf("%w: NORAD %d is not in the offline snapshot; paste its TLE instead", usecase.ErrInvalid, id)
	}
	return "", fmt.Errorf("%w: could not fetch NORAD %d from CelesTrak", usecase.ErrUpstream, id)
}

func (s *Source) fetch(ctx context.Context, id int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s?CATNR=%d&FORMAT=TLE", s.BaseURL, id), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "satellite-pass-planner (demo)")
	resp, err := s.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("celestrak status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(body))
	if _, err := tletext.Parse(text); err != nil { // e.g. "No GP data found"
		return "", fmt.Errorf("%w: NORAD %d: %s", usecase.ErrInvalid, id, firstLine(text))
	}
	return text, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
