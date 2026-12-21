VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
DIST    := dist

.PHONY: all test eval build macos macos-app macos-test windows llamacpp-macos package clean

all: test build

test:
	go vet ./...
	go test -race ./...

# How well a running prosemend does on testdata samples in every mode (needs a
# model; see internal/eval). PROSEMEND_URL, PROSEMEND_EVAL_MODES, PROSEMEND_EVAL_OUT.
eval:
	go test -tags eval -count=1 -run TestEval -v ./internal/eval

# Binary for this machine.
build:
	go build -ldflags "$(LDFLAGS)" -o $(DIST)/prosemend ./cmd/prosemend

# Pure Go (CGO_ENABLED=0), so no extra toolchain.
macos:
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/darwin-arm64/prosemend ./cmd/prosemend

# The menu bar app, dist/Prosemend.app, next to dist/prosemend, which it runs.
# Needs Xcode's Command Line Tools (swift).
macos-app: build
	VERSION=$(VERSION) ./scripts/build-macos-app.sh

# The app's tests: its API client, word diff and setup (swift test).
macos-test:
	swift test --package-path macos

# prosemend.exe for Windows, x64 and Arm (cross-compiled, CGO_ENABLED=0).
windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/windows-amd64/prosemend.exe ./cmd/prosemend
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/windows-arm64/prosemend.exe ./cmd/prosemend

# llama.cpp's llama-server with Metal, into third_party/ (needs cmake; ninja optional).
llamacpp-macos:
	./scripts/build-llamacpp-macos.sh

# Ready-to-run zip for macOS on Apple Silicon into dist/packages (see scripts/package.sh).
package:
	VERSION=$(VERSION) ./scripts/package.sh

clean:
	rm -rf $(DIST)
