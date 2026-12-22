# The macOS App Lists and Downloads Models Through prosemend Commands

## Status

Proposed

## Context and Problem Statement

The macOS app ([ADR 0018](0018-a-native-macos-app-that-runs-the-server-and-opens-a-panel.md)) starts the server
with `prosemend -plain -engine last`. On a Mac where no model has loaded yet, that fails with "no model has loaded
yet", and the user has to open the dashboard in a terminal to download and choose one. A fresh install does not work
from the app alone.

The catalog of models (`internal/tui/catalog.go`) and the downloader, which resumes, retries and checks that a file
is a GGUF model (`internal/download`, [ADR 0007](0007-download-catalog-models-from-the-picker.md)), are in Go. ADR
0018 expected API endpoints to list and switch models.

Asked for by olecve on 2026-12-22 (TASK-5: "Choose a model in the macOS app on first run").

How does the app list the models it can start, and download one, without a terminal?

## Decision Drivers

* A fresh install works from the app: pick a model, download it, start it
* One catalog and one downloader, so the app and the dashboard offer the same models and resume the same downloads
* A web page in a browser must not be able to start a multi-GB download or switch the model
* Keep the server's HTTP API about texts

## Considered Options

* Two commands, `prosemend models` and `prosemend download`, that print JSON
* HTTP endpoints on the running server: list, download, switch
* The catalog and a downloader in Swift

## Decision Outcome

Chosen option: "Two commands that print JSON", because the app already runs `prosemend` as a child process, and a
command is reachable only by programs on the Mac, not by a web page that sends requests to `127.0.0.1`.

### Consequences

* Good, because `prosemend models` lists the catalog in its order, then the user's own `.gguf` files, with the path
  of each downloaded one, a stopped download marked `partial`, and the model that loaded last. The app shows the
  picker when there is no last model.
* Good, because `prosemend download <file>` takes only a file name from the catalog, uses the dashboard's
  downloader, and prints its progress, its status (like a resume after a drop) and last the saved path as JSON lines.
  Stopping it with SIGINT keeps the `.part` file, exits with 130, and the next run resumes.
* Good, because the app then starts `prosemend -plain -engine llama -model <path>`. The server records the model when
  it loads, in the same models folder, so later launches start it with `-engine last`, as today. The app runs all
  three commands in the same folder for this.
* Bad, because the names `models` and `download` cannot be modes: a prompt file for a mode with one of these names
  is not reachable as `prosemend <mode>`.
* Bad, because to switch the model the app restarts the server, which takes a few seconds, as switching in the
  dashboard does.

### Confirmation

* `cmd/prosemend/models_test.go` checks the list (catalog order, downloaded, partial, own files, last model, no
  folder) and the download output (progress at most every 250 ms, status, path, only catalog files, stopped and
  failed downloads).
* Checked by hand on 2026-12-22: `prosemend models` in `dist/` lists the two downloaded models and the last one.
* Before Accepted: the app shows the picker on a fresh folder, downloads a model, starts it, and starts it again on
  the next launch.

## Pros and Cons of the Options

### Two commands, `prosemend models` and `prosemend download`, that print JSON

* Good, because the catalog and the downloader stay in one place, in Go.
* Good, because only local programs can run them, and the download is the user's own action in the app, as in the
  dashboard (ADR 0007).
* Neutral, because the JSON is an interface between the two programs; both are built from the same commit, in the
  same zip.
* Bad, because of the two reserved names above.

### HTTP endpoints on the running server: list, download, switch

* Good, because the app could switch the model without restarting the server, and later the dashboard could too.
* Bad, because the server would need to run with no model, and every endpoint that starts a download or a model
  needs protection from web pages: a page can send a POST to `127.0.0.1` without reading the answer.
* Bad, because it mixes model management into an API that is now only about texts.

### The catalog and a downloader in Swift

* Good, because the app would need nothing from prosemend.
* Bad, because there would be two catalogs to keep the same, and a second downloader without the resume, retry,
  stall and GGUF checks the Go one has.

## More Information

* The dashboard's picker can also download from a link to any GGUF file. The app offers only the catalog and the
  files already in the folder; a link stays the dashboard's job.
* Revisit when the app should switch models without a restart, or show a model's load progress; then endpoints on
  the server, with a token that only the app knows, are worth their complexity.
