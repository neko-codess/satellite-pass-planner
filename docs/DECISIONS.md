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
