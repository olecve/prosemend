#!/usr/bin/env bash
# Builds llama.cpp's llama-server for macOS on Apple Silicon, with Metal.
#
#   ./scripts/build-llamacpp-macos.sh                     # latest master
#   LLAMACPP_REF=<tag or commit> ./scripts/...            # a specific revision
#   LLAMACPP_DIR=<path> ./scripts/...                     # checkout location
#
# Needs: git, cmake, Apple clang (Command Line Tools). Xcode is not needed:
# ggml embeds the Metal shader source and compiles it at startup.
#
# Output: $LLAMACPP_DIR/build/bin/llama-server (default third_party/llama.cpp),
# where proofbridge finds it without flags. It is linked statically and
# without OpenSSL (proofbridge talks to it over plain HTTP on 127.0.0.1), so
# it needs only macOS system libraries and the one file can be copied next to
# proofbridge (scripts/package.sh does that). The prebuilt web chat UI is not
# fetched: proofbridge does not use it.
set -euo pipefail

cd "$(dirname "$0")/.."
SRC="${LLAMACPP_DIR:-third_party/llama.cpp}"
REF="${LLAMACPP_REF:-master}"

if [ ! -d "$SRC/.git" ]; then
  git clone --depth 1 --branch master https://github.com/ggml-org/llama.cpp "$SRC"
fi
# Always fetch, so a rerun picks up the latest master and a run without
# LLAMACPP_REF does not stay on a revision pinned earlier.
git -C "$SRC" fetch --depth 1 origin "$REF"
git -C "$SRC" checkout -q FETCH_HEAD

GENERATOR=()
command -v ninja >/dev/null && GENERATOR=(-G Ninja)

# ${GENERATOR[@]+...}: macOS's Bash 3.2 treats an empty array as unset
# under set -u.
cmake -S "$SRC" -B "$SRC/build" ${GENERATOR[@]+"${GENERATOR[@]}"} \
  -DCMAKE_BUILD_TYPE=Release \
  -DBUILD_SHARED_LIBS=OFF \
  -DGGML_METAL=ON \
  -DLLAMA_BUILD_TESTS=OFF \
  -DLLAMA_OPENSSL=OFF \
  -DLLAMA_USE_PREBUILT_UI=OFF
cmake --build "$SRC/build" --config Release --target llama-server

# Anything outside /usr/lib and /System makes the binary depend on this Mac.
# otool runs on its own line so that set -e stops the script if it fails.
LIBS="$(otool -L "$SRC/build/bin/llama-server")"
FOREIGN="$(awk 'NR > 1 && /^[[:space:]]/ && $1 !~ /^(\/usr\/lib\/|\/System\/)/ { print $1 }' <<<"$LIBS")"
if [ -n "$FOREIGN" ]; then
  echo "error: llama-server links libraries outside macOS:" >&2
  echo "$FOREIGN" >&2
  exit 1
fi

echo
echo "Built $SRC/build/bin/llama-server ($(git -C "$SRC" rev-parse --short HEAD))"
ls -la "$SRC/build/bin/llama-server"
