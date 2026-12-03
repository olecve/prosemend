VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
DIST    := dist

.PHONY: all test build macos windows llamacpp-macos package clean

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

# proofbridge.exe for Windows, x64 and Arm (cross-compiled, CGO_ENABLED=0).
windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/windows-amd64/proofbridge.exe ./cmd/proofbridge
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/windows-arm64/proofbridge.exe ./cmd/proofbridge

# llama.cpp's llama-server with Metal, into third_party/ (needs cmake; ninja optional).
llamacpp-macos:
	./scripts/build-llamacpp-macos.sh

# Ready-to-run zip for macOS on Apple Silicon into dist/packages (see scripts/package.sh).
package:
	VERSION=$(VERSION) ./scripts/package.sh

clean:
	rm -rf $(DIST)
