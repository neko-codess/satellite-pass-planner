# Satellite Pass Planner

A geospatial planning tool with a Go microservice backend and an interactive React front end. It shows where satellites fly, when they can talk to ground stations, and when they can image a target.

> Work in progress. See [SPEC.md](SPEC.md) for the full brief and [docs/DECISIONS.md](docs/DECISIONS.md) for design decisions.

## Running locally

```bash
make gen    # regenerate gRPC code from proto/ (needs buf)
make test   # Go tests with the race detector
```
