.PHONY: gen lint test bench golden

## gen: regenerate Go code from proto/ (needs buf)
gen:
	buf lint
	buf generate

## lint: static checks
lint:
	go vet ./...

## test: all Go tests with the race detector
test:
	go test -race ./...

## bench: concurrency benchmark for the orbit service
bench:
	go test -run=^$$ -bench=. -benchmem ./services/orbit/...

## golden: regenerate reference data with skyfield (Python)
golden:
	tools/reference/.venv/bin/python tools/reference/generate.py
