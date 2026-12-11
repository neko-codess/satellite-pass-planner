# Chat history and handoff

A summary of the first planning and setup session (2026-12-09), for continuing the work in a new Claude Code session opened in this folder.

---

## 1. The developer's goal

- Build the Satellite Pass Planner described in [SPEC.md](../SPEC.md) from scratch.
- **Understand every technical and theoretical part** and be interview-ready for it within **2 to 3 days**.
- Put it on a **personal GitHub account**, separate from the company account. **This is postponed.** The developer said: "keep the GitHub connection for later; right now I just want to start building and learn at each step for the interview."

## 2. How to work with the developer (from SPEC.md section 0 and this chat)

- Teach at every step. After each phase, explain what was built in simple language, ask **5 interview-style questions**, and correct the answers. Do not move on until the developer can explain the current phase.
- **The developer writes these parts**; Claude guides, reviews and explains:
  - the errgroup concurrency code (SPEC 6.3),
  - the pass-finding algorithm (SPEC 6.4),
  - the first Go table-driven test and the first React component test.
- Claude may scaffold the plumbing (wrappers, handlers, UI), but the developer must read every line before it is committed.
- Make small commits with clear messages, e.g. `feat(orbit): add bisection refinement`.
- Correctness over features: orbit results must be checked against skyfield golden data.
- Record every non-obvious choice in [DECISIONS.md](DECISIONS.md).

## 3. The agreed plan: an interview MVP in 3 days

The full spec is about two weeks of evening work, so the scope was cut. The developer agreed to this plan.

**Keep:** both Go services connected by gRPC; the pass finder and errgroup concurrency (written by the developer); golden tests against skyfield; the REST API; React with the map, pass table and D3 timeline; docker compose; CI; a Cloud Run deploy.

**Defer:** the Phase 6 planner (only if ahead on Day 3); live CelesTrak fetch (use the snapshot file only); rate limiting and caching; most Playwright tests (keep 1); all Stretch items.

| Day | Content |
|---|---|
| **Day 1: orbit core** | Domain lesson → repo skeleton → SGP4 propagator wrapper with tests (radians/degrees, longitude normalisation, km) → **pass finder (developer)** → skyfield golden script and golden tests → **errgroup fan-out and benchmark (developer)** → checkpoint questions. Done when golden tests pass (AOS/LOS within 5 s, max elevation within 0.1°) and benchmark numbers are recorded. |
| **Day 2: full stack** | gRPC server with deadlines and a bufconn test → API service (memory repo, REST, gRPC client behind an interface, middleware, demo scenario) → access windows (off-nadir, look side, ascending) → React (layout, Deck.gl map with antimeridian split, time slider, pass table, shared selection) → D3 timeline with conflicts → checkpoint. Done when `docker compose up` gives a working demo. |
| **Day 3: proof, deploy, prep** | Vitest and MSW component tests (developer writes the first) plus 1 Playwright test → GitHub Actions CI → Cloud Run (time-boxed to 2 hours; fall back to a single-container host) → README and DECISIONS (8 or more entries) → check ISS passes over Tokyo by hand against a public site → mock interview (SPEC section 16) and rehearse the 3-minute demo twice. Optional: a slim greedy planner. |

## 4. Personal GitHub setup (for later, not done yet)

- Check the company policy on building personal projects on a company machine (this may be a work laptop).
- Create a separate SSH key (`~/.ssh/id_ed25519_personal`) and a `Host github-personal` entry in `~/.ssh/config` with `IdentitiesOnly yes`.
- Use the remote `git@github-personal:<user>/satellite-pass-planner.git`.
- Before the first push, check `git log --format='%an <%ae>'` and make sure no work email appears.
- When the GitHub username is known, rename the Go module from `satellite-pass-planner` to `github.com/<user>/satellite-pass-planner`: run `go mod edit -module`, update `go_package` in the proto, then run `make gen` and fix the imports.

## 5. What has been done (Phase 0)

The environment on this Mac:
- Already installed: Go 1.27, Node 26, Docker, git.
- Installed in this session: `buf` 1.76 (via Homebrew), and a Python venv at `tools/reference/.venv` with skyfield 1.55.
- Not installed: `gcloud` (needed on Day 3).

