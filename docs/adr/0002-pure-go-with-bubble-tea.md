# Pure Go with a Bubble Tea Terminal UI

## Status

Accepted

## Context and Problem Statement

proofbridge needs a small program that manages the model process ([ADR 0001](0001-run-the-model-in-a-llama-server-child-process.md)),
serves a local API, and shows what it is doing: which model runs, recent corrections, and what changed. The author
asked for "something similar to `dreambridge`", which is a pure-Go program with a Bubble Tea v2 terminal UI.

Decided by olecve on 2026-12-02.

What language and UI should proofbridge use?

## Decision Drivers

* Same stack and conventions as `dreambridge`, so knowledge and code patterns carry over
* One static binary, no runtime to install
* A UI that shows status, recent corrections and word diffs
* UI testable without a terminal

## Considered Options

* Go with Bubble Tea v2 and Lip Gloss v2, pure Go
* Swift menu-bar app
* Python script with a terminal UI

## Decision Outcome

Chosen option: "Go with Bubble Tea v2 and Lip Gloss v2, pure Go", because it matches `dreambridge`, builds one static
binary with `CGO_ENABLED=0`, and its UI is tested by sending messages to `Update` and reading `View`.

### Consequences

* Good, because the only dependencies are Bubble Tea v2, Lip Gloss v2 and `x/ansi`, the same versions as
  `dreambridge`. Everything else is the standard library.
* Good, because the TUI talks to the program only through the `tui.Backend` interface and reads `tui.State`, so
  tests use a fake backend.
* Bad, because a terminal UI has no global hotkey. That part is solved outside the program
  ([ADR 0003](0003-hotkey-through-a-macos-quick-action.md)).
* Bad, because proofbridge has to be started in a terminal and kept open, unlike a menu-bar app.

### Confirmation

* `make test` passes with `go vet` and `go test -race ./...`.
* `internal/tui/app_test.go` covers the picker, the try-it box, paste, failure display and the rejected-fix view.

## Pros and Cons of the Options

### Go with Bubble Tea v2 and Lip Gloss v2, pure Go

* Good, because it is the `dreambridge` stack.
* Good, because cross-compiling needs no extra toolchain.
* Bad, because it lives in a terminal window.

### Swift menu-bar app

* Good, because it could register a global hotkey and live in the menu bar.
* Bad, because it is a different stack from `dreambridge`, needs Xcode, and is harder to test.

### Python script with a terminal UI

* Good, because it is quick to write.
* Bad, because it needs a Python environment, which is not "self contained".

## More Information

* Revisit when keeping a terminal window open becomes a real annoyance; a small Swift menu-bar wrapper could then
  start the same binary with `-plain` and call the same API.
