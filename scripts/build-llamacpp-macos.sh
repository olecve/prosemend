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
# where proofbridge finds it without flags. It is linked statically, so the
# one file can be copied next to proofbridge (scripts/package.sh does that).
set -euo pipefail

cd "$(dirname "$0")/.."
SRC="${LLAMACPP_DIR:-third_party/llama.cpp}"
REF="${LLAMACPP_REF:-master}"

if [ ! -d "$SRC/.git" ]; then
  git clone --depth 1 --branch master https://github.com/ggml-org/llama.cpp "$SRC"
fi
if [ "$REF" != "master" ]; then
  git -C "$SRC" fetch --depth 1 origin "$REF"
  git -C "$SRC" checkout -q FETCH_HEAD
fi

GENERATOR=()
command -v ninja >/dev/null && GENERATOR=(-G Ninja)

cmake -S "$SRC" -B "$SRC/build" "${GENERATOR[@]}" \
  -DCMAKE_BUILD_TYPE=Release \
  -DBUILD_SHARED_LIBS=OFF \
  -DGGML_METAL=ON \
  -DLLAMA_BUILD_TESTS=OFF
cmake --build "$SRC/build" --config Release --target llama-server

echo
echo "Built $SRC/build/bin/llama-server ($(git -C "$SRC" rev-parse --short HEAD))"
ls -la "$SRC/build/bin/llama-server"
