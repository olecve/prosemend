# Bring Your Own Model

## Status

Superseded by ADR 0007

## Context and Problem Statement

`dreambridge` has a model catalog and a downloader with resume, Hugging Face and Civitai support. proofbridge needs
one small text model. When the scaffold was built, the author asked not to download any models "or anything".

Decided by olecve on 2026-12-02.

How does a model get into proofbridge?

## Decision Drivers

* Keep the first version small
* No network access from proofbridge
* Any GGUF model can be tried

## Considered Options

* The user puts GGUF files in `models/`, and the picker lists them
* A built-in catalog and downloader, like `dreambridge`

## Decision Outcome

Chosen option: "The user puts GGUF files in `models/`", because it needs no network code and lets any model be
tried. The README suggests Gemma 3 4B instruct, Q4_K_M (about 2.5 GB), as a starting point.

### Consequences

* Good, because proofbridge makes no outgoing network requests at all.
* Good, because the picker lists every `.gguf` file in `-models-dir` with its size, and `r` rescans.
* Bad, because the user finds and downloads the model by hand.
* Bad, because the suggested default model is not yet tested in proofbridge.

### Confirmation

* `cmd/proofbridge/main_test.go` checks that `Models` lists `.gguf` files only, sorted, with sizes.
* `internal/tui/app_test.go` checks the "No models yet" hint.

## Pros and Cons of the Options

### The user puts GGUF files in `models/`

* Good, because it is simple and private.
* Bad, because it is a manual step.

### A built-in catalog and downloader, like `dreambridge`

* Good, because one key press gets a working model.
* Bad, because it adds network code, catalog upkeep (checked URLs and sizes), and tests for downloads.

## More Information

* Revisit when the author has tried 2–3 models and settled on a default; a catalog with only that model could then
  be added from `dreambridge`'s `internal/download`.
