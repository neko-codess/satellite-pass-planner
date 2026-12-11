# Design decisions

Short records of non-obvious choices: what, why, and what else was considered.

---

## 1. Two services: API and Orbit

**What:** An API service (REST for the browser, owns data) and an orbit service (gRPC, pure computation).

**Why:** Orbit maths is CPU-heavy and stateless; the API is I/O-heavy and owns state. They scale differently and the orbit service can be reused by other clients. The split also gives a natural place for gRPC.

**Trade-off:** More moving parts (two deploys, network hop, proto contract) than a small app strictly needs. A single service with an in-process `Propagator` would be simpler and is what I'd ship if this were a one-person internal tool.

---

## 2. One Go module for the whole repo

**What:** A single `go.mod` at the root, shared by both services and the generated code.

**Why:** Both services import the same generated proto package. One module means no `replace` directives and one dependency list.

**Alternatives:** One module per service (cleaner independent versioning, but extra wiring for shared generated code). Worth it only when services are owned by different teams.

---

## 3. Generated proto code is committed

**What:** `gen/go/` is in git. Code is generated with `buf` using remote plugins.

**Why:** Anyone can `go build` without installing buf or protoc plugins. CI does not need code generation. Remote plugins mean no local `protoc-gen-go` version drift.

**Alternatives:** Generate in CI (smaller diff, but every contributor needs the toolchain).

---

## 4. Stateless orbit requests carry their own TLEs

**What:** Each gRPC request includes the TLEs and ground points, instead of the orbit service looking them up.

**Why:** The orbit service has no database, so any instance can answer any request and it scales to zero cleanly on Cloud Run. Payloads are small (a TLE is ~140 bytes).

---

## 5. Clipped-pass flags in the proto

**What:** `Pass` has `clipped_start` / `clipped_end` booleans (not in the original sketch).

**Why:** A pass in progress at the window edge has a fake AOS or LOS. The UI and planner must know that the time shown is the window edge, not a real rise or set.

---

## 6. SGP4 library: akhenakh/sgp4 instead of joshuaferrara/go-satellite

**What:** The propagation adapter uses `github.com/akhenakh/sgp4`. The spec originally suggested `go-satellite`.

**Why:** Reading go-satellite's source showed three problems for a server:
1. It calls `log.Fatal` on a malformed TLE, which would kill the whole orbit service on one bad request.
2. Its time inputs are whole seconds, and it truncates the TLE epoch to whole seconds. Up to 1 s of timing error is up to ~7.5 km along the track for a LEO satellite.
3. Its `LatLongDeg` maps 190° to 170° instead of -170° (wrong longitude normalisation).

akhenakh/sgp4 returns errors instead of exiting, takes `time.Time` with nanoseconds, validates TLE checksums, and includes Vallado verification tests. Apache-2.0 licence.

**Trade-offs:** It only supports near-Earth SGP4, not deep-space SDP4 (orbits over 225 minutes, such as GEO). That's fine for the LEO demo satellites, and `Load` rejects deep-space TLEs with a clear error. It re-initialises SGP4 on every propagation call, which is slower. That's acceptable for now and can be optimised if the benchmark shows it matters. The library is a recent AI-assisted port, so its accuracy is **not trusted on its own**: the golden tests against skyfield are the proof.

**Containment:** Only `services/orbit/internal/propagation` imports the library. The use cases depend on the `usecase.Propagator` interface, so swapping libraries again touches one package.

---

## 7. One generic "window finder" for passes and access windows

**What:** `findWindows` steps through time, detects where a yes/no condition changes, and refines each change with bisection. Passes use "elevation ≥ minimum"; imaging access uses "target above the horizon and off-nadir in range". `maximize` (coarse scan, then golden-section search) finds the peak elevation or the smallest off-nadir angle.

**Why:** Both problems have the same shape. One tested algorithm instead of two, and it can be unit-tested with plain functions, without any orbit maths.

**Steps:** 30 s for passes (LEO passes last minutes), 10 s for access (off-nadir changes faster and windows near the edge of the range are short). Refinement to 1 s, which takes 5 halvings from 30 s.

**Known limit:** A window shorter than the step that falls between two samples is missed. There is a test that documents this.

---

## 8. Window edges err on the safe side

**What:** Bisection returns the edge sample that is *inside* the window, not the midpoint of the final interval.

**Why:** The gRPC integration test caught access windows reporting a 14.9° minimum off-nadir for a [15°, 45°] range, because a midpoint edge can sit up to 0.5 s outside. Now a window never includes time that isn't really usable. The cost is up to 1 s of usable time lost at each edge. Golden AOS/LOS stay within 1.4 s of skyfield (limit 5 s).

---

## 9. Imaging geometry in the Earth-fixed frame

