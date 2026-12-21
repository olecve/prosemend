# A Native macOS App That Runs the Server and Opens a Panel

## Status

Accepted

## Context and Problem Statement

The Quick Action ([ADR 0003](0003-hotkey-through-a-macos-quick-action.md)) replaces the selected text without
showing what changed. A refused fix or a warning goes to stderr, which nobody sees. Each mode needs its own Quick
Action and key, and prosemend must run in a terminal for any of them to work.

prosemend itself is pure Go with no cgo ([ADR 0002](0002-pure-go-with-bubble-tea.md)), so it cannot register a
global hotkey, show a window over other apps, or press Copy and Paste in them.

Asked for by olecve on 2026-12-21 ("maybe we can build a small UI for macos", then "it can be the app which is
orchestrating server, etc... so it can be the entry point"). The options below are the ones compared in that
conversation.

How does a Mac user see and choose a correction where they write, without a terminal?

## Decision Drivers

* Show the result as a diff, with refused fixes and warnings, before it replaces anything
* Try another mode on the same text without another key
* No terminal needed day to day: the app is the entry point and runs the server
* Keep the Go program pure Go, and keep the text on the machine and out of logs

## Considered Options

* Swift app in `macos/`, a client of the local HTTP API, that runs `prosemend -plain`
* Go app with a native toolkit (Fyne, Wails, darwinkit)
* A web page served by prosemend on `127.0.0.1`
* A Shortcuts workflow around `prosemend <mode>`

## Decision Outcome

Chosen option: "Swift app in `macos/`", because only native code gets a global hotkey and a floating panel that
takes keys without taking the focus from the app being written in, and the Go program needs no change beyond
`-engine last` to be run by it.

### Consequences

* Good, because the app is one more client of the API, like the Quick Action and the dashboard. The Go program stays
  pure Go and builds for Windows as before.
* Good, because the app starts `prosemend -plain -engine last` from the folder it is in (or the one set in its
  settings) and stops it on quit; when a server already answers on the port, like the dashboard in a terminal, it
  uses that one. "Open the Dashboard in Terminal" stops its server so the dashboard can take the port, and the app
  starts it again when the dashboard quits.
* Good, because the panel shows the result as a word diff, the modes on `f p s g t` as in the dashboard, refused
  fixes and warnings, and Why, and nothing changes until Enter.
* Bad, because reading and replacing the selection works through the app's own Copy and Paste, as in other tools of
  this kind. That needs the Accessibility permission, and the selected text passes through the clipboard: the app
  puts the old clipboard back, and marks the text it pastes so clipboard managers that follow nspasteboard.org skip
  it, but a clipboard manager may still see the copied selection.
* Bad, because there is a second language and toolchain (Swift, Xcode's Command Line Tools), and no CI for it, as
  there are no macOS runners: `make macos-test` and `make macos-app` run locally.
* Bad, because the app is signed ad hoc. macOS asks for the Accessibility permission again after each build, and an
  app downloaded from the internet needs right-click, Open. `SIGN_IDENTITY` signs with a certificate instead.

### Confirmation

* `swift test --package-path macos` (`make macos-test`) checks the API client (the request, error messages, health,
  no redirects), the word diff, the change count, finding the prosemend folder, and splitting Why into lines.
* `cmd/prosemend/main_test.go` checks `-engine last`.
* Checked by hand on 2026-12-21: the app uses a running dashboard's server and starts none; with no server on its
  port it starts `prosemend -plain -engine last`, which answers, and on quit both prosemend and its llama-server
  end. `Prosemend --render out.png` draws the panel with a made-up text.
* Not yet confirmed: the hotkey, Copy and Paste in real apps with the Accessibility permission granted.

## Pros and Cons of the Options

### Swift app in `macos/`, a client of the local HTTP API

* Good, because SwiftUI and AppKit give a native panel, a menu bar item and Carbon hot keys, which need no
  permission.
* Good, because the API already has everything the panel needs: `/<mode>`, `/explain` and `/health`.
* Bad, because of the second toolchain and the signing above.

### Go app with a native toolkit (Fyne, Wails, darwinkit)

* Good, because it would be one language.
* Bad, because they all need cgo, against [ADR 0002](0002-pure-go-with-bubble-tea.md), and Wails is a web view;
  none of them makes a panel that takes keys without taking the focus.

### A web page served by prosemend on `127.0.0.1`

* Good, because it is pure Go and works on Windows too.
* Bad, because a browser tab cannot have a global hotkey or replace text in another app.

### A Shortcuts workflow around `prosemend <mode>`

* Good, because it needs no new code: a Shortcut can ask for a mode and show a notification.
* Bad, because it cannot show a diff, try another mode on the same text, or explain changes.

## More Information

* The Quick Action ([ADR 0003](0003-hotkey-through-a-macos-quick-action.md)) stays: it needs no permission and works
  with the app's server as with the dashboard's.
* The app is step 1 of the macOS UI: the panel and a small menu. Choosing a model in the app needs API endpoints to
  list and switch models, which do not exist yet; until then the dashboard chooses it, and `-engine last` starts it.
* Revisit when the Accessibility permission or the clipboard round trip fails in apps used daily; then try reading
  the selection through the Accessibility API (`AXSelectedText`) first, with Copy as the fallback.
* Revisit the separate Swift build when it breaks more than once a release; then a macOS CI runner is worth its
  queue.
