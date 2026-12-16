# More Rewrite Modes, and Modes from Prompt Files

## Status

Accepted

## Context and Problem Statement

prosemend had two modes, `fix` and `polish` ([ADR 0004](0004-fix-and-polish-modes-with-a-rewrite-guard.md)). The
author asked for "some different modes" of polishing text. Small local models do best with one narrow instruction,
so one general prompt with options is a poor fit.

Before building, `shorten`, `simplify` and `formal` prompts were tried on Gemma 3 4B and Llama 3.2 3B. Most English
results were good, but both models added "$" to "1200", Gemma added "AM" to "9:30", and Llama dropped facts such as
"3 bugs".

Decided by olecve on 2026-12-16.

Which rewrite modes should there be, and what protects the user from a rewrite that changes the facts?

## Decision Drivers

* One narrow instruction per mode
* Users can add a mode without a rebuild
* A rewrite changes words on purpose, so the `fix` guard cannot be used
* The user learns about a changed fact before sending the text

## Considered Options

* Three more built-in modes, the user's own modes from files, and warnings
* Only modes from files, with no new built-in ones
* Reject a suspicious rewrite, as `fix` does

## Decision Outcome

Chosen option: "Three more built-in modes, the user's own modes from files, and warnings", because the three work
without setup, and a warning keeps a good rewrite that only looks suspicious.

### Consequences

* Good, because `prompt-<name>.md` in the folder of the `fix` prompt file adds a mode to the API, the command line and
  the dashboard. It works like the prompt files of [ADR 0009](0009-editable-prompts-in-files.md).
* Good, because prosemend adds the common rules (never answer, never translate) to a user's own mode, so the file can
  be one sentence.
* Good, because `textdiff.Warnings` compares numbers, currency signs, AM and PM, negations and the language. The result
  is in `Response.Warning`, on the dashboard, in the log (without the text) and on the client's stderr.
* Bad, because warnings can be wrong both ways: "didn't have enough time" turned into "the limited time" warns, and
  a dropped "again" does not.
* Bad, because a Quick Action shows no warning: macOS ignores stderr when the command succeeds. The dashboard has it.
* Bad, because `prosemend <word>` now takes any word as a mode. A mistyped one returns the text unchanged and an error.

### Confirmation

* `internal/engine/engine_test.go` (`TestOwnModes`), `internal/textdiff/warn_test.go` (with answers the models really
  gave), `internal/server/server_test.go` (`TestRewriteKeepsTheAnswerAndWarns`, `TestOwnModeNeedsAPrompt`),
  `internal/tui/input_test.go` (`TestTabSwitchesTheMode`, `TestDashboardShowsWarning`).
* Tried by hand on 2026-12-16 with both models and 10 texts per mode: with the final prompts, Gemma added no "$" or
  "AM", and Llama still added "$" in every rewrite mode, each time with a warning.

## Pros and Cons of the Options

### Three more built-in modes, the user's own modes from files, and warnings

* Good, because common needs work at once and the rest is one small file.
* Bad, because each built-in mode has a prompt and examples to maintain.

### Only modes from files, with no new built-in ones

* Good, because it is less code.
* Bad, because every user has to write and test prompts first.

### Reject a suspicious rewrite, as `fix` does

* Good, because a changed number never gets through.
* Bad, because the checks are rough, and a good rewrite would often be thrown away.

## More Information

* `internal/engine/prompt.go`, `internal/textdiff/warn.go`, `internal/server/server.go`
* Revisit when a warning shows on most good rewrites, or when a mode is never used.
