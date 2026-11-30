.PHONY: all build test vet fmt demo run clean

BINARY := bin/eoi-core

all: test build

build:
	go build -o $(BINARY) ./cmd/eoi-core

test:
	go test ./... -count=1

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

demo:
	go run ./cmd/eoi-core demo

run:
	go run ./cmd/eoi-core serve -addr 127.0.0.1:8099

clean:
	rm -rf bin artifacts
