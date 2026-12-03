# Build llama-server from Source and Ship It

## Status

Accepted, partially superseded by ADR 0008 (Windows packages)

## Context and Problem Statement

[ADR 0001](0001-run-the-model-in-a-llama-server-child-process.md) runs the model in `llama-server`, but leaves open
where that binary comes from. The first README said `brew install llama.cpp`. The author asked why a separate install
was needed and chose to "follow the dreambridge approach": `dreambridge` builds stable-diffusion.cpp's `sd-server`
from source with `make sdcpp-macos`, and its release zips carry `sd-server` next to `dreambridge`.

Decided by olecve on 2026-12-02.

Where does proofbridge get `llama-server` from?

## Decision Drivers

* Self-contained: one folder holds everything that runs
* Same approach as `dreambridge`
* A known llama.cpp version, which can be pinned
* No change to the pure-Go build ([ADR 0002](0002-pure-go-with-bubble-tea.md))

## Considered Options

* Build from source into `third_party/`, and ship the binary in a release zip
* Homebrew's `llama.cpp` package
* Download a prebuilt binary from llama.cpp's GitHub releases

## Decision Outcome

Chosen option: "Build from source into `third_party/`, and ship the binary in a release zip", because it matches
`dreambridge`, keeps the whole tool in one folder, and lets the llama.cpp version be pinned with `LLAMACPP_REF`.

### Consequences

* Good, because `make llamacpp-macos` (`scripts/build-llamacpp-macos.sh`) builds only the `llama-server` target,
  with Metal, and links it statically (`-DBUILD_SHARED_LIBS=OFF`), so it is one file with no `.dylib` files to
  copy.
* Good, because `make package` (`scripts/package.sh`) makes
  `proofbridge-<version>-macos-arm64-metal.zip` with `proofbridge`, `llamacpp/llama-server`, llama.cpp's license,
  start scripts and an empty `models/` folder. `llama.Find` looks in `llamacpp/` next to the binary.
* Good, because Homebrew still works: `llama.Find` falls back to `PATH`.
* Bad, because building needs `git`, `cmake` and the Command Line Tools.
* Bad, because the binaries in the zip are not signed, so macOS may block them until the quarantine flag is
  removed (`README.txt` in the zip says how).

### Confirmation

* `shellcheck` passes on both scripts.
* `scripts/package.sh` was first run with a stand-in `llama-server` script: `start.sh` from the unpacked folder
  showed the bundled `llamacpp/llama-server` in the picker. It was then run with the real build: the zip had the
  expected 11 entries, and its `llama-server` links no Homebrew libraries.
* Both scripts check `otool -L` and fail if `llama-server` links anything outside `/usr/lib` and `/System`, so an
  older build that links OpenSSL is not packaged.
* `make llamacpp-macos` was run on 2026-12-02 (llama.cpp commit `89a6a47`), from a clean build folder. `otool -L`
  lists only `/usr/lib` and `/System` libraries.
* proofbridge started that `llama-server` and reported its exit (`llama-server exited: exit status 1`) for an
  invalid model file.
* Not yet confirmed: `/health` and a correction with a real model.

## Pros and Cons of the Options

### Build from source into `third_party/`, and ship the binary in a release zip

* Good, because it is the `dreambridge` approach.
* Good, because the version is pinned and recorded (`README.txt` names the llama.cpp commit).
* Bad, because the first build takes a few minutes.

### Homebrew's `llama.cpp` package

* Good, because it is one command and Homebrew updates it.
* Bad, because it is a system install outside the project folder, and its version changes under proofbridge.

### Download a prebuilt binary from llama.cpp's GitHub releases

* Good, because no build tools are needed.
* Bad, because the macOS release archive comes with shared libraries that must stay next to the binary, and it
  is an unsigned download that macOS quarantines.

## More Information

* The first real build linked Homebrew's OpenSSL (`/opt/homebrew/opt/openssl@4/lib/libssl.4.dylib`), so the zip
  would have failed on a Mac without that package. The script now passes `-DLLAMA_OPENSSL=OFF`; proofbridge talks
  to `llama-server` over plain HTTP on `127.0.0.1`, so HTTPS is not needed.
* The script also passes `-DLLAMA_USE_PREBUILT_UI=OFF`. With the default (`ON`), the build downloads llama.cpp's
  web chat UI, which proofbridge does not use. Without it the build embeds no UI (`UI: embedded 0 assets`) and
  the binary is 21.9 MB.

* Unlike `dreambridge`, there is no Windows or Intel package and no update script: proofbridge targets Apple
  Silicon Macs only for now.
* Revisit when llama.cpp's static build stops working on macOS, or when a second platform is needed; then compare
  with downloading prebuilt release archives, as `dreambridge` does for Windows.
