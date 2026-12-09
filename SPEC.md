# Satellite Pass Planner: Project Specification

A portfolio project: a web tool that helps a satellite operator see where satellites fly, when they can talk to ground stations, when they can image a target on the ground, and how to turn that into a simple conflict-free plan.

This document is the full brief for building it with Claude Code. Put it in the repository root as `SPEC.md` and keep it up to date as decisions change.

---

## 0. Instructions for the Claude Code agent

Read this section first and follow it for the whole project.

1. **The developer must understand everything.** The developer will be interviewed on this project. After each phase, explain what was built in simple language, then ask the developer 5 interview-style questions about it and correct their answers. Do not move to the next phase until the developer can explain the current one.
2. **The developer writes the core parts.** Do not write these yourself; guide, review and explain instead:
   - the errgroup concurrency code in the orbit service (section 6.3),
   - the pass-finding algorithm (section 6.4),
   - at least the first Go table-driven test and the first React component test.
3. **Small commits, real history.** Commit after every meaningful step with a clear message (`feat(orbit): add pass finder with bisection refinement`). Never create one giant commit.
4. **Correctness over features.** Orbit numbers must be checked against reference data (section 9.2). A beautiful UI with wrong pass times is a failure for this project.
5. **Keep the MVP small.** Build the phases in order (section 12). Anything marked *Stretch* is only started after the MVP is deployed and working.
6. **Time-box problems.** If something is blocked for more than one hour (tooling, CI, deployment), stop, explain the options, and suggest a simpler path.
7. **Record decisions.** Every non-obvious choice gets a short entry in `docs/DECISIONS.md` (what, why, alternatives considered).
8. **Plain English everywhere.** README, comments and docs should be easy to read for a reviewer who has five minutes.

---

## 1. Goal and audience

### 1.1 What this project must prove

This project targets full-stack roles in satellite operations software, and full-stack roles in general. It must show, with working code and a live demo:

| Skill | Where it shows in the project |
|---|---|
| Modern frontend (React, TypeScript) | Operator UI with map, tables, timeline |
| Interactive data visualization | Deck.gl map, D3 timeline, hover and selection, time slider |
| UI testing strategy | Vitest + React Testing Library + MSW + Playwright, in CI |
| Strong Go backend | Two Go services, clean structure, tests, benchmarks |
| gRPC and REST in a microservices setup | REST for the browser, gRPC between services |
| Concurrency patterns | errgroup fan-out with bounded workers, context cancellation, race detector |
| Software architecture | Clean Architecture in both services; swappable storage |
| Frontend to backend data integration | Full path from orbit math to pixels |
| Cloud deployment | Docker, Google Cloud Run (live demo), GitHub Actions CI |
| Building internal operational tools / UX | Operator workflows, empty/loading/error states, keyboard-friendly tables |
| Domain knowledge | TLEs, SGP4, ground tracks, passes, imaging access, planning conflicts |

### 1.2 Who will look at it

- **A hiring manager for satellite operations software.** They know the domain. They will check whether pass times are believable, whether the tool feels like something an operator would use, and whether the developer understands the basics (TLE, SGP4, elevation, AOS/LOS, off-nadir angle).
- **Generic full-stack interviewers.** They care about architecture, tests, code quality, deployment, and how the developer explains trade-offs. Nothing in the project should depend on satellite knowledge to be impressive to them.

### 1.3 What makes it impressive (the "wow" list)

Keep these visible in the demo:

1. It is **live**: one link, works on first load, with a preloaded demo scenario.
2. Pass and access times **match public reference sites** within about a minute, and the README shows the proof.
3. A **timeline** where an operator immediately sees contact windows, imaging windows and conflicts.
4. A **one-click plan**: the tool picks non-conflicting imaging and downlink windows and explains why it rejected the others (this is the *operation planning* part; Phase 6).
5. Clean engineering underneath: green CI, tests at every level, a short architecture diagram, measured concurrency speed-up.

---

## 2. Domain primer (for the developer)

Learn these well enough to explain them in two sentences each.

