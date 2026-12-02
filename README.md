# proofbridge

> [!WARNING]
> **This is a personal experiment.** It is not a product, and it may change or break at any time.

Fix typos, grammar and missing articles with a local model. Select text in any app, press a key, and the text is
replaced with the corrected version. Nothing leaves your Mac.

`proofbridge` does not run a model itself. It starts llama.cpp's `llama-server` as a child process and talks to it
over HTTP, on `127.0.0.1` only.

```
selected text ──▶ Quick Action ──▶ proofbridge fix ──HTTP──▶ proofbridge ──HTTP──▶ llama-server ──▶ GPU
  (hotkey)          (macOS)          (CLI client)            :8090                  (random port)   (Metal)
```

Design decisions are in [docs/adr](docs/adr/README.md).

## Quick test (no model)

Needs Go 1.26 or newer.

```sh
make build
./dist/proofbridge -engine fake      # or ./dist/proofbridge and pick "Fake engine"
```

Press `f`, type `teh cat`, press `enter`. The dashboard shows the change. From another terminal:

```sh
echo "i will recieve teh parcel" | ./dist/proofbridge fix
```

The fake engine fixes only a few known misspellings. It is for testing the whole path without a model.

## With a real model

1. Get `llama-server`: `brew install llama.cpp` puts it on `PATH`. A local build in
   `third_party/llama.cpp/build/bin/` or a file next to `proofbridge` also works, or pass `-llama-server <path>`.
2. Put a small instruction-tuned GGUF model in `models/`. Suggested: Gemma 3 4B instruct, Q4_K_M (about 2.5 GB).
   `proofbridge` does not download models ([ADR 0005](docs/adr/0005-bring-your-own-model.md)).
3. Run `./dist/proofbridge` and pick the model. The header turns to `● ready` when the model has loaded.

## Modes

| Mode | Route | What it does |
|---|---|---|
| `fix` | `POST /fix` | Spelling, grammar, punctuation, articles. Keeps your wording. If the answer rewrites more than 30% of the words (`-max-fix-change`), the original text is kept. Typo fixes like `teh` → `the` do not count as rewriting. |
| `polish` | `POST /polish` | Rewrites for clarity. Put a few paragraphs of your own writing in `style.md` to match your style. The file is read on every request. |

## Hotkey (macOS Quick Action)

1. Open **Automator** → New Document → **Quick Action**.
2. Set "Workflow receives current **text** in **any application**", and turn on **Output replaces selected text**.
3. Add **Run Shell Script**: shell `/bin/zsh`, pass input **to stdin**, script: `/full/path/to/proofbridge fix`
4. Save it as `proofbridge fix`.
5. System Settings → Keyboard → Keyboard Shortcuts → Services → Text: give `proofbridge fix` a key, for example
   `⌥⌘F`.

Make a second one with `proofbridge polish` if you want it. If `proofbridge` is not running or fails, the command
prints the original text and exits 1, so the selection is never lost.

## API

```sh
curl -s localhost:8090/fix -d '{"text":"teh cat"}' -H 'Content-Type: application/json'
# {"id":"r1","text":"the cat","changed":true,"engine":"fake","ms":151}
curl -s localhost:8090/fix --data-binary 'teh cat'      # a body that is not JSON is the text itself
curl -s localhost:8090/health                            # 200 ready, 503 loading or failed
```

Errors are JSON `{"error": "..."}`: 400 bad or empty text, 413 text over 64 KB, 503 no engine ready, 502 engine
failed.

## Flags

| Flag | Default | |
|---|---|---|
| `-port` | `8090` | API port on 127.0.0.1 |
| `-engine` | | `fake` or `llama`: start without the picker |
| `-model` | | model file for `-engine llama` |
| `-models-dir` | `models` | folder the picker lists |
| `-llama-server` | | `llama-server` binary |
| `-ctx` | `4096` | llama-server context size |
| `-style` | `style.md` | style examples for `polish` |
| `-max-fix-change` | `0.3` | rewrite guard for `fix` |
| `-plain` | | no TUI, print logs (needs `-engine`) |

`proofbridge fix|polish [-url http://127.0.0.1:8090] [-timeout 60s]` corrects stdin.

## Development

```sh
make test     # go vet + go test -race ./...
make build    # dist/proofbridge
```

Tests need no model and no llama.cpp: the llama-server process is tested with the test binary acting as a fake
server.
