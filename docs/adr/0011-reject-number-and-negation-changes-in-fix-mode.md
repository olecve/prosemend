# Reject Number and Negation Changes in Fix Mode

## Status

Accepted

## Context and Problem Statement

[ADR 0004](0004-fix-and-polish-modes-with-a-rewrite-guard.md) keeps the original text when a `fix` answer rewrites
more than 30% of the words (`textdiff.ChangeRatio`). A Codex review of the repository on 2026-12-04 found that small
changes with a large effect pass that check. Measured with `ChangeRatio` the same day:

* `Send 1000 units` → `Send 9000 units` scores 0.25, under the 0.30 limit
* `I can come` → `I can't come` scores 0.25
* `Keep the door locked` → `Keep the door unlocked` scores 0.00, because the edit-distance rule took `unlocked` for a
  typo fix of `locked`

ADR 0004's driver is that `fix` "must be safe to apply without looking", and each of these turns the meaning around.
The author asked to fix it ("go ahead"). This adds to ADR 0004 and does not replace it.

Decided by olecve on 2026-12-04.

How should the `fix` guard catch a change of meaning that touches only one word?

## Decision Drivers

* A `fix` answer must never change a number or turn a statement into its opposite
* Typo fixes must still pass: `teh` → `the`, `dont` → `don't`, `cant` → `can't`
* No model, no word lists for one language beyond a few English negations
* The user sees why the original was kept

## Considered Options

* Separate number and negation checks, next to the ratio
* A lower ratio limit

## Decision Outcome

Chosen option: "Separate number and negation checks, next to the ratio", because a lower limit cannot catch a
one-word change in a long text without also rejecting normal fixes of short ones.

### Consequences

* Good, because `textdiff.MeaningChange` rejects an answer whose digit runs differ from the input's, or whose count
  of negations differs (`not`, `no`, `never`, `without` …, and `n't` with or without the apostrophe). The server
  checks it for `fix` before the ratio.
* Good, because a word with an opposite prefix (`un`, `in`, `im`, `il`, `ir`, `dis`, `non`, `mis`) is no longer a
  typo fix of the word without it, so `locked` → `unlocked` counts as a replaced word.
* Good, because the reason goes into `Event.RejectReason` and `Response.Reason`, and the dashboard, the log and the
  `fix` client show it: "kept original: changes a number".
* Bad, because some real fixes are now rejected: the typo `no` for `know` ("I no the answer") changes the negation
  count, and a model that writes `5` as `five` changes a number. The original is kept, so no text is lost.
* Bad, because the negation list is English only. A negation added in another language is caught by the ratio only.

### Confirmation

* `internal/textdiff/textdiff_test.go`: `TestMeaningChange` (numbers, `can't`, `not`, and the typo fixes that must
  pass) and `TestOppositeIsNotATypo`.
* `internal/server/server_test.go`: `TestFixRejectsMeaningChange` (`rejected` and `reason` in the response).
* Not yet confirmed: how often real models trip the new checks on correct fixes.

## Pros and Cons of the Options

### Separate number and negation checks, next to the ratio

* Good, because it catches the measured cases whatever the length of the text.
* Bad, because it needs a short English word list.

### A lower ratio limit

* Good, because it changes one number (`-max-fix-change`).
* Bad, because `Send 1000 units` → `Send 9000 units` scores 0.25 and a short text with two real typos can score as
  much, so no limit separates them.

## More Information

* `internal/textdiff/meaning.go`, `internal/textdiff/textdiff.go` (`similar`), `internal/server/server.go` (`run`)
* Revisit when the dashboard shows correct fixes kept for "changes a number" or "adds or removes a negation" often
  enough to annoy, or when non-English texts need the negation check.
