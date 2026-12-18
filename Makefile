GO ?= go
BIN ?= bin/mica

.PHONY: build test test-race vet fmt fmt-check bench run play docker clean

build:
	$(GO) build -trimpath -ldflags="-s -w" -o $(BIN) ./cmd/mica

test:
	$(GO) test -count=1 ./...

test-race:
	$(GO) test -race -count=1 ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

fmt-check:
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed in:"; gofmt -l .; exit 1)

bench:
	$(GO) test -run '^$$' -bench=. -benchmem -benchtime=3x -count=3 ./internal/engine/

run: build
	$(BIN) run examples/fib.mica

play: build
	$(BIN) play --addr 127.0.0.1:8090

docker:
	docker compose up --build

clean:
	rm -rf bin dist
