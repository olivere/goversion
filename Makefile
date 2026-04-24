.PHONY: install setup build test lint clean

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

install:
	go install -trimpath -ldflags='$(LDFLAGS)' ./cmd/goversion

setup:
	go mod download

build:
	mkdir -p bin
	go build -trimpath -ldflags='$(LDFLAGS)' -o bin/goversion ./cmd/goversion

test:
	go test -race ./...

lint:
	go vet ./...
	@command -v staticcheck >/dev/null 2>&1 && staticcheck ./... || echo "staticcheck not installed; skipping"

clean:
	rm -rf bin
