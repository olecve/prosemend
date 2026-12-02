# Fix and Polish Modes with a Rewrite Guard

## Status

Accepted

## Context and Problem Statement

The author wants two things: correct typos and missing articles, and improve the wording style. These need different
trust. A typo fix replaces the selection without review, so it must not change the meaning. A style rewrite changes
more by design. Small models sometimes rewrite even when told only to fix.

Decided by olecve on 2026-12-02.

How should proofbridge separate safe fixes from rewrites, and stop a model from rewriting when only a fix was asked?

## Decision Drivers

* `fix` must be safe to apply without looking
* Short texts with several typos must still be fixed
* The style rewrite should match the author's own writing

## Considered Options

* Two modes, with a word-change guard on `fix`
* One mode with a strict prompt only
* One mode that always shows a diff to accept

## Decision Outcome

Chosen option: "Two modes, with a word-change guard on `fix`", because the guard catches a model that ignores the
prompt, while `polish` keeps rewrites available on purpose.

### Consequences

* Good, because `fix` (`POST /fix`) uses a strict proofreading prompt at temperature 0, and the server compares the
  answer with the input word by word (`textdiff.ChangeRatio`). Above 30% (`-max-fix-change`), it returns the input
  unchanged and marks the response `rejected`. The dashboard shows the rejected answer as a diff.
* Good, because `polish` (`POST /polish`) adds the contents of `style.md` to the prompt as examples, read on every
  request.
* Bad, because the 30% threshold is a guess. It is not yet measured on real model output.

### Confirmation

* `internal/server/server_test.go` checks that a rewrite answer to `/fix` is rejected and that `/polish` accepts it.
* `internal/textdiff/textdiff_test.go` checks that adding two articles to a 12-word sentence stays under 0.15 and a
  full rewrite is over 0.6.

## Pros and Cons of the Options

### Two modes, with a word-change guard on `fix`

* Good, because a bad model answer cannot silently rewrite a message.
* Bad, because a rejected fix also drops its good corrections.

### One mode with a strict prompt only

* Good, because it is simplest.
* Bad, because nothing catches a model that ignores the prompt.

### One mode that always shows a diff to accept

* Good, because nothing changes without review.
* Bad, because it needs a popup in every app, which the Quick Action cannot show
  ([ADR 0003](0003-hotkey-through-a-macos-quick-action.md)).

## More Information

* The first version of the guard counted every replaced word. The first smoke test with the fake engine
  rejected `i will recieve teh parcel` → `I will receive the parcel` as 38% changed (3 of 5 words replaced, counted
  as 6 changes out of 2 × 8). Now a word replaced by a similar spelling (same word ignoring case, or an edit
  distance with letter swaps of at most a third of its length) does not count, and that sentence scores 0.
* A code review on 2026-12-02 found two gaps in the guard, and both are fixed. First, an answer that dropped half
  of the text scored only 0.25, because a removed word counted once; a removed word now counts twice, like a
  replaced one. Second, short words one letter apart (`not` and `now`) counted as typo fixes; words under 4 letters
  now count as typo fixes only for a case change or swapped neighbor letters (`teh`). Separately, the llama
  engine now rejects an answer that llama-server cut off (`finish_reason: length`) or that is empty, in both modes.
* Revisit when real use shows correct fixes being rejected, or rewrites getting through, at the 30% threshold.
