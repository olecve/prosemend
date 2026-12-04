#!/usr/bin/env bash
# Builds ready-to-run zips: prosemend, a matching llama.cpp llama-server,
# start scripts and licenses. No model: the picker downloads one, or the user
# puts one in the models folder.
#
#   VERSION=v0.1.0 ./scripts/package.sh
#
# Packages:
#   macos-arm64-metal    llama-server from scripts/build-llamacpp-macos.sh
#   windows-x64-vulkan   llama.cpp's prebuilt Windows release (Vulkan: most GPUs)
#   windows-arm64-vulkan the same for Windows on Arm
#
# Inputs:
#   PLATFORMS              which to build (default: "macos windows")
#   LLAMACPP_DIR           llama.cpp checkout with build/bin/llama-server
#                          (default: third_party/llama.cpp)
#   LLAMACPP_WIN_RELEASE   llama.cpp release tag for the Windows builds (default: b12962).
#                          Its zips are downloaded once into dist/cache.
#
# Output: dist/packages/prosemend-<version>-<platform>.zip and SHA256SUMS
set -euo pipefail

cd "$(dirname "$0")/.."
VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
PLATFORMS="${PLATFORMS:-macos windows}"
LLAMACPP_DIR="${LLAMACPP_DIR:-third_party/llama.cpp}"
LLAMACPP_WIN_RELEASE="${LLAMACPP_WIN_RELEASE:-b12962}"

# Build in a staging folder; the previous packages stay until this run has
# built all of the new ones.
FINAL=dist/packages
OUT=dist/packages.tmp
CACHE=dist/cache
rm -rf "$OUT"
mkdir -p "$OUT" "$CACHE"
LDFLAGS="-s -w -X main.version=$VERSION"
PACKAGES=()

# readme <dir> <llama.cpp version> <start command> <fake command> <notes> <update command>
readme() {
  cat > "$1/README.txt" <<TXT
prosemend $VERSION
Fixes typos, grammar and missing articles with a local model. Your texts never leave this computer.
Engine: llama.cpp llama-server $2 (in the llamacpp folder).

QUICK START
  1. Run $3.
  2. Under "Download", pick a model (the first one is the suggested one) and
     press Enter. When it is done, press Enter again to start it. Or put any GGUF
     model in the "models" folder.
     The header shows "ready" when the model has loaded.
  3. Press f, type a sentence, press Enter to try it.
  No model yet? $4 fixes a few known typos, to test the setup.

$5

UPDATE
  To update to the newest release, stop prosemend (q) and run $6.
  Your models, style.md and prompt files stay.

Full guide: README.md in this folder.
TXT
}

