# Satellite Pass Planner

A geospatial planning tool with a Go microservice backend and an interactive React front end. It shows where satellites fly, when they can talk to ground stations, when they can image a target on the ground, and turns that into a simple conflict-free plan.

[![CI](https://github.com/neko-codess/satellite-pass-planner/actions/workflows/ci.yml/badge.svg)](https://github.com/neko-codess/satellite-pass-planner/actions/workflows/ci.yml)

**Live demo:** _not deployed yet_. Run `./deploy/cloudrun.sh` (see [Deployment](#deployment)) or run it locally in one command with `docker compose up --build`.

![Satellite Pass Planner: map with ground tracks, timeline with conflicts, pass table](docs/screenshot.png)

## What it does

- **Map:** ground tracks for the next 3 orbits, live satellite positions on a time slider, ground stations and imaging targets, correct across the ±180° line.
- **Passes:** when each satellite is above each station's minimum elevation (AOS, LOS, duration, maximum elevation), sortable, filterable and exportable.
- **Imaging access:** when each satellite can image each target within an off-nadir range (for example 15° to 45°, as for side-looking radar), with look side and direction.
- **Timeline:** every contact and imaging window on one zoomable time axis. Overlapping passes at the same station are outlined in red as conflicts.
- **One-click plan:** schedules imaging requests by priority and deadline, reserves a downlink contact for each, and explains every rejection.

It is built for a **satellite operator or mission planner**: someone who has to decide, for the next 48 hours, when to talk to which satellite and what it should image.

## Architecture

```mermaid
flowchart TB
  B["Browser<br/>React + TypeScript<br/>Deck.gl map · D3 timeline · TanStack Query"]
  A["API service (Go)<br/>REST · validation · catalogue · cache<br/>rate limit · planner · serves the UI"]
  O["Orbit service (Go)<br/>SGP4 · tracks · passes · access windows<br/>errgroup fan-out per satellite"]
  C[("CelesTrak<br/>(fallback: embedded snapshot)")]
  B -- "REST / JSON, same origin" --> A
  A -- "gRPC / protobuf, deadlines" --> O
  A -. "TLE by NORAD ID" .-> C
```

The **API service** owns the data (satellites, stations, targets, requests) and the browser contract. It validates input, caches results, rate-limits clients, runs the planner and serves the built React app from the same origin (`go:embed`), so there's no CORS setup. The **orbit service** is a stateless calculator: every gRPC request carries the TLEs and ground points it needs, so any instance can answer any request. It computes satellites in parallel with a bounded `errgroup`, and every request has a deadline.

Both services follow Clean Architecture: `domain` (plain types) ← `usecase` (logic, plus the interfaces it needs) ← `adapter` (SGP4 library, gRPC, HTTP, memory store) ← `cmd/main.go` (wiring). Swapping the SGP4 library, the storage, or the orbit client for a fake in tests touches no use-case code. The SGP4 library *was* swapped once, see [decision 6](docs/DECISIONS.md#6-sgp4-library-akhenakhsgp4-instead-of-joshuaferraratego-satellite).

## Accuracy: how the results were verified

Orbit results are compared in CI with [skyfield](https://rhodesmill.org/skyfield/), an independent, well-tested astronomy library. Both use the same TLE snapshot ([`data/demo-tles.txt`](data/demo-tles.txt)), 6 satellites, 4 stations and 48 hours ([`tools/reference/generate.py`](tools/reference/generate.py) → [`testdata/golden/`](testdata/golden)).

| Check | Tolerance | Worst measured |
|---|---|---|
| Sub-satellite point (1,734 points) | 1 km | **0.041 km** ground, 0.002 km altitude |
| AOS / LOS (299 passes, all matched, no extras) | 5 s | **1.4 s** (always on the safe side, see [decision 8](docs/DECISIONS.md#8-window-edges-err-on-the-safe-side)) |
| Maximum elevation | 0.1° | **0.004°** |

Example: ISS over Tokyo on 2026-12-11. This tool gives AOS 03:37:04Z, max 22.99°. skyfield gives 03:37:02.9Z, max 22.995°.

_Manual check against a public pass-prediction site: to do before the demo, and record the date here._

## Performance: concurrency benchmark

`make bench`: 100 real Earth-observation satellites × 4 stations × 24 hours, same input in both runs.

| | Time per run | |
|---|---|---|
| Sequential (`Workers = 1`) | 1.06 s | |
| Concurrent (`errgroup`, `SetLimit(NumCPU)`) | 0.27 s | **3.9× faster** |

Machine: Apple M5, 10 cores (4 performance + 6 efficiency), Go 1.27. The speed-up is below 10× because 6 of the cores are slower efficiency cores, and the parts that can't run in parallel (merging and sorting) stay serial (Amdahl's law).

## Testing strategy

Tests are aimed at the places where bugs actually happen (time, frames, units, concurrency, edge cases), not at a coverage number.

- **Go unit tests (table-driven):** window finding, bisection and peak search with fake functions; clipped edges; imaging geometry (look side and off-nadir from hand-built cases); TLE parsing and checksums; longitude normalisation; the planner, with one small hand-made scenario per rejection reason.
- **Adapter tests:** units (km vs m, degrees vs radians), time zones (the same moment in UTC and JST must give identical positions), and a station placed directly under the satellite must see it at about 90°.
- **Golden tests:** against skyfield, see above.
- **gRPC integration:** the real server over an in-memory connection (`bufconn`), called through the generated client: tracks, passes, access, invalid input and deadlines.
- **HTTP tests:** every endpoint, the error shape, rate limiting, gzip, and concurrent reads and writes under the race detector.
- **Frontend (Vitest + Testing Library + MSW):** pass table sort, filter and keyboard selection; TLE form validation; timeline bars and conflicts; error state with retry; helper units (antimeridian split, time formatting).
- **End to end (Playwright):** against `docker compose`: the app loads with data, adding a station creates passes, selection syncs across table, timeline and map, and the plan is generated.
- **CI:** `go vet`, golangci-lint, `go test -race`, type check, ESLint, Vitest, then Playwright against the production containers.

Not tested on purpose: pixel rendering of the map and timeline (brittle screenshot tests), and SGP4 itself (covered by the library's own verification tests and the golden tests).

The race detector earned its place: it caught a goroutine sharing a loop counter in the API's station grouping (see [decision 11](docs/DECISIONS.md#11-per-station-minimum-elevation-grouped-calls)).

## Running locally

Requirements: Go 1.27+, Node 22+, Docker (optional).

```bash
docker compose up --build      # production containers -> http://localhost:8080
# or, without Docker:
make run                       # builds the UI and both services -> http://localhost:8080
make dev                       # hot reload: Vite on http://localhost:5173, API on :8080, orbit on :50051

make test                      # Go (with -race and golden tests) + frontend tests
make lint                      # go vet, ESLint, TypeScript
make e2e                       # Playwright against a running app
make bench                     # concurrency benchmark
make gen                       # regenerate gRPC code (needs buf)
make refresh-tles              # fresh TLEs from CelesTrak, then `make golden`
```

REST examples:

```bash
curl localhost:8080/api/passes?start=2026-12-11T00:00:00Z
curl localhost:8080/api/access?minOffNadir=15&maxOffNadir=45
curl -X POST localhost:8080/api/plan
```

## Deployment

Two Cloud Run services. The orbit service runs with HTTP/2 end to end for gRPC, and the API reaches it over TLS on port 443. The script builds `linux/amd64` images, pushes them to Artifact Registry and deploys both:

```bash
export PROJECT_ID=your-project   # set a budget alert first
./deploy/cloudrun.sh
```

## Design decisions

19 short records in [docs/DECISIONS.md](docs/DECISIONS.md). The main ones:

- Two services: CPU-bound stateless maths vs I/O-bound data owner, with the honest trade-off of more moving parts.
- SGP4 library chosen after reading the source of the first candidate, which crashed on bad input and lost sub-second time.
- One step-and-bisect algorithm for both passes and imaging access. Window edges err on the safe side.
- Greedy planner, chosen because it is explainable; it is not optimal (decision 14 says when it fails and what to try next).
- Deck.gl as a MapLibre overlay, small distroless images, frontend embedded in the API.

## Known limitations and next steps

- **SGP4 accuracy:** about 1 km near the TLE epoch, growing a few km per day. The UI flags TLEs older than 7 days. Fine for planning, not for precision tasks.
- **Geometry only:** no sunlight or cloud for optical imaging, no antenna slew time, power, storage or data volume.
- **30 s step:** a pass shorter than 30 s that falls between two samples can be missed (documented by a test).
- **UT1 − UTC (< 0.9 s) ignored.** Deep-space orbits (GEO) are rejected by the SGP4 library.
- **Shared demo state:** one in-memory store for all visitors, with a reset button.
- **Greedy planner:** not optimal. Next: scoring and local search, or a constraint solver.
- **Orbit service authentication:** inputs are validated and limited. Next: ID-token authentication between services ([decision 17](docs/DECISIONS.md#17-orbit-service-authentication-on-cloud-run)).

## How this was built

Built with an AI coding assistant (Claude Code) as a pair programmer. Correctness doesn't rest on trusting the code: orbit results are checked against an independent reference in CI, every layer has tests, and the design decisions are written down with their reasons.
