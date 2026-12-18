# Adjust a Result in Steps Instead of Sliders

## Status

Accepted, partially superseded by [ADR 0017](0017-choose-a-style-then-send-it.md): the keys choose a style, and `enter` sends it

## Context and Problem Statement

The author asked for "sliders like make it more compact, make it more verbose, make it more fancy or friendly or
formal". prosemend has separate modes ([ADR 0013](0013-more-rewrite-modes-and-modes-from-prompt-files.md)), each a
prompt with its own examples, run by a key in the TUI or a hotkey (the Quick Action, which shows no screen).

On 2026-12-18, the same question went to three independent reviewers: Codex with `gpt-6.3-astra`, and two fresh
Claude agents, one on interaction design and one on small models. All three advised against sliders, for the same
reasons: 3–4B models follow a direction ("shorter", "more formal") but not an amount ("a bit", "much"); two dials at
once make the model follow one of them; "more verbose" makes a small model invent content; "fancy" gives a non-native
writer words they cannot check; and a hotkey cannot show a dial. All three proposed adjusting a result after seeing
it instead. The author agreed ("let's do the s/g/t keys"), and asked for "some indications".

Decided by olecve on 2026-12-18.

How should the user make a result shorter, friendlier or more formal?

## Decision Drivers

* The models follow one direction at a time, not an amount
* The user decides after reading the result, not before
* A fact must not get lost over several steps without a warning
* The Quick Action stays one mode per hotkey

## Considered Options

* Keys that send the result through another mode, as a new step
* Sliders for length and tone, composed into one prompt
* Only more modes

## Decision Outcome

Chosen option: "Keys that send the result through another mode, as a new step", because each step is one direction
that the models follow, and the user sees each result before the next.

### Consequences

* Good, because `s`, `g` and `t` send the selected result through `shorten`, `friendly` (a new mode) and `formal`.
  Each step is an ordinary request; one whose text is an earlier result shows as `r4 ← r3`, found by comparing texts,
  so the server and the API do not change.
* Good, because the warnings of a step compare it with the user's text at the start of the chain too
  (`textdiff.Warnings`), so a fact lost over two steps shows.
* Good, because two gauges show where a result stands: words, and a tone line from casual to formal
  (`textdiff.Tone`).
* Bad, because the tone gauge is rough: it counts slang, contractions, `!`, emoji and a few formal phrases. With
  `make eval` on 2026-12-18, it moved the right way for about 6 of 25 `friendly` answers and 1 to 3 of 25 `formal`
  answers, and stayed put for most short messages, which have none of those signs.
* Bad, because every step costs a request of a few seconds, and steps can still drift from the meaning; the warnings
  catch only numbers, currency signs, AM or PM, "not" and the language.
* Neutral, because `g` no longer jumps to the top of the full view; `home` still does.

### Confirmation

* `internal/tui/adjust_test.go`: the keys send the result, the chain and its warning against the start, the gauges.
* `make eval` on 2026-12-18, 25 samples: `friendly` passed 24 with Gemma 3 4B and 24 with Llama 3.2 3B; `formal`
  23 and 23, after an example of a correct but casual text was added (a fixed text came back from `formal`
  unchanged before).

## Pros and Cons of the Options

### Keys that send the result through another mode, as a new step

* Good, because it reuses the modes, their examples and their checks.
* Bad, because a combination ("shorter and friendlier") takes two steps.

### Sliders for length and tone, composed into one prompt

* Good, because it is what the author first imagined.
* Bad, because small models follow neither the amount nor two directions at once, and examples, which steer them
  most, cannot be written for every combination.

### Only more modes

* Good, because it works the same in the Quick Action.
* Bad, because the user must choose before seeing the result.

## More Information

* `internal/tui/adjust.go`, `internal/textdiff/tone.go`, `internal/engine/prompt.go` (`friendlyPrompt`)
* Revisit when a larger local model follows amounts ("a bit shorter") reliably in `make eval`, or when the tone gauge
  misleads more than it helps.