# --- macOS -------------------------------------------------------------------
mac_package() {
  local bin="$LLAMACPP_DIR/build/bin/llama-server"
  if [ ! -x "$bin" ]; then
    echo "missing $bin: run 'make llamacpp-macos', set LLAMACPP_DIR, or set PLATFORMS=windows" >&2
    exit 1
  fi
  # A build from before -DLLAMA_OPENSSL=OFF, or one from another LLAMACPP_DIR,
  # may link Homebrew libraries that other Macs do not have.
  local libs foreign
  libs="$(otool -L "$bin")"
  foreign="$(awk 'NR > 1 && /^[[:space:]]/ && $1 !~ /^(\/usr\/lib\/|\/System\/)/ { print $1 }' <<<"$libs")"
  if [ -n "$foreign" ]; then
    echo "$bin links libraries outside macOS: run 'make llamacpp-macos' again" >&2
    echo "$foreign" >&2
    exit 1
  fi
  local commit
  commit="$(git -C "$LLAMACPP_DIR" rev-parse --short HEAD 2>/dev/null || echo unknown)"

  local dir="$OUT/prosemend-$VERSION-macos-arm64-metal"
  mkdir -p "$dir/llamacpp" "$dir/models"
  CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "$LDFLAGS" -o "$dir/prosemend" ./cmd/prosemend
  cp "$bin" "$dir/llamacpp/llama-server"
  cp "$LLAMACPP_DIR/LICENSE" "$dir/llamacpp/llama.cpp.txt"

  cat > "$dir/start.sh" <<'SH'
#!/bin/sh
# Starts prosemend with this folder's models, style.md and prompt files, from anywhere.
# With no arguments it shows the model picker. More flags: ./prosemend -h
DIR="$(cd "$(dirname "$0")" && pwd)"
exec "$DIR/prosemend" -models-dir "$DIR/models" -style "$DIR/style.md" \
  -prompt-fix "$DIR/prompt-fix.md" -prompt-polish "$DIR/prompt-polish.md" "$@"
SH
  cat > "$dir/start-fake.sh" <<'SH'
#!/bin/sh
# Starts prosemend with the fake engine: no model, a few known typos only.
DIR="$(cd "$(dirname "$0")" && pwd)"
exec "$DIR/prosemend" -engine fake "$@"
SH
  readme "$dir" "commit $commit" "./start.sh in Terminal" "./start-fake.sh" \
"HOTKEY
  Set up a Quick Action that runs \"<this folder>/prosemend fix\", as README.md
  describes under \"Hotkey\".

macOS: these binaries are not signed. If macOS blocks them, run in this folder:
    xattr -dr com.apple.quarantine ." "./update.sh in Terminal"
  cp scripts/update.sh "$dir/update.sh"
  chmod +x "$dir"/*.sh "$dir/prosemend" "$dir/llamacpp/llama-server"
  PACKAGES+=("$dir")
}

# --- Windows -----------------------------------------------------------------
# win_package <goarch> <llama.cpp arch>
win_package() {
  local goarch="$1" arch="$2"
  local zip="llama-$LLAMACPP_WIN_RELEASE-bin-win-vulkan-$arch.zip"
  if [ ! -f "$CACHE/$zip" ]; then
    curl -fL -o "$CACHE/$zip.part" \
      "https://github.com/ggml-org/llama.cpp/releases/download/$LLAMACPP_WIN_RELEASE/$zip"
    mv "$CACHE/$zip.part" "$CACHE/$zip"
  fi

  local dir="$OUT/prosemend-$VERSION-windows-$arch-vulkan"
  mkdir -p "$dir/llamacpp" "$dir/models"
  CGO_ENABLED=0 GOOS=windows GOARCH="$goarch" go build -ldflags "$LDFLAGS" -o "$dir/prosemend.exe" ./cmd/prosemend
  # The release zip holds llama-server.exe and the DLLs it needs, which must
  # stay next to it. prosemend looks in llamacpp\ next to itself.
  unzip -q "$CACHE/$zip" -d "$dir/llamacpp"
  if [ ! -f "$dir/llamacpp/llama-server.exe" ]; then
    echo "$zip has no llama-server.exe at its top level; check the release's layout" >&2
    exit 1
  fi
  if [ -f "$LLAMACPP_DIR/LICENSE" ] && [ ! -f "$dir/llamacpp/LICENSE" ]; then
    cp "$LLAMACPP_DIR/LICENSE" "$dir/llamacpp/llama.cpp.txt"
  fi

  # CRLF line endings, so Notepad and cmd.exe read them as Windows files.
  printf '@echo off\r\nrem Starts prosemend with this folder'"'"'s models, style.md and prompt files.\r\nrem With no arguments it shows the model picker. More flags: prosemend.exe -h\r\n"%%~dp0prosemend.exe" -models-dir "%%~dp0models" -style "%%~dp0style.md" -prompt-fix "%%~dp0prompt-fix.md" -prompt-polish "%%~dp0prompt-polish.md" %%*\r\n' > "$dir/start.bat"
  printf '@echo off\r\nrem Starts prosemend with the fake engine: no model, a few known typos only.\r\n"%%~dp0prosemend.exe" -engine fake %%*\r\n' > "$dir/start-fake.bat"
  readme "$dir" "release $LLAMACPP_WIN_RELEASE, Vulkan" "start.bat (double-click it, or run it in a terminal)" "start-fake.bat" \
"HOTKEY
  The Quick Action hotkey is macOS only. \"prosemend.exe fix\" reads a text on
  stdin and prints the corrected text, for scripts and hotkey tools.

GPU
  This build uses Vulkan, which works with most NVIDIA, AMD and Intel GPUs.
  If llama-server fails to start, update the GPU driver.

Windows may warn that these files are not signed: choose \"More info\" and
\"Run anyway\"." "update.bat (double-click it)"
  cp scripts/update.ps1 scripts/update.bat "$dir/"
  unix2dos_file "$dir/README.txt"
  PACKAGES+=("$dir")
}

# unix2dos_file converts a file to CRLF line endings in place.
unix2dos_file() {
  awk '{ sub(/\r$/, ""); printf "%s\r\n", $0 }' "$1" > "$1.tmp" && mv "$1.tmp" "$1"
}

for p in $PLATFORMS; do
  case "$p" in
    macos) mac_package ;;
    windows)
      win_package amd64 x64
      win_package arm64 arm64
      ;;
    *)
      echo "unknown platform $p (want macos or windows)" >&2
      exit 1
      ;;
  esac
done

# --- Shared files ------------------------------------------------------------
for dir in ${PACKAGES[@]+"${PACKAGES[@]}"}; do
  cp README.md "$dir/README.md"
  cp LICENSE "$dir/LICENSE.txt"
  name="$(basename "$dir")"
  (cd "$OUT" && zip -qry "$name.zip" "$name")
done
if [ ${#PACKAGES[@]} -gt 0 ]; then
  (cd "$OUT" && shasum -a 256 ./*.zip | sed 's#  \./#  #' > SHA256SUMS)
fi

rm -rf "$FINAL"
mv "$OUT" "$FINAL"
for dir in ${PACKAGES[@]+"${PACKAGES[@]}"}; do
  echo "Built $FINAL/$(basename "$dir").zip"
done
