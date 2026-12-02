# Download Catalog Models from the Picker

## Status

Accepted

## Context and Problem Statement

[ADR 0005](0005-bring-your-own-model.md) left model downloads out: the user put GGUF files in `models/` by hand.
Once the rest worked, the author asked "do we have download model functionality?" and then asked to add it, "so I
can download it from the app without searching", with "logic similar to dreambridge". `dreambridge` has a picker
with a download catalog and a downloader (`internal/download`) that resumes, retries and detects stalls.

This supersedes ADR 0005.

Decided by olecve on 2026-12-02.

How does a user get a model into proofbridge without searching for one?

## Decision Drivers

* One key press from "no model" to a working model
* Large files (0.8–2.5 GB) on flaky Wi-Fi must not start over
* Same approach and code as `dreambridge`
* Only checked models in the list, so every entry loads in `llama-server`

## Considered Options

* A catalog in the picker, with `dreambridge`'s downloader
* Keep bringing your own model (ADR 0005)
* Let `llama-server` download the model (`-hf <repo>`)

## Decision Outcome

Chosen option: "A catalog in the picker, with `dreambridge`'s downloader", because it is what the author asked for,
and the downloader is already tested for resuming, retries and stalls.

### Consequences

* Good, because the picker lists under **Download** the catalog models that are not in `models/` yet, and Enter
  downloads one there with a progress bar and speed. `x` stops it; choosing it again resumes from the `.part`
  file. When done, the cursor is on the new model.
* Good, because `internal/download` is `dreambridge`'s package cut down to `.gguf` files and Hugging Face
  (`HF_TOKEN`). Its tests came with it.
* Bad, because proofbridge now makes outgoing requests. They happen only when the user starts a download, and they
  carry no user text.
* Bad, because the catalog's URLs and sizes can go stale; each entry must be checked with `curl -sIL` when added.

### Confirmation

* `internal/download` tests: resume, retries, stall, file type checks.
* `internal/tui/app_test.go`: catalog rows (hidden once downloaded, "partly downloaded" for a `.part` file),
  download through the picker, progress view, stop and resume, failure, and catalog entry checks.
* The three catalog URLs answered `HTTP 200` to `curl -sIL` without a token on 2026-12-02, with sizes
  2,489,757,856 (Gemma 3 4B), 2,019,377,696 (Llama 3.2 3B) and 806,058,240 (Gemma 3 1B) bytes.
* Not yet confirmed: a real download, and that each catalog model corrects text well in proofbridge.

## Pros and Cons of the Options

### A catalog in the picker, with `dreambridge`'s downloader

* Good, because there is no searching and no manual file handling.
* Good, because a stopped or dropped download resumes.
* Bad, because the catalog needs upkeep.

### Keep bringing your own model (ADR 0005)

* Good, because proofbridge makes no network requests.
* Bad, because the user has to find a GGUF file that works, which the author did not want.

### Let `llama-server` download the model (`-hf <repo>`)

* Good, because it needs no download code in proofbridge.
* Bad, because the model lands in llama.cpp's cache, outside `models/`, and the picker cannot show progress.
* Bad, because the build turns OpenSSL off ([ADR 0006](0006-build-llama-server-from-source-and-ship-it.md)), so
  that `llama-server` most likely cannot fetch from Hugging Face over HTTPS (not tested).

## More Information

* `internal/download/download.go`, `internal/tui/catalog.go`, `internal/tui/app.go` (`startDownload`)
* A "Paste a link…" row was added the same day, as in `dreambridge`: it downloads a Hugging Face file page or a
  direct `.gguf` link through the same downloader. Civitai links are left out.
* Revisit when real use settles on one default model (the catalog could shrink to it), or when users want models
  outside the catalog often enough to add a "paste a link" row like `dreambridge`'s.