- **TLE (Two-Line Element set):** a standard text format that describes a satellite's orbit at a moment in time (the *epoch*). Public TLEs are published by CelesTrak. TLEs lose accuracy as they age; a few days old is fine for this tool.
- **SGP4:** the standard model that takes a TLE and a time and returns the satellite's position and velocity. Accuracy is roughly on the order of a kilometre near the epoch and gets worse with time. It outputs positions in the TEME frame.
- **Coordinate frames:** TEME/ECI (inertial, rotates with nothing) vs ECEF (rotates with the Earth) vs geodetic latitude/longitude/altitude. Converting between them needs the time (sidereal time). Most bugs in this kind of project are frame or time bugs.
- **Ground track:** the path on the Earth's surface directly below the satellite (sub-satellite point) over time.
- **Ground station pass (contact):** a period when the satellite is above a minimum elevation angle (for example 10°) as seen from a ground station. **AOS** = acquisition of signal (start), **LOS** = loss of signal (end), plus **maximum elevation** and its time.
- **Elevation and azimuth:** the angle of the satellite above the horizon, and its compass direction, as seen from a point on the ground.
- **Imaging access window:** a period when the satellite can image a ground target. For this project: when the target is within an allowed **off-nadir angle** range (the angle between "straight down" from the satellite and the line to the target), for example 15° to 45°.
- **Look side:** whether the target is to the left or right of the satellite's direction of travel. Some sensors, such as side-looking radar, can only image one side at a time.
- **Ascending / descending:** whether the satellite is moving north or south at that moment.
- **Planning conflict:** two activities that cannot both happen, for example two contacts for the same ground station that overlap in time, or one satellite asked to image two targets at the same time.

All times are handled in **UTC** internally. The UI shows UTC by default with a toggle for the browser's local time.

---

## 3. Product scope

### 3.1 Demo scenario (preloaded, so the live link is never empty)

- **Satellites:** 4 to 6 public Earth-observation satellites plus the ISS, for example Sentinel-1A, Sentinel-2A, Sentinel-2B, Landsat 8, Landsat 9, ISS. Look up NORAD catalog numbers on CelesTrak.
- **Ground stations:** 4 public, well-known locations with simple coordinates, for example Tokyo, Svalbard, Hawaii, and a station in Europe. Use rounded coordinates; they only need to be approximately right.
- **Targets:** 3 to 5 points of interest, for example Mt Fuji, Tokyo Bay, Sydney Harbour, Amazon rainforest point.
- **Window:** now → now + 48 hours.
- **Fallback data:** keep a TLE snapshot file in the repository (`data/demo-tles.txt`). The app tries CelesTrak first and uses the snapshot if the fetch fails, so the demo never breaks.

### 3.2 Features by priority

**MVP (must be live before anything else):**

- F1. **Satellite catalog:** list satellites; add by pasting TLE text or by NORAD ID (fetched from CelesTrak); remove; show TLE epoch and age with a warning if older than 7 days.
- F2. **Map:** world map with ground tracks for the next 3 orbits, current positions, ground stations and targets. Hover tooltip (name, time, lat, lon, altitude). Click a satellite to highlight its track and filter the tables.
- F3. **Time control:** time slider over the planning window and a play/pause button that moves satellite markers.
- F4. **Ground stations:** list, add (name, lat, lon, min elevation), remove.
- F5. **Pass table:** AOS, LOS, duration, max elevation, satellite, station. Sort, filter by satellite/station/min elevation/time range. Clicking a row highlights that pass segment on the map.
- F6. **Targets and access windows:** add targets (name, lat, lon); compute imaging access windows with off-nadir range; show start, end, min off-nadir, look side, ascending/descending.
- F7. **Timeline (D3):** one row per ground station and one row per target; bars for passes and access windows; overlapping passes at the same station highlighted as conflicts; zoom and pan; hover tooltip; click selects the item.
- F8. **Quality:** loading, empty and error states on every data view; responsive layout for a laptop screen; keyboard-accessible tables and forms.

**Phase 6 (the "operation planning" highlight; build after MVP is live):**

- F9. **Imaging requests:** a request = target + priority (1 to 5) + deadline.
- F10. **Plan generator:** produce a plan that schedules imaging windows and downlink contacts without conflicts (algorithm in section 6.6). Show the plan on the timeline and in a table, with "why rejected" reasons for unscheduled requests.
- F11. **Export:** download the plan as JSON and CSV.

