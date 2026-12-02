# Run the Model in a llama-server Child Process

## Status

Accepted

## Context and Problem Statement

proofbridge fixes typos, grammar and missing articles in English text, locally on an Apple Silicon Mac. Missing
articles ("I went to store") are the main mistake to catch, and rule-based checkers catch only some of them, so a
small language model does the work.

The author asked for something "self contained", like the sibling project `dreambridge`
(`github.com/olecve/dreambridge`), and explicitly without Ollama. `dreambridge` solves the same shape of problem for
images: a pure-Go program starts stable-diffusion.cpp's `sd-server` as a child process and talks to it over HTTP.

Decided by olecve on 2026-12-02.

How should proofbridge run the language model?

## Decision Drivers

* No background service or app to install and keep running besides proofbridge itself (no Ollama)
* Uses the Mac's GPU (Metal), so a 3–8B model answers in a second or two
* Runs any GGUF model, so the model can change without code changes
* Keeps proofbridge pure Go (see [ADR 0002](0002-pure-go-with-bubble-tea.md))
* Testable without a model

## Considered Options

* `llama-server` child process, managed by proofbridge
* Ollama
* llama.cpp linked into proofbridge through cgo
* Apple MLX (Python `mlx-lm` or Swift)
* Rule-based checker only (Harper or LanguageTool)

## Decision Outcome

Chosen option: "`llama-server` child process, managed by proofbridge", because it is the only option that runs any
GGUF model on Metal with nothing else installed or running, and it keeps proofbridge pure Go. It is the same pattern
as `dreambridge`, so the process handling and the tests carry over.

### Consequences

* Good, because proofbridge starts `llama-server` on a free port on `127.0.0.1` when a model is picked and stops it
  on quit or on a model change. Nothing keeps running after proofbridge quits.
* Good, because `brew install llama.cpp` is enough to get `llama-server`. A local build or an explicit path also
  works (`llama.Find`).
* Good, because the engine uses llama-server's OpenAI-compatible `/v1/chat/completions` route, which is stable and
  documented.
* Bad, because the user still has to get `llama-server` separately. The picker marks model rows "needs
  llama-server" and explains where it looks.
* Bad, because a crash in `llama-server` shows up only through its exit and output. proofbridge keeps the last 40
  output lines and shows the last 8 in the dashboard.

### Confirmation

* `internal/llama/process_test.go` starts the test binary as a fake `llama-server`, waits for `/health`, stops it,
  and checks that a crash keeps its output. No model or llama.cpp is needed.
* `internal/engine/engine_test.go` tests the chat request and error handling against a mock server.
* Not yet confirmed with a real model: the first run with Gemma 3 4B must show `● ready` and correct a sentence
  with missing articles.

## Pros and Cons of the Options

### `llama-server` child process, managed by proofbridge

* Good, because it runs any GGUF model with Metal.
* Good, because the HTTP boundary keeps proofbridge free of cgo and lets tests use a mock server.
* Good, because it reuses the `dreambridge` design the author already knows.
* Neutral, because the model loads again on every start (a few seconds for a 4B model).
* Bad, because `llama-server` is a separate binary to install.

### Ollama

* Good, because it handles model downloads and updates.
* Bad, because it is a background service with its own model store, which the author explicitly did not want.

### llama.cpp linked into proofbridge through cgo

* Good, because it would give one binary with nothing else to install.
* Bad, because cgo breaks `CGO_ENABLED=0` builds and needs the C++ toolchain and Metal build for every build.
* Bad, because a crash in llama.cpp would take the TUI down with it.

### Apple MLX (Python `mlx-lm` or Swift)

* Good, because MLX is fast on Apple Silicon.
* Bad, because it needs a Python environment or a Swift app, and models in MLX format instead of GGUF.

### Rule-based checker only (Harper or LanguageTool)

* Good, because it needs no model and answers instantly.
* Bad, because it misses many missing articles, which are the main mistake to fix.
* Bad, because it cannot do the `polish` mode ([ADR 0004](0004-fix-and-polish-modes-with-a-rewrite-guard.md)).

## More Information

* `internal/llama/process.go`, `internal/engine/llama.go`, `cmd/proofbridge/bridge.go`
* llama-server is started with `-m <model> --host 127.0.0.1 --port <free port> -c 4096 -ngl 99`.
* Revisit when a GGUF model that proofbridge needs does not run in `llama-server`, or when a Harper-style rule
  engine catches missing articles well enough to drop the model for `fix`.
