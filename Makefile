VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build install test lint golden check clean

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/spofcheck ./cmd/spofcheck

# Install into Go's bin directory ($GOBIN, or $(go env GOPATH)/bin), which is
# where `go install` puts every Go tool. Put that directory on your PATH once.
install:
	CGO_ENABLED=0 go install -trimpath -ldflags "$(LDFLAGS)" ./cmd/spofcheck

test:
	go test ./... -race

lint:
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed on:"; gofmt -l .; exit 1; }
	go vet ./...
	staticcheck ./...

# Regenerate the golden output files. Always read the diff before committing.
golden:
	go test ./internal/cli -run TestGolden -update
	git --no-pager diff --stat -- testdata/golden

check: lint test

clean:
	rm -rf bin
