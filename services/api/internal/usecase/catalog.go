package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/neko-codess/satellite-pass-planner/internal/tletext"
	"github.com/neko-codess/satellite-pass-planner/services/api/internal/domain"
)

// Limits for the shared public demo (SPEC 5.2).
const (
	MaxSatellites = 20
	MaxStations   = 20
	MaxTargets    = 20
	MaxRequests   = 50
)

// Catalog manages satellites, stations, targets and imaging requests.
type Catalog struct {
	Repo Repository
	TLEs TLESource // may be nil: adding by NORAD ID is then disabled
}

// --- satellites ------------------------------------------------------------

func (c *Catalog) Satellites(ctx context.Context) ([]domain.Satellite, error) {
	s, err := c.Repo.ListSatellites(ctx)
	sort.Slice(s, func(i, j int) bool { return s[i].Name < s[j].Name })
	return s, err
}

// AddSatelliteTLE adds (or updates) a satellite from pasted TLE text.
func (c *Catalog) AddSatelliteTLE(ctx context.Context, text string) (domain.Satellite, error) {
	parsed, err := tletext.Parse(text)
	if err != nil {
		return domain.Satellite{}, fmt.Errorf("%w: TLE: %v", ErrInvalid, err)
	}
	if len(parsed) != 1 {
		return domain.Satellite{}, fmt.Errorf("%w: paste exactly one TLE, got %d", ErrInvalid, len(parsed))
	}
	sat, err := satelliteFromTLE(parsed[0])
	if err != nil {
		return domain.Satellite{}, err
	}
	return sat, c.putSatellite(ctx, sat)
}

// AddSatelliteNorad fetches the TLE for a NORAD ID and adds the satellite.
func (c *Catalog) AddSatelliteNorad(ctx context.Context, noradID int) (domain.Satellite, error) {
	if noradID <= 0 || noradID > 999999 {
		return domain.Satellite{}, fmt.Errorf("%w: NORAD ID must be a positive number", ErrInvalid)
	}
	if c.TLEs == nil {
		return domain.Satellite{}, fmt.Errorf("%w: adding by NORAD ID is disabled; paste the TLE instead", ErrInvalid)
	}
	text, err := c.TLEs.FetchTLE(ctx, noradID)
	if err != nil {
		return domain.Satellite{}, err
	}
	return c.AddSatelliteTLE(ctx, text)
}

func (c *Catalog) putSatellite(ctx context.Context, sat domain.Satellite) error {
	existing, err := c.Repo.ListSatellites(ctx)
	if err != nil {
		return err
	}
	isUpdate := false
	for _, s := range existing {
		if s.ID == sat.ID {
			isUpdate = true
		}
	}
	if !isUpdate && len(existing) >= MaxSatellites {
		return fmt.Errorf("%w: at most %d satellites", ErrLimit, MaxSatellites)
	}
	return c.Repo.PutSatellite(ctx, sat)
}

func (c *Catalog) DeleteSatellite(ctx context.Context, id string) error {
	return c.Repo.DeleteSatellite(ctx, id)
}

