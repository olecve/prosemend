# Ship Windows Packages with Prebuilt llama-server

## Status

Accepted

## Context and Problem Statement

[ADR 0006](0006-build-llama-server-from-source-and-ship-it.md) builds `llama-server` from source and ships it in a
macOS zip, and says there is no Windows package. The author then asked for Windows binaries ("could you build the
win binaries") and to "continue with windows migration". proofbridge itself cross-compiles to Windows without
extra tools (pure Go, [ADR 0002](0002-pure-go-with-bubble-tea.md)), but `llama-server.exe` is C++ and cannot be
built for Windows on a Mac with the tools this project uses.

`dreambridge` solves the same problem by downloading stable-diffusion.cpp's prebuilt Windows release in its package
script.

This partially supersedes ADR 0006: the macOS part still stands.

Decided by olecve on 2026-12-03.

Where does the Windows package get `llama-server.exe` from?

## Decision Drivers

* A Windows zip that runs after unzipping, with nothing else to install
* Works on most Windows GPUs
* Builds on the author's Mac
* A pinned, known llama.cpp version

## Considered Options

* llama.cpp's prebuilt Vulkan release, pinned, downloaded by the package script
* Build `llama-server.exe` on Windows (or in Windows CI)
* No Windows package: users get `llama-server.exe` themselves

## Decision Outcome

Chosen option: "llama.cpp's prebuilt Vulkan release, pinned, downloaded by the package script", because it builds
on the Mac, matches `dreambridge`, and Vulkan runs on NVIDIA, AMD and Intel GPUs alike.

### Consequences

* Good, because `make package` builds `proofbridge-<version>-windows-x64-vulkan.zip` and
  `…-windows-arm64-vulkan.zip`: `proofbridge.exe`, `llamacpp\llama-server.exe` with its DLLs, `start.bat`,
  `start-fake.bat`, a CRLF `README.txt`, and an empty `models\` folder.
* Good, because the release is pinned (`LLAMACPP_WIN_RELEASE`, default `b12962`, published 2026-12-03) and cached
  in `dist/cache/`, so repeated runs do not download it again.
* Good, because on Windows proofbridge puts `llama-server.exe` in a job object (ported from `dreambridge`), so it
  ends when proofbridge ends, even after a crash.
* Bad, because the Windows `llama-server` is llama.cpp's own build, a different commit from the macOS source
  build (`89a6a47`), and it is not checked for libraries the way the macOS build is.
* Bad, because the zips are not signed, so Windows SmartScreen warns on first run.

### Confirmation

* `make windows` cross-compiles `proofbridge.exe` for x64 and Arm; `GOOS=windows go vet ./...` passes, and the
  Windows-only job object test compiles (`GOOS=windows go test -c ./internal/llama`).
* `scripts/package.sh` was run with stand-in release zips in `dist/cache/`: both Windows zips had the expected
  files, `proofbridge.exe` was a PE32+ x86-64 or Aarch64 executable, and `start.bat` had CRLF line endings.
* The release's asset names and sizes were read with `gh release view b12962 -R ggml-org/llama.cpp`:
  `llama-b12962-bin-win-vulkan-x64.zip` (38,595,175 bytes) and `…-arm64.zip` (26,093,141 bytes).
* Not yet confirmed: a run on a real Windows machine, and that the real release zip has `llama-server.exe` at its
  top level (the script fails with a clear message if it does not).

## Pros and Cons of the Options

### llama.cpp's prebuilt Vulkan release, pinned, downloaded by the package script

* Good, because it needs no Windows machine or compiler.
* Bad, because it trusts llama.cpp's build.

### Build `llama-server.exe` on Windows (or in Windows CI)

* Good, because it would be the same commit and settings as the macOS build.
* Bad, because it needs a Windows machine or a CI setup this project does not have yet.

### No Windows package

* Good, because it needs no work.
* Bad, because Windows users would have to find and match a `llama-server.exe` themselves.

## More Information

* `scripts/package.sh` (`win_package`), `internal/llama/child_windows.go`, `internal/llama/process.go` (`binaryName`)
* The Quick Action hotkey (ADR 0003) is macOS only; on Windows, `proofbridge.exe fix` works from scripts and
  hotkey tools.
* Revisit when the project gets CI: build `llama-server.exe` there from the same commit as the macOS build.
