.PHONY: help gen lint test test-go test-web bench golden web build run dev docker up down e2e refresh-tles

help: ## list targets
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

gen: ## regenerate Go code from proto/ (needs buf)
	buf lint
	buf generate

lint: ## static checks (Go vet + ESLint + TypeScript)
	go vet ./...
	cd web && npx eslint . && npx tsc -b --noEmit

test: test-go test-web ## all unit, integration and golden tests

test-go: ## Go tests with the race detector
	go test -race ./...

test-web: ## frontend component and unit tests
	cd web && npx vitest run

bench: ## sequential vs concurrent pass-finding benchmark
	go test -run='^$$' -bench=FindPasses -benchmem ./services/orbit/...

golden: ## regenerate skyfield reference data (Python venv in tools/reference)
	tools/reference/.venv/bin/python tools/reference/generate.py

web: ## build the React app and copy it into the API for go:embed
	cd web && npm ci --no-audit --no-fund && npm run build
	rm -rf services/api/internal/web/dist/assets services/api/internal/web/dist/index.html
	cp -R web/dist/. services/api/internal/web/dist/

build: web ## build both Go binaries into bin/
	go build -o bin/orbit ./services/orbit/cmd/orbit
	go build -o bin/api ./services/api/cmd/api

run: build ## run both services locally (http://localhost:8080)
	@trap 'kill 0' INT TERM; \
	PORT=50051 ./bin/orbit & \
	PORT=8080 ORBIT_ADDR=localhost:50051 ./bin/api & \
	wait

dev: ## orbit + api + Vite dev server with hot reload (http://localhost:5173)
	@trap 'kill 0' INT TERM; \
	PORT=50051 go run ./services/orbit/cmd/orbit & \
	PORT=8080 ORBIT_ADDR=localhost:50051 go run ./services/api/cmd/api & \
	cd web && npx vite & \
	wait

up: ## production containers via docker compose (http://localhost:8080)
	docker compose up --build -d

down:
	docker compose down

e2e: ## Playwright tests against a running app (BASE_URL, default :8080)
	cd web && npx playwright test

refresh-tles: ## fetch fresh demo TLEs from CelesTrak, then regenerate golden data
	@for id in 25544 39634 40697 42063 39084 49260; do \
	  curl -sf "https://celestrak.org/NORAD/elements/gp.php?CATNR=$$id&FORMAT=TLE"; \
	done | sed 's/[[:space:]]*$$//' > data/demo-tles.txt.new && mv data/demo-tles.txt.new data/demo-tles.txt
	@echo "Updated data/demo-tles.txt. Update START in tools/reference/generate.py, then run: make golden && make test-go"