func satelliteFromTLE(t tletext.TLE) (domain.Satellite, error) {
	id, err := t.NoradID()
	if err != nil {
		return domain.Satellite{}, fmt.Errorf("%w: NORAD ID: %v", ErrInvalid, err)
	}
	epoch, err := t.Epoch()
	if err != nil {
		return domain.Satellite{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return domain.Satellite{
		ID: strconv.Itoa(id), Name: t.Name, NoradID: id,
		Line1: t.Line1, Line2: t.Line2, Epoch: epoch,
	}, nil
}

// --- stations --------------------------------------------------------------

func (c *Catalog) Stations(ctx context.Context) ([]domain.Station, error) {
	s, err := c.Repo.ListStations(ctx)
	sort.Slice(s, func(i, j int) bool { return s[i].Name < s[j].Name })
	return s, err
}

func (c *Catalog) AddStation(ctx context.Context, s domain.Station) (domain.Station, error) {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" || len(s.Name) > 60 {
		return s, fmt.Errorf("%w: name is required (max 60 characters)", ErrInvalid)
	}
	if err := checkLatLon(s.LatDeg, s.LonDeg); err != nil {
		return s, err
	}
	if s.MinElevationDeg < 0 || s.MinElevationDeg > 60 {
		return s, fmt.Errorf("%w: minimum elevation must be between 0 and 60 degrees", ErrInvalid)
	}
	if s.AltM < -500 || s.AltM > 9000 {
		return s, fmt.Errorf("%w: altitude must be between -500 and 9000 m", ErrInvalid)
	}
	all, err := c.Repo.ListStations(ctx)
	if err != nil {
		return s, err
	}
	if len(all) >= MaxStations {
		return s, fmt.Errorf("%w: at most %d stations", ErrLimit, MaxStations)
	}
	s.ID = uniqueID(slug(s.Name), func(id string) bool {
		for _, x := range all {
			if x.ID == id {
				return true
			}
		}
		return false
	})
	return s, c.Repo.PutStation(ctx, s)
}

func (c *Catalog) DeleteStation(ctx context.Context, id string) error {
	return c.Repo.DeleteStation(ctx, id)
}

// --- targets ---------------------------------------------------------------

func (c *Catalog) Targets(ctx context.Context) ([]domain.Target, error) {
	t, err := c.Repo.ListTargets(ctx)
	sort.Slice(t, func(i, j int) bool { return t[i].Name < t[j].Name })
	return t, err
}

func (c *Catalog) AddTarget(ctx context.Context, t domain.Target) (domain.Target, error) {
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" || len(t.Name) > 60 {
		return t, fmt.Errorf("%w: name is required (max 60 characters)", ErrInvalid)
	}
	if err := checkLatLon(t.LatDeg, t.LonDeg); err != nil {
		return t, err
	}
	all, err := c.Repo.ListTargets(ctx)
	if err != nil {
		return t, err
	}
	if len(all) >= MaxTargets {
		return t, fmt.Errorf("%w: at most %d targets", ErrLimit, MaxTargets)
	}
	t.ID = uniqueID(slug(t.Name), func(id string) bool {
		for _, x := range all {
			if x.ID == id {
				return true
			}
		}
		return false
	})
	return t, c.Repo.PutTarget(ctx, t)
}

func (c *Catalog) DeleteTarget(ctx context.Context, id string) error {
	return c.Repo.DeleteTarget(ctx, id)
}

// --- imaging requests ------------------------------------------------------

func (c *Catalog) Requests(ctx context.Context) ([]domain.ImagingRequest, error) {
	r, err := c.Repo.ListRequests(ctx)
	sort.Slice(r, func(i, j int) bool { return r[i].ID < r[j].ID })
	return r, err
}

func (c *Catalog) AddRequest(ctx context.Context, r domain.ImagingRequest) (domain.ImagingRequest, error) {
	if r.Priority < 1 || r.Priority > 5 {
		return r, fmt.Errorf("%w: priority must be 1 (highest) to 5 (lowest)", ErrInvalid)
	}
	if r.Deadline.IsZero() {
		return r, fmt.Errorf("%w: deadline is required", ErrInvalid)
	}
	targets, err := c.Repo.ListTargets(ctx)
	if err != nil {
		return r, err
	}
	found := false
	for _, t := range targets {
		found = found || t.ID == r.TargetID
	}
	if !found {
		return r, fmt.Errorf("%w: unknown target %q", ErrInvalid, r.TargetID)
	}
	all, err := c.Repo.ListRequests(ctx)
	if err != nil {
		return r, err
	}
	if len(all) >= MaxRequests {
		return r, fmt.Errorf("%w: at most %d requests", ErrLimit, MaxRequests)
	}
	r.ID = uniqueID("req-"+r.TargetID, func(id string) bool {
		for _, x := range all {
			if x.ID == id {
				return true
			}
		}
		return false
	})
	return r, c.Repo.PutRequest(ctx, r)
}

func (c *Catalog) DeleteRequest(ctx context.Context, id string) error {
	return c.Repo.DeleteRequest(ctx, id)
}

// --- demo scenario ---------------------------------------------------------

