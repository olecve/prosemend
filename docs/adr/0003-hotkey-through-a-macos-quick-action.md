# Hotkey Through a macOS Quick Action

## Status

Accepted

## Context and Problem Statement

The author makes mistakes while writing in many apps: chat, email, the browser, editors. The fix must work where the
text is, with one key press, and replace the selected text. A pure-Go program
([ADR 0002](0002-pure-go-with-bubble-tea.md)) cannot register a global hotkey on macOS without cgo.

Decided by olecve on 2026-12-02.

How does selected text in any app reach proofbridge and come back?

## Decision Drivers

* Works in almost every macOS app
* No extra app to install
* The selected text is never lost, even when proofbridge is not running or fails

## Considered Options

* Automator Quick Action that runs `proofbridge fix` with "Output replaces selected text"
* Hammerspoon or Raycast script bound to a hotkey
* Global hotkey inside proofbridge (cgo)

## Decision Outcome

Chosen option: "Automator Quick Action that runs `proofbridge fix`", because it is built into macOS, receives the
selection from any app that supports Services, and replaces it with the command's output.

### Consequences

* Good, because `proofbridge fix` and `proofbridge polish` are small HTTP clients that read stdin and write stdout,
  so they also work from a terminal or a script.
* Good, because on any failure the client prints the input back unchanged and exits 1. The Quick Action then never
  replaces the selection with an error or with nothing.
* Bad, because the Quick Action is set up by hand (README, "Hotkey"), and some apps do not offer Services.
* Bad, because there is no visible feedback in the app while the model works; the dashboard shows it.

### Confirmation

* `cmd/proofbridge/main_test.go` checks that the client returns the corrected text, and returns the original text
  with exit code 1 when the server cannot be reached.
* Not yet confirmed: a Quick Action set up from the README replaces selected text in at least Slack, Mail and a
  browser text field.

## Pros and Cons of the Options

### Automator Quick Action that runs `proofbridge fix`

* Good, because it is built into macOS.
* Good, because "Output replaces selected text" does the copy and paste work.
* Bad, because it is manual setup.

### Hammerspoon or Raycast script bound to a hotkey

* Good, because it could show a notification or a diff popup.
* Bad, because it needs another app installed and running.

### Global hotkey inside proofbridge (cgo)

* Good, because it would need no setup.
* Bad, because it needs cgo and Accessibility permissions, against [ADR 0002](0002-pure-go-with-bubble-tea.md).

## More Information

* The API listens on `127.0.0.1` only, unlike `dreambridge`, which listens on all interfaces: the text people
  correct is private and no other device needs it.
* Revisit when the Quick Action turns out to be too slow to trigger or missing in apps the author uses daily; then
  try a Hammerspoon binding to the same `proofbridge fix` command.