Files created:

| File | Purpose |
|---|---|
| `SPEC.md` | Copied from ~/Downloads |
| `proto/orbit/v1/orbit.proto` | gRPC contract: ComputeTracks, FindPasses, FindAccess. Adds `clipped_start` / `clipped_end` to `Pass` (not in the spec sketch). |
| `buf.yaml`, `buf.gen.yaml` | buf v2 config; uses the remote plugins `protocolbuffers/go` and `grpc/go` |
| `gen/go/orbit/v1/*.pb.go` | Generated code, committed on purpose |
| `go.mod` | One root module named `satellite-pass-planner`; grpc v1.85, protobuf v1.36 |
| `Makefile` | `gen`, `lint`, `test` (-race), `bench`, `golden` |
| `.gitignore` | Go, node, Python venv, OS files |
| `.github/workflows/ci.yml` | Go job: vet and `go test -race` |
| `docs/DECISIONS.md` | 5 entries: two services; one Go module; generated code committed; stateless requests carry TLEs; clipped-pass flags |
| `README.md` | Stub |
| Empty folders | `services/orbit/cmd/orbit`, `services/api/cmd/api`, `web`, `data`, `tools/reference` |

Verified: `buf lint`, `buf generate`, `go build ./...`, `go vet ./...` and `make test` all pass.

## 6. Open items (start here)

1. **Nothing has been committed yet.** The repo has no git identity. The developer needs to run this in the project folder (it applies to this repo only):
   `git config user.name "..."` and `git config user.email "<personal email>"`.
   After that, make the first commit, e.g. `chore: scaffold repo with proto contract, buf, Makefile and CI`.
2. **Phase 0 checkpoint questions were asked but not answered yet.** Wait for the developer's answers and correct them:
   1. Why can't you use a 3-week-old TLE to plan tomorrow's passes accurately?
   2. Why does the proto use `google.protobuf.Timestamp` instead of a string?
   3. If you got the time wrong by 10 seconds when converting to Earth-fixed coordinates, roughly how big would the position error on the ground be, and why? (Expected: about 4.6 km at the equator, because the Earth turns about 0.46 km/s there.)
   4. Why does the orbit service receive the TLEs in every request instead of storing them?
   5. Why commit generated code? What's one downside?
3. **Next step after that: Phase 1.**
   - Claude scaffolds the `Propagator` interface and the go-satellite adapter, with tests.
   - Then the developer writes the pass finder (30 s stepping, crossing detection, bisection to 1 s, max elevation, clipped edges) while Claude guides.

## 7. Domain lesson already given

The developer has been taught these ideas:
- **TLE and epoch**, and why a TLE degrades over time (mainly atmospheric drag that is hard to model).
- **SGP4:** about 1 km accurate near the epoch, growing a few km per day. It must be used with TLEs because the TLE was fitted using the same model.
- **TEME vs ECEF:** they are related by a rotation through sidereal time (GMST). Time bugs become position bugs.
- **Elevation, passes, AOS/LOS**, and why the minimum elevation is above 0°.
- **Off-nadir angle**, and why it limits imaging (the image gets distorted and the signal passes through more atmosphere).

## 8. Status update (2026-12-11)

The developer asked Claude to build the whole project in one day and make the decisions, including the parts originally reserved for the developer (pass finder, errgroup code). Done and pushed to `neko-codess/satellite-pass-planner`, CI green:

- Orbit service: window finder (step + bisection), passes, imaging access, tracks, errgroup fan-out, gRPC server, golden tests vs skyfield, benchmark.
- API service: REST, memory repo, gRPC client, CelesTrak with snapshot fallback, cache, middleware, greedy planner.
- Frontend: map (Deck.gl overlay on MapLibre), D3 timeline with conflicts, tables, forms, plan view; Vitest + MSW and Playwright tests.
- Docker compose, CI (Go, web, e2e), Cloud Run script (`deploy/cloudrun.sh`), README and 19 decision records.

Open: deploy to Cloud Run (needs `gcloud` and the developer's Google account); check ISS passes by hand against a public site; the developer needs to study the code before technical interviews (HR interview on 2026-12-14 first).