// Defaults are the default parameters from the demo scenario.
type Defaults struct {
	WindowHours      int     `json:"windowHours"`
	MinElevation     float64 `json:"minElevation"`
	MinOffNadir      float64 `json:"minOffNadir"`
	MaxOffNadir      float64 `json:"maxOffNadir"`
	TrackStepSeconds int     `json:"trackStepSeconds"`
}

// Scenario is the parsed demo-scenario.json plus the TLE snapshot.
type Scenario struct {
	Satellites []domain.Satellite
	Stations   []domain.Station
	Targets    []domain.Target
	Defaults   Defaults
}

// LoadScenario parses the embedded demo files. Satellites listed in the
// scenario are taken from the TLE snapshot by NORAD ID.
func LoadScenario(scenarioJSON []byte, tleText string) (Scenario, error) {
	var raw struct {
		Satellites []struct {
			NoradID int `json:"noradId"`
		} `json:"satellites"`
		Stations []struct {
			ID           string  `json:"id"`
			Name         string  `json:"name"`
			Lat          float64 `json:"lat"`
			Lon          float64 `json:"lon"`
			AltM         float64 `json:"altM"`
			MinElevation float64 `json:"minElevation"`
		} `json:"stations"`
		Targets []struct {
			ID   string  `json:"id"`
			Name string  `json:"name"`
			Lat  float64 `json:"lat"`
			Lon  float64 `json:"lon"`
		} `json:"targets"`
		Defaults Defaults `json:"defaults"`
	}
	if err := json.Unmarshal(scenarioJSON, &raw); err != nil {
		return Scenario{}, fmt.Errorf("demo scenario: %w", err)
	}
	tles, err := tletext.Parse(tleText)
	if err != nil {
		return Scenario{}, fmt.Errorf("demo TLEs: %w", err)
	}
	byID := map[int]tletext.TLE{}
	for _, t := range tles {
		id, _ := t.NoradID()
		byID[id] = t
	}

	var sc Scenario
	sc.Defaults = raw.Defaults
	for _, s := range raw.Satellites {
		t, ok := byID[s.NoradID]
		if !ok {
			return Scenario{}, fmt.Errorf("demo TLEs: no TLE for NORAD %d", s.NoradID)
		}
		sat, err := satelliteFromTLE(t)
		if err != nil {
			return Scenario{}, err
		}
		sc.Satellites = append(sc.Satellites, sat)
	}
	for _, s := range raw.Stations {
		sc.Stations = append(sc.Stations, domain.Station{ID: s.ID, Name: s.Name, LatDeg: s.Lat, LonDeg: s.Lon, AltM: s.AltM, MinElevationDeg: s.MinElevation})
	}
	for _, t := range raw.Targets {
		sc.Targets = append(sc.Targets, domain.Target{ID: t.ID, Name: t.Name, LatDeg: t.Lat, LonDeg: t.Lon})
	}
	return sc, nil
}

// Reset restores the demo scenario, with two example imaging requests.
func (c *Catalog) Reset(ctx context.Context, sc Scenario, now time.Time) error {
	reqs := []domain.ImagingRequest{
		{ID: "req-mt-fuji", TargetID: "mt-fuji", Priority: 1, Deadline: now.Add(24 * time.Hour).Truncate(time.Hour)},
		{ID: "req-tokyo-bay", TargetID: "tokyo-bay", Priority: 2, Deadline: now.Add(36 * time.Hour).Truncate(time.Hour)},
		{ID: "req-sydney-harbour", TargetID: "sydney-harbour", Priority: 3, Deadline: now.Add(6 * time.Hour).Truncate(time.Hour)},
	}
	return c.Repo.Replace(ctx, sc.Satellites, sc.Stations, sc.Targets, reqs)
}

// --- helpers ---------------------------------------------------------------

func checkLatLon(lat, lon float64) error {
	if lat < -90 || lat > 90 {
		return fmt.Errorf("%w: latitude must be between -90 and 90", ErrInvalid)
	}
	if lon < -180 || lon > 180 {
		return fmt.Errorf("%w: longitude must be between -180 and 180", ErrInvalid)
	}
	return nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	out := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if out == "" {
		out = "item"
	}
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

func uniqueID(base string, taken func(string) bool) string {
	id := base
	for n := 2; taken(id); n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	return id
}
