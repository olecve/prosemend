# CLAUDE.md

prosemend fixes typos, grammar and missing articles with a local model on macOS. It starts llama.cpp's
`llama-server` as a child process and serves a small HTTP API on `127.0.0.1`; `prosemend fix|polish` is a stdin to
stdout client that a macOS Quick Action calls. `macos/` is a Swift menu bar app that runs the server and opens a panel
for the selected text (ADR 0018). The design follows the sibling project `dreambridge`.

User-facing docs are in `README.md`; keep it up to date when behavior, flags or setup steps change. Decisions are in
`docs/adr/` (MADR 4.0): add a new record for a new architectural decision, and never rewrite an Accepted one —
supersede it.

## Commands

```sh
make test      # go vet + go test -race ./...  (run before every commit)
make eval      # a running prosemend with a model against internal/eval samples (run before and after a prompt change)
make build     # dist/prosemend
make llamacpp-macos  # clone + build llama.cpp's llama-server with Metal into third_party/
make windows   # dist/windows-{amd64,arm64}/prosemend.exe
make package   # dist/packages/*.zip: macOS (needs make llamacpp-macos) and Windows (downloads llama.cpp's release once)
make macos-test  # swift test in macos/ (run before a commit that touches macos/)
make macos-app   # dist/Prosemend.app (Swift, Xcode's Command Line Tools)
./dist/prosemend -engine fake   # run locally, no model needed
```

## Layout

| Path | What |
|---|---|
| `cmd/prosemend` | Flags, `fix`/`polish` client commands, `-plain` mode; `bridge` owns the `engine.Switch` and the llama-server process and implements `tui.Backend` |
| `internal/server` | The HTTP API: `/<mode>` (`/fix`, `/polish` …), `/explain` (why each change; not a mode), `/health`, the fix rewrite guard, the warnings about rewrites, `Event`s for the TUI |
| `internal/client` | Calls a running server |
| `internal/engine` | `Engine` interface, `Fake`, `Llama` (llama-server's `/v1/chat/completions`), `Switch`, prompts and examples (`prompt.go`), `PromptFiles` (edited prompts and the user's own modes, ADR 0013) |
| `internal/download` | Model downloads, ported from `dreambridge`: resume via `.part` files, retries, stall timeout, `HF_TOKEN` |
| `internal/llama` | Finds, starts and stops `llama-server`; keeps its output tail |
| `internal/eval` | Checks for model answers (answered the text, added a greeting, warnings, shorter, more formal) and the `make eval` run, behind the `eval` build tag |
| `internal/textdiff` | Word diff, `ChangeRatio` (typo fixes do not count as rewrites), `MeaningChange` (guards `fix`), `Warnings` (the other modes) and `Edits` (the changes `/explain` explains) |
| `.github/workflows/` | `ci.yml` (tests on Linux/Windows, binary artifacts), `release.yml` (Windows zips on a `v*` tag; pin `LLAMACPP_RELEASE`). No macOS runners (long queues): `make test` locally before pushing |
| `scripts/` | `build-llamacpp-macos.sh` (static Metal build of `llama-server`), `package.sh` (macOS arm64 and Windows x64/arm64 zips), `update.sh`/`update.ps1`/`update.bat` (self-update scripts shipped in the zips; `update_test.go` runs them against a fake GitHub, ADR 0010) |
| `internal/tui` | Bubble Tea UI: model picker (download catalog in `catalog.go`) and dashboard; `State` collects events, logs and status |
| `macos/` | Swift package: `ProsemendKit` (API client, word diff, setup, Why lines; tested with `swift test`) and `Prosemend` (the menu bar app: `Supervisor` runs `prosemend -plain -engine last`, `HotKey`, `Selection` (Copy and Paste in the front app), `Panel`). Built into `dist/Prosemend.app` by `scripts/build-macos-app.sh` |

## Rules

- **Windows:** keep it building (`make windows`, `GOOS=windows go vet ./...`). OS-specific code goes in
  `_windows.go` / `_other.go` files, as in `internal/llama/child_*.go`.
- **Dependencies:** Bubble Tea v2, Bubbles v2 (the text area), Lip Gloss v2, `x/ansi` and `atotto/clipboard` for the
  terminal UI only (ADR 0002, 0012). Everything else uses the standard library. All dependencies must be pure Go (`CGO_ENABLED=0`).
- **Privacy:** listen on `127.0.0.1` only. Never log the texts people correct; only the TUI and the Mac app's panel
  show them, from memory. The Mac app puts the clipboard back after Copy and Paste.
  Requests that carry a text never follow redirects, each `llama-server` gets a fresh `--api-key` and an
  environment without `LLAMA_ARG_*` (log file, verbosity, slot saving), and errors from
  `llama-server` are cut to one short line before they are logged.
- **Never lose text:** the `fix`/`polish` client prints the input unchanged on any failure. `fix` keeps the input
  when the answer rewrites too much (ADR 0004).
- **Network:** the only outgoing requests from prosemend are model downloads the user starts in the picker (ADR 0007);
  the update scripts reach GitHub only when the user runs them (ADR 0010). The
  texts people correct never leave the machine.
- **Catalog entries** in `internal/tui/catalog.go` must be public, ungated GGUF files that `llama-server` loads.
  Check the URL and exact size with `curl -sIL` before adding one.
- **Tests:** every package has tests; HTTP behavior through `httptest`; llama-server through a mock server or the
  test binary acting as a fake server. Keep tests model-free. Test the UI by calling `Update` with messages and
  checking `View().Content`.
- **No model files in the repo.** `dist/`, `third_party/`, `models/`, `*.gguf`, `style.md`, `prompt-*.md` are ignored.

## Commits

- Commit in small logical groups with clear messages: an imperative subject, and a body that explains why.
- **No AI attribution anywhere:** no `Co-Authored-By` trailers, no "Generated with Claude Code" lines in commits,
  PRs, docs or code.
