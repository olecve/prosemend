# Explain Changes on Request, with a List of Changes

## Status

Accepted

## Context and Problem Statement

The author asked for a way "to explain what I am doing wrong and why", to learn from the corrections. The model that
corrects the text can also explain it. But a mode's answer replaces the selection (the Quick Action,
[ADR 0003](0003-hotkey-through-a-macos-quick-action.md)), so an explanation must never come back where a text is
expected. Small models also explain changes that were not made, or skip some, when asked about a whole text.

Decided by olecve on 2026-12-18.

How should prosemend explain a correction, and where?

## Decision Drivers

* An explanation must never replace the user's text
* The explanation must match the changes the dashboard shows
* A correction must not get slower for users who do not want explanations
* Texts stay on the machine and out of the logs

## Considered Options

* On request, through its own route, with the list of changes from `textdiff`
* An "explain" mode, like `fix` and `polish`
* Explain every correction as it is made

## Decision Outcome

Chosen option: "On request, through its own route, with the list of changes from `textdiff`", because a separate route
cannot answer where a text is expected, and the list keeps the model to the real changes.

### Consequences

* Good, because `POST /explain` takes the text and its correction, and `textdiff.Edits` turns their diff into lines like
  `"has" → "have"` and `added "a"`, at most 30. The model writes one line for each, so every line matches a change in
  the dashboard.
* Good, because it runs through the same one-at-a-time slot and timeout as a correction, and makes no `Event`: the
  explanation is only in the TUI's memory, like the texts.
* Good, because `w` on a request asks for it, so a correction costs nothing more. It took 2 to 7 seconds with Gemma 3
  4B and Llama 3.2 3B on an Apple Silicon Mac.
* Bad, because small models get some rules wrong. In a try with 8 texts on 2026-12-18, each model got one or two lines
  wrong, like "with she, use have". The dashboard labels it "from the model, which can be wrong".
* Good, because close changes that are not a fix of one word show as one change of the phrase. A rewrite otherwise
  paired unrelated words: `polish` gave `"there" → "some"` and `"is" → "of"`, and Gemma explained those as if they
  were mistakes.
* Bad, because the word diff splits one mistake into several changes: in `she dont has`, `"has" → "have"` is
  explained alone, without the `doesn't` that causes it.
* Neutral, because "explain" can no longer be the name of a user's own mode (`engine.ParseMode` refuses it).

### Confirmation

* `internal/server/server_test.go` (`TestExplain`), `internal/textdiff/textdiff_test.go` (`TestEdits`),
  `internal/engine/engine_test.go` (`TestExplainMessages`), `internal/tui/explain_test.go`.
* The prompt was chosen from three versions on the same 8 texts with both models. A longer example made Llama apply
  its rules where they did not fit ("In the present simple, a verb … ends in -s" for `from` → `on`). With no example,
  both models wrote longer lines and got more of them wrong. A short example, with each line told to stand alone, was
  best.

## Pros and Cons of the Options

### On request, through its own route, with the list of changes from `textdiff`

* Good, because it is safe for the Quick Action and costs nothing unless asked.
* Bad, because the user has to ask for it on each request.

### An "explain" mode, like `fix` and `polish`

* Good, because it would reuse the mode code and the prompt files.
* Bad, because a Quick Action set to it would replace the selection with the explanation.

### Explain every correction as it is made

* Good, because the explanation would be there when the user looks.
* Bad, because every correction would keep the model busy for seconds more, also for the Quick Action, where nobody
  reads it.

## More Information

* `internal/server/server.go` (`explain`), `internal/textdiff/edits.go`, `internal/engine/prompt.go`
  (`explainPrompt`, `explainMessages`), `internal/tui/explain.go`
* Revisit when wrong explanations are common enough to mislead, when a larger model is the usual one, or when the
  author wants the explanations kept to review recurring mistakes over time.
