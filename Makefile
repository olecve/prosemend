VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
DIST    := dist

.PHONY: all test build macos clean

all: test build

test:
	go vet ./...
	go test -race ./...

# Binary for this machine.
build:
	go build -ldflags "$(LDFLAGS)" -o $(DIST)/proofbridge ./cmd/proofbridge

# Pure Go (CGO_ENABLED=0), so no extra toolchain.
macos:
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/darwin-arm64/proofbridge ./cmd/proofbridge

clean:
	rm -rf $(DIST)
