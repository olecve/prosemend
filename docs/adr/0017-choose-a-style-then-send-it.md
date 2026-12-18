# Choose a Style, Then Send It

## Status

Accepted

## Context and Problem Statement

[ADR 0016](0016-adjust-a-result-in-steps-instead-of-sliders.md) made `s`, `g` and `t` send the selected result
through `shorten`, `friendly` or `formal` at once, one request per key. After using it, the author wrote: "I also don't
like that each change of style triggers immidiatly the update, let's tweak style and then sumbit request to update".
A key pressed by mistake, or a second key for a combination ("shorter and friendlier"), sent a request each time.

Decided by olecve on 2026-12-18. This supersedes the part of ADR 0016 where a key sends at once; its reasons against
sliders, and steps of one mode each, still stand.

How should the user ask for a combination of styles, and when does it get sent?

## Decision Drivers

* Nothing is sent before the user says so
* The models follow one direction per request better than two at once (ADR 0016)
* The same keys as before

## Considered Options

* The keys choose a style, `enter` sends it as steps of one mode each
* The keys choose a style, `enter` sends it as one request with a prompt for the combination
* The keys send at once (ADR 0016)

## Decision Outcome

Chosen option: "The keys choose a style, `enter` sends it as steps of one mode each", because it waits for the user
and keeps each request to one direction, which the models follow.

### Consequences

* Good, because `s` toggles shorter, `g` and `t` choose friendlier or more formal and replace each other, and the
  line above the key bar shows the choice, like `r3 make it friendlier, shorter`. `enter` sends it, `esc` drops it.
* Good, because the steps run in order (the tone, then shorter, so the result ends short), each as an ordinary
  request in the list (`r4 ← r3`, `r5 ← r4`), and the TUI sends the next step when the one before is done. The
  server and the API do not change.
* Good, because a step that already ran on the same text is used, not sent again: the models answer a text the same
  way every time, so a second request only adds the same answer.
* Bad, because two steps take two requests, a few seconds each, and the result of the first shows for a moment.
* Bad, because `enter` on the dashboard does two things: it sends a chosen style, or, with none chosen, opens the
  full view.

### Confirmation

* `internal/tui/adjust_test.go`: choosing sends nothing, `esc` drops the choice, `enter` sends the steps in order,
  a repeated style sends nothing, and a style that changes nothing says so.

## Pros and Cons of the Options

### The keys choose a style, `enter` sends it as steps of one mode each

* Good, because each step uses a mode with its own examples and `make eval` checks.
* Bad, because it is slower than one request.

### The keys choose a style, `enter` sends it as one request with a prompt for the combination

* Good, because it is one request.
* Bad, because ADR 0016's reviewers found that small models follow one of two directions, and each combination would
  need its own examples to be measured.

### The keys send at once (ADR 0016)

* Good, because one key is one result.
* Bad, because the author did not want a request for each key, and a combination took two rounds of waiting.

## More Information

* `internal/tui/adjust.go` (`style`, `styleRun`, `advance`)
* Revisit when a combination prompt passes `make eval` as well as the single modes, or when the wait for two steps
  is a problem in use.