**Stretch (only if time allows):**

- S1. English/Japanese UI toggle (react-i18next).
- S2. Look-side constraint per satellite (left only, right only, both).
- S3. 3D globe view (Deck.gl `_GlobeView`) as an alternative to the flat map.
- S4. Server-streaming gRPC for long track requests.
- S5. PostgreSQL repository implementation (the in-memory one stays the default).
- S6. Continuous deployment from GitHub Actions to Cloud Run.

### 3.3 Out of scope

User accounts, real command generation for real spacecraft, high-precision orbit determination, and anything that needs private data.

---

## 4. Architecture

### 4.1 Overview

```
 Browser (React + TypeScript)
     |  REST / JSON (same origin)
     v
 API service (Go)                      <- also serves the built frontend
  - catalog of satellites, stations, targets, requests
  - input validation, caching, rate limiting
  - calls the orbit service
     |  gRPC / protobuf
     v
 Orbit service (Go)
  - SGP4 propagation
  - ground tracks, passes, access windows
  - concurrent computation per satellite
```

Why two services: the orbit service is CPU-heavy, stateless and reusable; the API service is I/O-heavy and owns the data and the browser contract. This split gives a natural place for gRPC and is easy to explain. Record this in `docs/DECISIONS.md`, including the honest trade-off (more moving parts for a small app).

The API service serves the built frontend with `go:embed`, so the browser talks to a single origin: no CORS setup, one public URL.

### 4.2 Repository layout

```
satellite-pass-planner/
├── SPEC.md
├── README.md
├── docs/
│   ├── DECISIONS.md
│   ├── architecture.png            (exported diagram)
│   └── INTERVIEW_NOTES.md          (written at the end, Phase 7)
├── proto/
│   └── orbit/v1/orbit.proto
├── buf.yaml / buf.gen.yaml
├── gen/go/...                      (generated code, committed)
├── services/
│   ├── orbit/
│   │   ├── cmd/orbit/main.go
│   │   └── internal/
│   │       ├── domain/             (types: TLE, State, Pass, AccessWindow, GroundPoint)
│   │       ├── usecase/            (ComputeTracks, FindPasses, FindAccess)
│   │       ├── propagation/        (SGP4 adapter behind an interface)
│   │       └── adapter/grpc/       (gRPC server, proto <-> domain mapping)
│   └── api/
│       ├── cmd/api/main.go
│       └── internal/
│           ├── domain/             (Satellite, Station, Target, Request, Plan)
│           ├── usecase/            (catalog, passes, access, planner)
│           ├── adapter/
│           │   ├── http/           (handlers, middleware, JSON DTOs)
│           │   ├── orbitclient/    (gRPC client behind an interface)
│           │   ├── repo/memory/    (default storage)
│           │   └── celestrak/      (TLE fetcher with snapshot fallback)
│           └── web/                (go:embed of the built frontend)
├── web/                            (React app, Vite)
│   ├── src/
│   │   ├── api/                    (typed client, TanStack Query hooks)
│   │   ├── components/             (Map, Timeline, PassTable, AccessTable, forms)
│   │   ├── pages/
│   │   ├── state/                  (time cursor, selection: Zustand or React context)
│   │   └── lib/                    (time formatting, antimeridian split)
│   ├── tests/                      (component tests)
│   └── e2e/                        (Playwright)
├── data/demo-tles.txt
├── data/demo-scenario.json         (stations, targets, satellites)
├── tools/reference/                (Python script that generates golden test data)
├── docker-compose.yml
├── Makefile
└── .github/workflows/ci.yml
```

### 4.3 Clean Architecture rules

- `domain` imports nothing from the project except the standard library.
- `usecase` depends on `domain` and on **interfaces** it defines (for example `type Propagator interface`, `type OrbitClient interface`, `type Repository interface`).
- `adapter` implements those interfaces (SGP4 library, gRPC, HTTP, memory store).
- `cmd/.../main.go` wires everything together. It is the only place that knows the concrete types.
- Consequence to demonstrate: swapping the memory repository for PostgreSQL, or the real orbit client for a fake in tests, needs no change in `usecase`.

---

## 5. API contracts

### 5.1 gRPC (orbit service)

