# Editable Prompts in Files

## Status

Accepted

## Context and Problem Statement

The author tested v0.0.1 on Windows with a real model. The model treated the text as a message to it: "what it is?"
got an answer instead of a correction, one text got "please provide string to validate", and a non-English sentence
came back in English. Commit `f9d9fd9` rewrote the built-in prompts (the text goes in `<text>` tags, the prompt says
never to answer or translate it, and example turns show a question, a request and a German sentence corrected).

Small models react strongly to wording, so the author asked to see the prompt in the TUI and to "allow to tweak it
if needed", without a rebuild. [ADR 0004](0004-fix-and-polish-modes-with-a-rewrite-guard.md) already reads
`style.md` on every polish request.

Decided by olecve on 2026-12-04.

How can the user see and change the system prompts?

## Decision Drivers

* See the prompt that is actually sent, from the dashboard
* Change it and try the result on the next request, without a restart
* Never lose an edit, and go back to the built-in prompt easily
* Works on macOS and Windows; no new dependencies (ADR 0002)

## Considered Options

* Prompt files read on every request, shown on a TUI screen and edited in the user's editor
* Edit the prompt inside the TUI
* Prompt flags or environment variables only

## Decision Outcome

Chosen option: "Prompt files read on every request, shown on a TUI screen and edited in the user's editor",
because it works like `style.md`, needs no text editor widget, and a file survives restarts and upgrades.

### Consequences

* Good, because `v` on the dashboard shows each mode's prompt and whether it is built-in or edited; `e` saves the
  built-in prompt to `prompt-fix.md` or `prompt-polish.md` (`-prompt-fix`, `-prompt-polish`) and opens it in
  `$VISUAL`, `$EDITOR`, Notepad on Windows, or `nano`.
* Good, because the server reads the file on every request (`engine.PromptFiles`), so an edit applies to the next
  correction; a missing or empty file means the built-in prompt.
* Good, because `r` moves the file to `prompt-*.md.bak`, so going back to the built-in prompt keeps the edit.
* Neutral, because only the system prompt is editable: the example turns and the `<text>` tags stay built in.
* Bad, because an edited prompt does not change when a new version improves the built-in one; the screen says
  "edited" to make that visible.
* Bad, because an edited prompt can drop the "never answer or translate" rules and bring the original problem back.

### Confirmation

* `internal/engine/engine_test.go` (`TestPromptFiles`, `TestMessagesUsePromptOverride`): built-in without a file,
  `Create` writes the built-in prompt and keeps an edited file, an empty file means built-in, `Reset` keeps a `.bak`.
* `internal/server/server_test.go` (`TestServerSendsPrompt`): each mode's prompt reaches the engine.
* `internal/tui/app_test.go` (`TestPromptScreen`): `v`, `tab`, `e` (with a stand-in editor), the edited state, `r`.
* Not yet confirmed: Notepad on Windows, and whether edited prompts help a real model.

## Pros and Cons of the Options

### Prompt files read on every request, shown on a TUI screen and edited in the user's editor

* Good, because the user's own editor handles long, multi-line text well.
* Bad, because the TUI pauses while the editor runs.

### Edit the prompt inside the TUI

* Good, because it stays in one window.
* Bad, because a multi-line editor means the `bubbles` package or a hand-written one; the project keeps to Bubble
  Tea, Lip Gloss and `x/ansi`.

### Prompt flags or environment variables only

* Good, because it is the least code.
* Bad, because a long prompt in a flag is hard to write and quote, and the prompt is not visible in the TUI.

## More Information

* `internal/engine/prompt.go`, `internal/tui/prompt.go`, `cmd/prosemend/main.go`
* `start.sh` and `start.bat` in the packages pass the prompt files in the package folder.
* Revisit when users need to edit the examples too: move the examples into the prompt files.
