# Count Grammar Forms as Half a Change in Fix Mode

## Status

Accepted

## Context and Problem Statement

[ADR 0004](0004-fix-and-polish-modes-with-a-rewrite-guard.md) keeps the original when a `fix` answer changes more than
30% of the words, and says to revisit when real use shows correct fixes being rejected. It does: in a UI check on
2026-12-16, `this are test number 4, its go well` → `This is test number 4, it's going well.` scored 0.38 and was
rejected. In a text of 5 to 8 words, three corrected grammar mistakes are enough.

Measured the same day with 40 short English texts with typical mistakes, and the guard off to see every answer:

| Model | Rejected before | Rejected after |
|---|---|---|
| Gemma 3 4B | 6 of 40 | 2 of 40 |
| Llama 3.2 3B | 6 of 40 | 3 of 40 |

All rejected answers scored 0.33 to 0.40, and nearly all were correct fixes. This adds to ADR 0004 and 0011 and replaces
neither.

Decided by olecve on 2026-12-16.

How should the guard let correct fixes of short texts through, and still stop rewrites?

## Decision Drivers

* Short messages are the most common text, and they must be fixed
* `fix` must stay safe to apply without looking
* English is the language to tune for; others must not get worse

## Considered Options

* Count another form of the same word as half a change, and an added article as none
* A higher limit for short texts
* Leave the guard, and only let the user copy the rejected answer

## Decision Outcome

Chosen option: "Count another form of the same word as half a change, and an added article as none", because it
separates grammar from rewriting, which a limit cannot: both score about the same in a short text.

### Consequences

* Good, because the limit (`-max-fix-change`, 0.3) is unchanged, and a replaced word still counts in full.
* Good, because swaps that change what a text says are not in the list: present and past (`is`, `was`), `from` and `to`.
* Good, because `textdiff.MeaningChange` now also rejects a word turned into its opposite. `Keep the door locked` →
  `Keep the door unlocked` scores 0.25, so the ratio alone let it pass, even after ADR 0011.
* Bad, because `textdiff` gets a list of English word forms, which ADR 0011 wanted to avoid.
* Bad, because a regular past ending counts as a form (`look` → `looked`), so a few wrong tense changes can pass.
* Bad, because some correct fixes are still rejected, like `could you explain me this` → `Could you explain this to
  me?` (0.40). The dashboard copies such an answer with `a`.

### Confirmation

* `internal/textdiff/textdiff_test.go`: `TestChangeRatioOfShortGrammarFixes` (real answers that must pass, and
  rewrites that must not), `TestSameWordForm` and `TestMeaningChange`.
* Not yet confirmed: the numbers above come from the texts the list was made with, not from new ones.

## Pros and Cons of the Options

### Count another form of the same word as half a change, and an added article as none

* Good, because the score says more about what changed, at any length.
* Bad, because it needs a word list.

### A higher limit for short texts

* Good, because it is one number.
* Bad, because a short rewrite passes too: `Yes please` → `No thanks` scores 0.50, close to the correct fixes at 0.40.

### Leave the guard, and only let the user copy the rejected answer

* Good, because nothing gets less strict.
* Bad, because the Quick Action has no dashboard: it just leaves the typos in.

## More Information

* `internal/textdiff/grammar.go`, `internal/textdiff/textdiff.go` (`pairChanges`), `internal/textdiff/meaning.go`
* Revisit when a wrong tense or form gets through in real use, or when correct fixes of short texts are still kept
  back often enough to annoy.