`proto/orbit/v1/orbit.proto` (sketch; refine during Phase 1):

```proto
syntax = "proto3";
package orbit.v1;
import "google/protobuf/timestamp.proto";

message Tle { string name = 1; string line1 = 2; string line2 = 3; }
message GroundPoint { string id = 1; double lat_deg = 2; double lon_deg = 3; double alt_m = 4; }
message TimeWindow { google.protobuf.Timestamp start = 1; google.protobuf.Timestamp end = 2; }

message TrackPoint { google.protobuf.Timestamp time = 1; double lat_deg = 2; double lon_deg = 3; double alt_km = 4; }
message Track { string satellite = 1; repeated TrackPoint points = 2; }

message Pass {
  string satellite = 1; string station_id = 2;
  google.protobuf.Timestamp aos = 3; google.protobuf.Timestamp los = 4;
  google.protobuf.Timestamp max_elevation_time = 5; double max_elevation_deg = 6;
}

message AccessWindow {
  string satellite = 1; string target_id = 2;
  google.protobuf.Timestamp start = 3; google.protobuf.Timestamp end = 4;
  double min_off_nadir_deg = 5; string look_side = 6;   // "left" | "right"
  bool ascending = 7;
}

message ComputeTracksRequest  { repeated Tle tles = 1; TimeWindow window = 2; int32 step_seconds = 3; }
message ComputeTracksResponse { repeated Track tracks = 1; }

message FindPassesRequest  { repeated Tle tles = 1; repeated GroundPoint stations = 2; TimeWindow window = 3; double min_elevation_deg = 4; }
message FindPassesResponse { repeated Pass passes = 1; }

message FindAccessRequest  { repeated Tle tles = 1; repeated GroundPoint targets = 2; TimeWindow window = 3;
                             double min_off_nadir_deg = 4; double max_off_nadir_deg = 5; }
message FindAccessResponse { repeated AccessWindow windows = 1; }

service OrbitService {
  rpc ComputeTracks(ComputeTracksRequest) returns (ComputeTracksResponse);
  rpc FindPasses(FindPassesRequest) returns (FindPassesResponse);
  rpc FindAccess(FindAccessRequest) returns (FindAccessResponse);
}
```

Generate code with `buf generate`. Commit generated code so the project builds without extra tools.

### 5.2 REST (API service)

