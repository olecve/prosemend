# Use the Bubbles Text Area for the Try-It Box

## Status

Accepted

## Context and Problem Statement

The try-it box on the dashboard (`f`, `p`) was hand-written: one line, typing and backspace at the end of the text
only. The author asked for "a proper textarea with arrows support, with copy paste support".
[ADR 0002](0002-pure-go-with-bubble-tea.md) lists Bubble Tea v2, Lip Gloss v2 and `x/ansi` as the only dependencies,
so a ready-made text area adds to that list. This adds to ADR 0002 and does not replace it.

Decided by olecve on 2026-12-16.

Where should the text area come from?

## Decision Drivers

* Arrows, selection, copy and paste in a text of many lines, with line wrapping and wide characters
* Pure Go (`CGO_ENABLED=0`), on macOS and Windows
* Readable in light and dark terminal themes

## Considered Options

* The text area from `charm.land/bubbles/v2`
* A hand-written text area

## Decision Outcome

Chosen option: "The text area from `charm.land/bubbles/v2`", because it already has cursor movement, wrapping,
selection and scrolling, and it comes from the authors of Bubble Tea.

### Consequences

* Good, because `internal/tui/input.go` only sets it up: keys, colors, size and the clipboard.
* Good, because it is pure Go. `github.com/atotto/clipboard`, which it needs anyway, runs `pbcopy` and `pbpaste` on
  macOS and calls the Windows API on Windows.
* Bad, because there are two more direct dependencies, and Bubble Tea moved from v2.1.0 to v2.1.1.
* Bad, because the text area turns each tab into 4 spaces and has no undo.
* Bad, because over SSH the clipboard is the remote machine's. The terminal's own paste key still works there.

### Confirmation

* `internal/tui/input_test.go`: arrows, copy, cut, paste with Windows line breaks, clipboard errors, and a long text
  that is kept whole in three window sizes.

## Pros and Cons of the Options

### The text area from `charm.land/bubbles/v2`

* Good, because it is maintained together with Bubble Tea.
* Bad, because some defaults do not fit and are changed in `newInput`: fixed background colors, a text limit tied to
  the box height, `ctrl+g` for select all, and a paste that doubles Windows line breaks.

### A hand-written text area

* Good, because it adds no dependency.
* Bad, because wrapping, wide characters and selection are a lot of code to write and keep correct.

## More Information

* Revisit when undo or tabs in the try-it box are needed, or when Bubbles stops following Bubble Tea's releases.
