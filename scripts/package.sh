#!/usr/bin/env bash
# Builds a ready-to-run zip for macOS on Apple Silicon: proofbridge, the
# llama-server from scripts/build-llamacpp-macos.sh, start scripts and
# licenses. No model: the user puts one in the models folder.
#
#   VERSION=v0.1.0 ./scripts/package.sh
#
# Inputs:
#   LLAMACPP_DIR   llama.cpp checkout with build/bin/llama-server
#                  (default: third_party/llama.cpp)
#
# Output: dist/packages/proofbridge-<version>-macos-arm64-metal.zip
set -euo pipefail

cd "$(dirname "$0")/.."
VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
LLAMACPP_DIR="${LLAMACPP_DIR:-third_party/llama.cpp}"
BIN="$LLAMACPP_DIR/build/bin/llama-server"

if [ ! -x "$BIN" ]; then
  echo "missing $BIN: run 'make llamacpp-macos' or set LLAMACPP_DIR" >&2
  exit 1
fi
# A build from before -DLLAMA_OPENSSL=OFF, or one from another LLAMACPP_DIR,
# may link Homebrew libraries that other Macs do not have.
LIBS="$(otool -L "$BIN")"
FOREIGN="$(awk 'NR > 1 && /^[[:space:]]/ && $1 !~ /^(\/usr\/lib\/|\/System\/)/ { print $1 }' <<<"$LIBS")"
if [ -n "$FOREIGN" ]; then
  echo "$BIN links libraries outside macOS: run 'make llamacpp-macos' again" >&2
  echo "$FOREIGN" >&2
  exit 1
fi
LLAMACPP_COMMIT="$(git -C "$LLAMACPP_DIR" rev-parse --short HEAD 2>/dev/null || echo unknown)"

OUT=dist/packages
rm -rf "$OUT"
NAME="proofbridge-$VERSION-macos-arm64-metal"
DIR="$OUT/$NAME"
mkdir -p "$DIR/llamacpp" "$DIR/models"

CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "-s -w -X main.version=$VERSION" \
  -o "$DIR/proofbridge" ./cmd/proofbridge
cp "$BIN" "$DIR/llamacpp/llama-server"
cp "$LLAMACPP_DIR/LICENSE" "$DIR/llamacpp/llama.cpp.txt"
cp LICENSE "$DIR/LICENSE.txt"
cp README.md "$DIR/README.md"

cat > "$DIR/start.sh" <<'SH'
#!/bin/sh
# Starts proofbridge with this folder's models and style.md, from anywhere.
# With no arguments it shows the model picker. More flags: ./proofbridge -h
DIR="$(cd "$(dirname "$0")" && pwd)"
exec "$DIR/proofbridge" -models-dir "$DIR/models" -style "$DIR/style.md" "$@"
SH
cat > "$DIR/start-fake.sh" <<'SH'
#!/bin/sh
# Starts proofbridge with the fake engine: no model, a few known typos only.
DIR="$(cd "$(dirname "$0")" && pwd)"
exec "$DIR/proofbridge" -engine fake "$@"
SH

sed -e "s/@VERSION@/$VERSION/" -e "s/@LLAMACPP@/$LLAMACPP_COMMIT/" > "$DIR/README.txt" <<'TXT'
proofbridge @VERSION@
Fixes typos, grammar and missing articles with a local model. Nothing leaves this Mac.
Engine: llama.cpp llama-server, commit @LLAMACPP@ (in the llamacpp folder).

QUICK START
  1. Put a GGUF model in the "models" folder, for example Gemma 3 4B instruct, Q4_K_M.
  2. Run ./start.sh in Terminal, pick the model with the arrow keys, press Enter.
     The header shows "ready" when the model has loaded.
  3. Press f, type a sentence, press Enter to try it.
  No model yet? ./start-fake.sh fixes a few known typos, to test the setup.

HOTKEY
  Set up a Quick Action that runs "<this folder>/proofbridge fix", as README.md
  describes under "Hotkey".

macOS: these binaries are not signed. If macOS blocks them, run in this folder:
    xattr -dr com.apple.quarantine .
TXT

chmod +x "$DIR"/*.sh "$DIR/proofbridge" "$DIR/llamacpp/llama-server"
(cd "$OUT" && zip -qr "$NAME.zip" "$NAME")
echo "Built $OUT/$NAME.zip"