All responses are JSON; all times are RFC 3339 UTC strings. Errors use one shape: `{"error": {"code": "invalid_argument", "message": "..."}}`.

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/healthz` | Health check |
| GET | `/api/satellites` | List satellites (with TLE epoch and age) |
| POST | `/api/satellites` | Add by `{ "tle": "..." }` or `{ "noradId": 25544 }` |
| DELETE | `/api/satellites/{id}` | Remove |
| GET/POST/DELETE | `/api/stations`, `/api/stations/{id}` | Ground stations |
| GET/POST/DELETE | `/api/targets`, `/api/targets/{id}` | Targets |
| GET | `/api/tracks?start=&end=&step=` | Ground tracks for all satellites |
| GET | `/api/passes?start=&end=&minElevation=` | Passes for all satellite/station pairs |
| GET | `/api/access?start=&end=&minOffNadir=&maxOffNadir=` | Access windows for all satellite/target pairs |
| GET/POST/DELETE | `/api/requests` | Imaging requests (Phase 6) |
| POST | `/api/plan` | Generate a plan for a window (Phase 6) |
| POST | `/api/reset` | Restore the demo scenario |

Limits on the public demo: at most 20 satellites, 20 stations, 20 targets, a window of at most 7 days, and simple per-IP rate limiting. Return `400` with a clear message when a limit is exceeded.

The in-memory store is shared by all visitors of the live demo. That is acceptable for a demo; the reset endpoint and a "Reset demo" button restore the scenario. Note this trade-off in `DECISIONS.md`.

---

## 6. Backend details

### 6.1 Libraries

- SGP4: `github.com/joshuaferrara/go-satellite` (propagation, GMST, ECI to lat/lon/alt, look angles). Wrap it behind a `Propagator` interface so it can be replaced. Its functions use radians and specific time inputs; write small tests around the wrapper first.
- `golang.org/x/sync/errgroup` for concurrency.
- `google.golang.org/grpc`, protobuf, `buf` for generation.
- HTTP: standard library `net/http` (Go 1.22+ routing patterns) or `chi`.
- Logging: `log/slog` with JSON output and a request ID per request.
- Config: environment variables only (`PORT`, `ORBIT_ADDR`, `ORBIT_TLS`, `CELESTRAK_ENABLED`).

### 6.2 Time and frames

- Use `time.Time` in UTC everywhere. Convert to the library's time format in one place only (the propagation adapter).
- Check longitude normalisation to [-180, 180) and altitude units (km) at the adapter boundary, with tests.

### 6.3 Concurrency (developer writes this)

Pattern for every multi-satellite computation:

```go
g, ctx := errgroup.WithContext(ctx)
g.SetLimit(runtime.NumCPU())
results := make([][]domain.Pass, len(tles))  // one slot per satellite: no mutex needed
for i, tle := range tles {
    g.Go(func() error {
        passes, err := u.findPassesForSatellite(ctx, tle, stations, window)
        if err != nil { return fmt.Errorf("satellite %s: %w", tle.Name, err) }
        results[i] = passes
        return nil
    })
}
if err := g.Wait(); err != nil { return nil, err }
// flatten and sort results by AOS
```

Requirements:

- Inner loops check `ctx.Err()` periodically, so a cancelled or timed-out request stops work quickly.
- The gRPC server sets a per-request deadline (for example 10 s) and the API client passes its own deadline.
- `go test -race ./...` runs in CI.
- Benchmark: `BenchmarkFindPasses_Sequential` vs `BenchmarkFindPasses_Concurrent` with 50 to 100 satellites. Put the measured numbers and machine description in the README.

The developer should be able to explain: why one slot per goroutine avoids a mutex, what `SetLimit` protects against, what happens to running goroutines when one fails, and why results are sorted afterwards.

### 6.4 Pass finding (developer writes this)

For one satellite and one station:

1. Step through the window every 30 seconds and compute the elevation from the station.
2. When elevation crosses the minimum (below → above), the pass starts between the two samples; when it crosses back, it ends.
3. Refine each crossing with **bisection** to 1-second precision.
4. Find maximum elevation inside the pass by sampling every 5 seconds (or golden-section search), then refine.
5. Handle edges: a pass already in progress at the window start or still in progress at the end (clip it and flag it), and satellites that never rise above the minimum.

Explain why 30 seconds is safe for low Earth orbit (passes last several minutes) and where it would fail (very short low-elevation passes).

### 6.5 Imaging access

For one satellite and one target, at each time step:

- Compute the satellite position and the target position in the same Earth-fixed frame.
- Off-nadir angle = angle between the vector from the satellite to the Earth's centre (nadir direction) and the vector from the satellite to the target.
- Target must be above the horizon (elevation > 0) and off-nadir within [min, max].
- Look side = sign of the cross product of the velocity vector and the satellite-to-target vector, relative to the nadir direction (left or right of the ground track).
- Ascending = satellite latitude increasing.
- Find window start and end with the same crossing and bisection approach as passes.

### 6.6 Plan generator (Phase 6)

Keep the algorithm simple and explainable. Greedy is fine; say so in the README.

Inputs: imaging requests (target, priority, deadline), access windows, passes, and settings (imaging duration per request, for example 60 s; minimum gap between activities on the same satellite, for example 120 s).

Algorithm:

1. Sort requests by priority (high first), then by deadline (earliest first).
2. For each request, go through its access windows in time order. Take the first window where:
   - the satellite has no other activity overlapping `[start - gap, end + gap]`,
   - there is a later contact (pass) for that satellite, before the deadline, that is not already used by another satellite at the same station.
3. Reserve the imaging slot and the downlink pass. If no window works, record the reason (`no access before deadline`, `satellite busy`, `no downlink before deadline`, `station conflict`).
4. Output: scheduled activities, unscheduled requests with reasons, and simple metrics (requests scheduled, by priority).

Write table-driven tests with small hand-made inputs that cover each rejection reason. These tests are easy to explain in an interview and show careful thinking.

### 6.7 API service extras

- TLE fetch from CelesTrak with a timeout, cache in memory for 6 hours, and fall back to `data/demo-tles.txt`.
- Validate TLE format (line lengths, checksums) before sending to the orbit service.
- Cache orbit results per (satellites, stations, window, parameters) for a few minutes. A simple map with a TTL is enough.
- Middleware: request ID, structured access log, panic recovery, rate limit, request body size limit.

---

## 7. Frontend details

### 7.1 Stack

React 18, TypeScript (strict), Vite, TanStack Query (server state), Zustand or React context (time cursor and selection), Deck.gl + MapLibre GL via `react-map-gl` (map), D3 (`d3-scale`, `d3-axis`, `d3-zoom`) with React-rendered SVG for the timeline, a small component library or plain CSS modules (keep it simple; Tailwind is fine).

Base map: a free style that needs no API key, for example OpenFreeMap or CARTO Positron. Show the required attribution.

### 7.2 Layout

```
+--------------------------------------------------------------+
| Header: Satellite Pass Planner | window | UTC/local | Reset   |
+----------------------+---------------------------------------+
| Left panel (tabs)    |  Map (Deck.gl)                        |
|  Satellites          |                                       |
|  Stations            |                                       |
|  Targets             +---------------------------------------+
|  Requests (Phase 6)  |  Timeline (D3)    [time slider/play]  |
+----------------------+---------------------------------------+
| Bottom tabs: Passes table | Access table | Plan (Phase 6)     |
+--------------------------------------------------------------+
```

### 7.3 Map layers

- `PathLayer` for ground tracks, one color per satellite.
- `ScatterplotLayer` or `IconLayer` for current satellite positions (driven by the time cursor).
- `ScatterplotLayer` for stations and targets, with labels (`TextLayer`).
- Highlight layer for the selected pass or access window.
- **Antimeridian:** split a track into separate segments wherever consecutive points jump more than 180° in longitude, otherwise lines cross the whole map. Put this in `lib/antimeridian.ts` with unit tests.

### 7.4 Timeline

- Rows: one per station (passes), one per target (access windows), one per satellite (plan, Phase 6).
- X axis: time with zoom and pan (`d3-zoom`); a vertical line for the current time cursor.
- Bars colored by satellite; conflicting bars outlined in red with a tooltip explaining the conflict.
- Clicking a bar selects it everywhere (map, tables).

### 7.5 UX details that make it feel like an operator tool

- Times shown as `2026-12-08 03:14:05Z` with a UTC/local toggle; durations as `8m 32s`.
- Tables: sortable headers, sticky header row, filter inputs, row count, CSV export.
- TLE age badge: green (< 3 days), amber (3 to 7 days), red (> 7 days) with a tooltip.
- Every view has a loading skeleton, an empty state that says what to do next, and an error state with a retry button.
- No layout jumps while data loads.

---

## 8. Data and demo content

- `data/demo-scenario.json`: satellites (name, NORAD ID), stations (id, name, lat, lon, min elevation), targets (id, name, lat, lon), and default parameters.
- `data/demo-tles.txt`: snapshot of the demo satellites' TLEs. Refresh it before the demo with a `make refresh-tles` target.
- Everything is public data. Do not include any private or company data.

---

## 9. Testing strategy

Aim for meaningful tests at every level rather than a coverage number. Document the strategy in the README in one short section.

### 9.1 Go unit tests

- Table-driven tests for: TLE validation, longitude normalisation, crossing detection, bisection refinement, look-side calculation, planner rejection reasons.
- Use case tests with fakes (fake propagator, fake orbit client, memory repository).
- Run everything with `go test -race ./...`.

### 9.2 Reference (golden) tests: the correctness proof

- `tools/reference/generate.py` uses the Python `skyfield` library (a well-known, accurate astronomy library) to compute positions, passes and elevation for the demo satellites and stations from the **same TLE snapshot**, and writes `testdata/golden/*.json`.
- Go tests compare the orbit service output against the golden files:
  - sub-satellite point within 1 km,
  - AOS/LOS within 5 seconds,
  - max elevation within 0.1°.
- Also check a few ISS passes over Tokyo by hand against a public pass-prediction site and note the result in the README ("Verified against … on 2026-12-xx").

### 9.3 gRPC integration test

Start the orbit server in memory with `bufconn`, call it through the real generated client, and check one tracks, one passes and one access request end to end.

### 9.4 Frontend component tests (Vitest + React Testing Library + MSW)

At minimum:

- Pass table sorts by AOS and filters by station.
- TLE form shows a validation error for malformed input and calls the API for valid input.
- Timeline renders one bar per pass and marks overlapping passes as conflicts.
- Error state appears and retry works when the API returns 500 (MSW).
- `lib/antimeridian.ts` and time formatting unit tests.

### 9.5 End-to-end tests (Playwright)

Run against `docker compose up` in CI:

- Load the app → demo scenario visible → pass table has rows.
- Add a ground station → new passes appear for it.
- Select a pass in the table → it is highlighted on the map and timeline (check a `data-testid` or ARIA state, not pixels).
- Phase 6: create an imaging request → generate plan → it appears as scheduled or with a rejection reason.

### 9.6 CI (GitHub Actions)

Jobs on every push and pull request:

1. `go`: `go vet`, `golangci-lint`, `go test -race ./...`.
2. `web`: `npm ci`, type check, ESLint, Vitest.
3. `e2e`: build images, `docker compose up -d`, Playwright, upload the HTML report as an artifact on failure.

Show the CI badge at the top of the README.

---

## 10. Local development

- `make dev` runs the orbit service, the API service and the Vite dev server (Vite proxies `/api` to the API service).
- `docker compose up` runs the production build locally (two containers), the same way as in the cloud.
- `make test`, `make lint`, `make e2e`, `make gen` (buf), `make refresh-tles`, `make golden` (regenerate reference data).

---

## 11. Deployment (live demo on Google Cloud Run)

Target: two Cloud Run services, one public URL.

1. Create a Google Cloud project and **set a budget alert (for example USD 5)** first.
2. **Orbit service:** container listening on `$PORT`, deployed with HTTP/2 end to end (`gcloud run deploy orbit --source services/orbit --use-http2 ...`). gRPC on Cloud Run is reached over TLS on port 443, so the API service's gRPC client uses TLS credentials in the cloud and plaintext locally (`ORBIT_TLS=true|false`).
3. **API service:** multi-stage Docker build: build the React app, then the Go binary with the built files embedded; deploy publicly.
4. Service-to-service security, simplest acceptable option for a demo: the orbit service only does computation on public data and has request limits. Better option (if time allows): make the orbit service require authentication and have the API service attach an identity token. Record the choice in `DECISIONS.md`.
5. Cold starts: keep `min-instances=0` normally; set `min-instances=1` on the API service in the week of an interview so the first load is fast, then set it back.
6. Add the live URL to the README and the repository description.

Fallback if Cloud Run takes more than a day: deploy both containers to another container host, and note it. A working live link matters more than the provider.

---

## 12. Build plan

Total: about one week for the MVP (Phases 0 to 5) working evenings plus a weekend, then Phase 6 and 7 in the following week.

| Phase | Content | Done when |
|---|---|---|
| 0. Setup (0.5 day) | Repo, layout, Makefile, proto, buf, docker-compose skeleton, CI skeleton, README stub, this SPEC | `make gen` and CI run green on an empty project |
| 1. Orbit core (1 day) | Propagator wrapper, tracks, pass finder (developer), concurrency (developer), golden tests, benchmark | Golden tests pass; benchmark numbers recorded |
| 2. Access windows (0.5 day) | Off-nadir, look side, ascending; tests | Access tests pass for demo targets |
| 3. API service (1 day) | Repos, CelesTrak + fallback, REST handlers, gRPC client, middleware, bufconn test | `curl /api/passes` returns correct data via docker compose |
| 4. Frontend MVP (1.5 days) | Layout, map with tracks/positions/stations/targets, time slider, pass and access tables, timeline with conflicts | Demo scenario fully usable in the browser |
| 5. Tests, CI, deploy (1 day) | Component tests, MSW, Playwright, full CI, Cloud Run, README with screenshots | Live link works; CI green |
| 6. Planning (2 to 3 days) | Requests, plan generator, plan table/timeline, export, planner tests, e2e test | One-click plan works in the live demo |
| 7. Polish and prep (1 day) | README final, architecture diagram, short GIF, DECISIONS, INTERVIEW_NOTES, mock interview | Developer passes a mock interview on the project |

---

## 13. Definition of done (MVP)

- [ ] Live URL loads in under 3 seconds (warm) with the demo scenario visible.
- [ ] Ground tracks, positions, stations and targets on the map; no antimeridian artifacts.
- [ ] Pass and access tables sort and filter; selection syncs across map, table and timeline.
- [ ] Timeline shows passes, access windows and conflicts.
- [ ] Golden tests pass within the stated tolerances; README shows the verification.
- [ ] Go tests pass with `-race`; benchmark results in README.
- [ ] At least 5 meaningful component tests and 3 Playwright tests, all in CI.
- [ ] CI badge green on `main`.
- [ ] README: one-paragraph summary, live link, screenshot or GIF, architecture diagram, how to run, test strategy, decisions summary, known limitations.
- [ ] `docs/DECISIONS.md` has at least 8 entries.

---

## 14. README structure

1. Title, one-line description, CI badge, **live demo link**.
2. Screenshot or 20-second GIF of the main workflow.
3. What it does (5 bullets) and who it is for.
4. Architecture diagram and two-paragraph explanation.
5. Accuracy: how results were verified and the measured tolerances.
6. Performance: the concurrency benchmark.
7. Testing strategy (short).
8. Running locally.
9. Design decisions (link to `DECISIONS.md`).
10. Known limitations and next steps (honest: SGP4 accuracy, shared demo state, greedy planner).

---

## 15. Demo script (3 minutes)

1. Open the live link. "This is a planning tool for satellite operators: where satellites fly, when they can talk to the ground, and when they can image a target."
2. Map: point at tracks and the current positions; drag the time slider.
3. Pass table: sort by max elevation; click a pass and show it highlighted on the map and timeline.
4. Timeline: show a red conflict where two satellites need the same station at the same time.
5. Access table: show the Mt Fuji windows with off-nadir angles and look side.
6. Phase 6: add an imaging request with a tight deadline; generate the plan; show one scheduled request and one rejected with a clear reason.
7. Close with engineering: "Two Go services over gRPC, concurrent orbit computation (show benchmark), results verified against a reference library, tests at every level, deployed on Cloud Run with CI."

---

## 16. Interview preparation

Write `docs/INTERVIEW_NOTES.md` in Phase 7 in simple language. The developer should be ready for:

**Domain**
- What is a TLE and why does it get less accurate over time?
- What does SGP4 do, and roughly how accurate is it?
- How do you find the start and end of a pass? Why bisection?
- What is off-nadir angle and why does it limit imaging?

**Backend**
- Why two services? What would you change if this were one service?
- Walk through the errgroup code. What does `SetLimit` do? What happens on cancellation or error?
- What did the race detector and the benchmark show?
- How does Clean Architecture show up in the code? Give a concrete example of swapping an implementation.
- How does the gRPC client work in the cloud (TLS, deadlines)?

**Frontend**
- How do the map, tables and timeline share selection state?
- How did you handle the antimeridian problem?
- What do your component tests and Playwright tests cover, and what did you decide not to test?

**Planning**
- Explain the greedy planner. When does greedy give a bad plan? What would you try next (for example, a scoring function or a solver)?

**Process**
- How did you use AI tools in this project, and how did you make sure the results were correct?
  (Good answer: Claude Code sped up scaffolding and UI work; the developer wrote the core algorithms and concurrency, verified orbit results against an independent reference, and reviewed every change.)

---

## 17. Why this project also helps for other full-stack roles

The domain is satellites, but the skills transfer directly:

- **Geospatial and map-based apps** (logistics, mobility, delivery, drones, real estate): Deck.gl, MapLibre, coordinate handling.
- **Scheduling and resource planning** (shift planning, booking systems, manufacturing): conflict detection, greedy planning, timeline UI.
- **Data-heavy internal tools and dashboards:** tables, filters, timelines, empty/error states.
- **Backend and platform roles:** Go microservices, gRPC, concurrency, caching, rate limiting, Cloud Run, CI.

In the README and on the CV, describe it in terms both audiences understand: "a geospatial planning tool with a Go microservice backend and an interactive React visualization front end".