**What:** The adapter returns satellite position and velocity in ECEF. Velocity is relative to the rotating Earth (the Earth's rotation is subtracted). Nadir is "towards the Earth's centre". Look side is the sign of `(velocity × line-of-sight) · nadir` (positive = right). Ascending means the Z (north) velocity is positive.

**Why:** The look side relative to the *ground track* needs ground-relative velocity. Doing everything in one frame avoids mixing frames, the most common bug in this domain. A table test checks the sign convention with hand-built cases (northbound satellite, target to the east = right).

**Alternative:** Geodetic nadir (perpendicular to the ellipsoid). The difference is tiny for the ±45° ranges used here.

---

## 10. Satellite ID (NORAD number) is sent as the TLE name over gRPC

**What:** The API sends `Tle{name: "25544"}` and maps results back by ID.

**Why:** Display names aren't unique and can contain anything. IDs make the round trip unambiguous, with no extra proto field needed.

---

## 11. Per-station minimum elevation, grouped calls

**What:** Each station has its own minimum elevation (Svalbard 5°, others 10°). The API groups stations by effective minimum (`max(station, request)`) and makes one orbit call per group, concurrently.

**Why:** The proto has a single `min_elevation_deg` per request. Grouping keeps the contract simple and still respects each station. The race detector caught a shared loop counter in the first version of this code.

---

## 12. Short-lived result cache, window start rounded to 10 minutes

**What:** The API caches orbit results for 5 minutes, keyed by a SHA-256 hash of every input (TLEs, stations, window, parameters). The UI rounds the window start down to 10 minutes.

**Why:** Results are deterministic, so caching is safe. Rounding means visitors in the same 10 minutes hit the same cache entry. The cache is in memory: with several instances each would hold its own copy (Redis would fix that, at the cost of more infrastructure).

---

## 13. Shared in-memory demo state

**What:** One in-memory store shared by all visitors, a "Reset demo" button, and `max-instances 1` for the API on Cloud Run.

**Why:** No database to run or pay for, and the live link is never empty. Anyone can change the demo data, which is acceptable for a demo with a reset button. The `Repository` interface means a PostgreSQL implementation could replace it without touching the use cases.

---

## 14. Greedy planner

**What:** Priority 1 (highest) first, then earliest deadline. For each request, take the first access window where the satellite is free (with a 120 s gap) and a later pass of the same satellite ends before the deadline at a station not held by another satellite. The rejection reason comes from the furthest step reached: no access → satellite busy → no downlink → station conflict.

**Why:** It is fast, deterministic and every decision is explainable to an operator.

**Trade-off:** It's not optimal: an early choice can block a better combination later. Next steps would be a scoring function, local search (swaps), or a constraint solver (OR-Tools CP-SAT) maximising total priority, keeping greedy as the baseline.

**Simplifications:** One downlink pass can carry several images from the same satellite. Power, storage, slew time and data volume aren't modelled.

---

## 15. Deck.gl as a MapLibre overlay

**What:** MapLibre owns the map; Deck.gl layers are added with `MapboxOverlay` as a map control.

**Why:** The first version used `<DeckGL>` as the parent of the map. In testing, the base map rendered as a strip *below* the Deck.gl canvas and covered the time slider. The overlay pattern gives one camera and one container, with no layout fights. The CARTO Positron style needs no API key, and attribution is shown.

---

## 16. Small distroless containers, frontend embedded in the API

**What:** Multi-stage Docker builds. The API image builds the React app and embeds it with `go:embed`. Both final images are `distroless/static:nonroot` (27 MB and 21 MB).

**Why:** One origin for the browser (no CORS), one deploy for the user-facing part, no shell or package manager in production images, fast cold starts.

---

## 17. Orbit service authentication on Cloud Run

**What:** The orbit service is reachable without authentication. It only computes on public data, validates every input, caps request size (100 TLEs, 100 ground points, 8-day window) and stops each request after 10 s.

**Why:** It's the simplest acceptable option for a demo (SPEC 11.4).

**Better option:** Deploy orbit with `--no-allow-unauthenticated`, grant the API's service account `roles/run.invoker`, and have the API attach a Google-signed ID token as gRPC per-RPC credentials. That's about 20 lines of code with `google.golang.org/api/idtoken`, and it's the first thing I'd add for anything beyond a demo.

---

## 18. Rate limiting per client IP

**What:** A token bucket of 20 requests per second (burst 40) per IP, in memory, with idle clients forgotten after 5 minutes. The client IP is the **last** `X-Forwarded-For` entry.

**Why:** It protects the shared demo from one heavy client. Cloud Run's front end appends the real address, and earlier entries can be forged by the client. With more than one instance, each instance limits separately. That's acceptable at `max-instances 1`.

---

## 19. Golden data uses a fixed window

**What:** `tools/reference/generate.py` uses a fixed start (2026-12-11T00:00Z), not "now".

**Why:** Golden files must not change on their own. The window starts just after the snapshot's TLE epochs, where SGP4 is most accurate. Refreshing TLEs means moving the date and regenerating, as one deliberate commit.
