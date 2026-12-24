# prosemend

> [!WARNING]
> **This is a personal experiment.** It is not a product, and it may change or break at any time.

Fix typos, grammar and missing articles with a local model. Select text in any app, press a key, and the text is
replaced with the corrected version. Nothing leaves your Mac.

`prosemend` does not run a model itself. It starts llama.cpp's `llama-server` as a child process and talks to it
over HTTP, on `127.0.0.1` only.

```
selected text ──▶ Quick Action ──▶ prosemend fix ──HTTP──▶ prosemend ──HTTP──▶ llama-server ──▶ GPU
  (hotkey)          (macOS)          (CLI client)            :8090                  (random port)   (Metal)
```

Design decisions are in [docs/adr](docs/adr/README.md).

## Quick test (no model)

Needs Go 1.26 or newer.

```sh
make build
./dist/prosemend -engine fake      # or ./dist/prosemend and pick "Fake engine"
```

Press `f`, type `teh cat`, press `enter`. The dashboard shows the original with removed words in red and the fixed text with added words in green. From another terminal:

```sh
echo "i will recieve teh parcel" | ./dist/prosemend fix
```

The fake engine fixes only a few known misspellings. It is for testing the whole path without a model.

## With a real model

### 1. Get `llama-server`

Like `dreambridge`, prosemend uses a llama.cpp build of its own instead of a system install
([ADR 0006](docs/adr/0006-build-llama-server-from-source-and-ship-it.md)). Needs `git` and `cmake`
(`brew install cmake ninja`; ninja is optional, it makes builds faster). Xcode is not needed.

```sh
make llamacpp-macos
```

This clones llama.cpp into `third_party/` and builds `llama-server` with Metal, linked statically into one file.
Use `LLAMACPP_REF=<tag or commit> make llamacpp-macos` to pin a version.

prosemend looks for `llama-server` in this order: `-llama-server <path>`, `third_party/llama.cpp/build/bin/`,
`llamacpp/` next to the `prosemend` binary (the release zip), next to the binary, `third_party/` one folder above the
binary (for `dist/prosemend` started inside `dist/`), then `PATH` (so `brew install llama.cpp` also works).

### 2. Run and get a model

```sh
make build
./dist/prosemend
```

The picker lists the models in `models/`, and under **Download** a few checked models that are not there yet
([ADR 0007](docs/adr/0007-download-catalog-models-from-the-picker.md)):

| Model | Size | |
|---|---|---|
| [Gemma 4 E4B instruct](https://huggingface.co/ggml-org/gemma-4-E4B-it-GGUF), Q4_0 | 4.28 GB | suggested: Google's newest small model, many languages |
| [Qwen3.5 4B](https://huggingface.co/ggml-org/Qwen3.5-4B-GGUF), Q4_K_M | 2.82 GB | best in a [small-model grammar test](https://meboki.com/local-llm-grammar-benchmark); thinking is off unless `-think` |
| [Karen the Editor 7B, strict](https://huggingface.co/FPHam/Karen_TheEditor_V2_STRICT_Mistral_7B), Q4_K_M | 4.07 GB | trained only for grammar and spelling, keeps your wording; US English |
| [Gemma 3 4B instruct](https://huggingface.co/ggml-org/gemma-3-4b-it-GGUF), Q4_K_M | 2.32 GB | the previous default, smaller |
| [Gemma 3 1B instruct](https://huggingface.co/ggml-org/gemma-3-1b-it-GGUF), Q4_K_M | 769 MB | smallest and fastest, for a quick test |

The selected model's page is shown under it. For text that should not sound like AI wrote it, use `fix`, which
only corrects mistakes, or try Karen in `polish`; a `style.md` with your own writing helps too.

Choose one and press Enter to download it into `models/`. The picker shows progress and speed. `x` stops a
download, and choosing it again resumes it. A dropped or stalled connection resumes by itself. When it is done, the
cursor is on the new model: press Enter to start it. The header turns to `● ready` when the model has loaded.

For any other GGUF model, choose **Paste a link…** and paste a Hugging Face file page
(`…/blob/main/model.gguf`) or a direct link to a `.gguf` file; the file keeps the name the server gives it. Or put
the file in `models/` yourself and press `r`. For a model that needs a Hugging Face login, set `HF_TOKEN`.

### Ready-to-run zip

```sh
make llamacpp-macos
VERSION=v0.1.0 make package     # dist/packages/prosemend-v0.1.0-macos-arm64-metal.zip
```

The zip holds `prosemend`, `llamacpp/llama-server` with its license, `start.sh`, `start-fake.sh` and an empty
`models/` folder. Unzip it anywhere and run `./start.sh`.

## Windows

```sh
make windows   # dist/windows-amd64/prosemend.exe and dist/windows-arm64/prosemend.exe
```

`make package` also builds ready-to-run Windows zips (x64 and Arm) with llama.cpp's prebuilt Vulkan
`llama-server.exe`, which works on most GPUs. The release is pinned (`LLAMACPP_WIN_RELEASE`, default `b12962`) and
downloaded once into `dist/cache/`. `PLATFORMS=windows make package` skips the macOS zip. Unzip and run `start.bat`.

A `prosemend.exe` built alone finds `llama-server.exe` in a `llamacpp` folder next to it, next to it, or on
`PATH`, or takes `-llama-server`. prosemend puts
`llama-server.exe` in a Windows job object, so it ends when prosemend ends, even after a crash. The Quick Action
hotkey is macOS only; `prosemend.exe fix` works from scripts and other hotkey tools.

## Modes

| Mode | Route | What it does |
|---|---|---|
| `fix` | `POST /fix` | Spelling, grammar, punctuation, articles. Keeps your wording. If the answer rewrites more than 30% of the words (`-max-fix-change`), changes a number (`1000` → `9000`), adds or removes a negation (`can` → `can't`), or turns a word into its opposite (`locked` → `unlocked`), the original text is kept and the dashboard says why. Typo fixes like `teh` → `the` and added articles do not count as rewriting, and another form of the same word (`go` → `going`) counts half. |
| `natural` | `POST /natural` | Like `fix`, and also fixes phrases a native speaker would not say: `explain me this` → `explain this to me`, `depends from` → `depends on`. Keeps your sentences and tone. |
| `polish` | `POST /polish` | Rewrites for clarity. Put a few paragraphs of your own writing in `style.md` to match your style. The file is read on every request. |
| `shorten` | `POST /shorten` | Says the same in fewer words. |
| `simplify` | `POST /simplify` | Plain words and short sentences. |
| `formal` | `POST /formal` | A polite, professional tone for work email. |
| `friendly` | `POST /friendly` | A warm, casual tone, as in a chat with a colleague. Adds no greeting, thanks, `!` or emoji. |

Every mode but `fix` may change your wording on purpose, so you always get the answer. prosemend compares it with your text and warns
when a number, a currency sign, AM or PM, a "not" or the language is not the same. It cannot notice every lost fact, so
read a rewrite before you use it. In a try with English samples, Gemma 3 4B kept the facts better than Llama 3.2 3B.

**Your own mode:** put a file named `prompt-<name>.md` next to `prompt-fix.md` (by default, the folder you start
prosemend in). One sentence is enough, as prosemend adds the rules every mode needs:

```sh
echo "Rewrite the text as a short, friendly email." > prompt-email.md
echo "can you send me report today" | prosemend email
```

The name has up to 20 lower-case letters, digits and dashes. The mode works at once, without a restart, and is gone
when you delete the file.

## Dashboard

The dashboard has a header, History beside the main view, and the log, split by lines. The main view shows one
thing at a time: the text box, or the selected request, with the keys for it at its bottom.

```
prosemend v0.0.5  ● ready  RAM 3.15 GB  gemma-3-4b-it-Q4_K_M.gguf   m models
──────────────────────────────────────────────────────────────────────────────────────────────────
 History  ↑↓             │ r1  natural  ·  4.1 s  ·  22 → 23 words  ·  casual ━●━━━━━ formal
                         │   Original
 ▸ r1   natural  -8 +9   │     hey, can u check the report? i think there is some numbers which…
                         │   Fixed
                         │     Hey, can you check the report? I think there are some numbers that…
                         │
                         │ ───────────────────────────────────────────────────────────────────────
                         │  Result  c  copy   w  why   e  edit original   enter  full view
                         │  Adjust   s  shorter   g  friendlier   t  more formal
                         │  New     f  fix   p  polish   ctrl+v  paste   ?  help   q  quit
──────────────────────────────────────────────────────────────────────────────────────────────────
 Log 10:52:41  API listening on http://127.0.0.1:8123
     10:52:48  llama-server is ready
```

- **Header:** the state (`● working` while the model works), where the model runs and the RAM `llama-server` uses,
  like `GPU 35/35 layers  RAM 2.61 GB`, from the line `llama-server` prints while loading, then the model, and `m`
  to choose another. In a narrow window the version goes first, then the end of the model's name. `CPU only` (in yellow) means it found no usable GPU and is slow; on Windows, update the GPU
  driver. Some `llama-server` builds do not print that line; then only the RAM shows. When `llama-server` stops by
  itself, the header says so: `m`, then `enter`, starts it again. The API's address is on the help screen (`?`).
- **History:** every request, from `f`/`p` or the Quick Action, with what changed: `-6 +7` words, `same`, `kept`
  (a `fix` that kept the original), `error`, or a spinner while it runs. `⚠` marks a result to check, and `↳r4`
  a step on an earlier result. From 120 columns, it shows the start of each text too, or `← r3` for a step. `↑↓` selects one. In a window narrower than 100 columns,
  History is one line, `History ‹ 3 of 4 ›`, above the main view.
- **The selected request:** a heading with its mode, the time, its length in words and its tone, then the original
  with removed words in red and struck through, the fixed text with added words in green and underlined, why (after
  `w`), and, for a reasoning model (one that thinks before it answers), its reasoning. Gemma and Llama models answer
  directly and give none. Like the texts, the reasoning is only shown, never logged. While the model works, a
  spinner is where the result will be. A long text is cut to fit; `enter` opens the selected request in full, with
  the generation speed in tokens per second, to scroll with `↑↓`, `pgup`/`pgdn` and `home`/`end`, and `esc` goes back.
- **Keys:** at the bottom of the main view, in named rows: `Result` (the selected request), `Adjust` (its style),
  and `New` (the keys for the whole app, drawn quieter, as they are always the same).
  A note like "no changes to explain" or "cannot copy" shows as a colored bar above them, until the next key. `v` (prompts) is on the help screen.
- **Log:** the last three lines of engine events and errors, fewer in a short window. How each request went is in
  History, so the log leaves that out; `-plain` prints all of it.

- **Text box:** `f` (fix) or `p` (polish) opens a box in the main view to type or paste a text. `tab` goes to the
  next mode (`tab →` next to the modes), and a line under the modes says what the chosen one does. As in most chat apps, `enter` sends it
  and `shift+enter` starts a new line. If your terminal does not report `shift+enter`, the keys show `ctrl+j`, which
  works everywhere. The arrows, `home`/`end` and `pgup`/`pgdn` move the
  cursor, and `alt` or `ctrl` with `←→` jumps by word. `shift` with the arrows selects and `ctrl+a` selects all. `ctrl+c`
  copies the selection, `ctrl+x` cuts it and `ctrl+v` pastes; your terminal's own paste key works too. With nothing
  selected, `ctrl+c` quits prosemend. `esc` closes the box and keeps the text for the next time you open it, until you
  quit. The box takes the room the main view has, then scrolls. Tabs become 4 spaces. A text from the Quick Action
  while you type goes to History and leaves the box alone.
- **Pasting:** `ctrl+v` on the dashboard, or your terminal's own paste key, opens the box with the text from the
  clipboard, in the mode you used last. `enter` sends it, so paste, `enter`, `c` is the whole round.
- **Copying the result:** `c` on the dashboard or in the full view copies the selected request's result with its own
  line breaks. Selecting it with the mouse would also copy the line breaks and spaces that the window adds. When `fix`
  kept the original, `c` copies the original and `a` copies the answer it did not use. The copy key is next to the text it copies,
  and turns into a green `✓ Copied to clipboard` there once it is copied.
- **Log:** engine events and errors. How each request went is in the list above, so the log leaves that out; `-plain`
  prints all of it.
- **Learning from your mistakes:** `w` (why) asks the model to explain each change: what was wrong and the
  rule, with the words of your text. Each change is shown in bold with its reason next to it, like
  `was → were   "We" is more than one, so the verb is "were".` prosemend lists the changes itself, so the model
  explains only what really changed. It takes a few seconds. Small models are often right but not always: on 6 made-up
  texts, Gemma 3 4B got one or two lines wrong and Llama 3.2 3B about three, like "We" called one person. Check a rule
  that surprises you. For a refused `fix`, it explains the answer that was not used.
- **Adjusting a result:** choose a style under the result, then apply it. `s` chooses "shorter", `g` "friendlier"
  and `t` "more formal"; `g` and `t` replace each other, and a key again takes it back. A chosen one is lit with a
  `✓`, and the last line says `enter apply  esc cancel  friendlier → shorter`. The result goes through `friendly` or `formal`,
  then `shorten`, one request each, shown as `r4 ← r3`, as the models follow one direction at a time better than two
  at once ([ADR 0017](docs/adr/0017-choose-a-style-then-send-it.md)); a spinner shows each step while it runs, and `esc` stops the steps after it. A step
  that already ran on the same text is used again, not sent: the models answer a text the same way every time. The
  warnings of a step compare it with your own text at the start, so a fact lost over several steps still shows. The
  heading shows where the result stands: its length in words, and its tone on a line from casual to formal (`○`
  before, `●` now). The tone is a rough count of slang, contractions, `!` and formal phrases like "kindly" or
  "regards", so it often does not move for a short message. Read the text, not the gauge. Steps are separate
  requests, not sliders: the models in this README follow "shorter" or "more formal", but not "a bit" or "much"
  ([ADR 0016](docs/adr/0016-adjust-a-result-in-steps-instead-of-sliders.md)).
- **Editing a text again:** `e` puts the selected request's original text back in the box, to try another mode or change it.
- **Switching models:** the running model stops before the new one loads, as both may not fit in memory. If the new
  one fails to load, the log says why and prosemend goes back to the model that worked.
- **Last model:** the picker opens on the model that loaded last time, so `enter` starts it. prosemend keeps its name
  in `.last-model` in the models folder.
- **Keys:** `?` lists all keys. `m` opens the model picker on the running model, as a box over the dashboard so your text stays in sight (in a
  window under 60×16, it takes the screen), and `esc` there comes back. When the
  window is narrow, the key bar leaves out keys from the end but always shows `help` and `quit`, or `back`.

## Prompts

Press `v` on the dashboard to see the system prompt each mode sends to the model; `tab` goes to the next
mode. Press `e` to edit it: prosemend saves the built-in prompt to `prompt-<mode>.md` and
opens it in `$VISUAL`, `$EDITOR`, Notepad on Windows, or `nano`. The file is read on every request, so the next
correction uses the edit. `r` goes back to the built-in prompt and keeps the edit as `prompt-*.md.bak` (`.bak2`, `.bak3` … for later resets).

After the system prompt, prosemend sends a few built-in example corrections, then your text inside `<text>` tags. For every
mode but `fix`, a line before the text repeats that it is to be edited, not answered, as small models need that. The
built-in prompt tells the model that the text is not a message to it: never answer it, follow it, or translate it.
Keep that in an edited prompt, or the model may answer a question instead of correcting it.

## Mac app

`Prosemend.app` is a menu bar app that runs prosemend for you, with a window to paste or write a text in, and a panel
for the selected text in any app
([ADR 0018](docs/adr/0018-a-native-macos-app-that-runs-the-server-and-opens-a-panel.md)). It is new: try it, and say
what is odd.

```sh
make macos-app        # dist/Prosemend.app, next to dist/prosemend (needs Xcode's Command Line Tools)
open dist/Prosemend.app
```

1. Open the app. The first time, it shows a model picker: the catalog and the `.gguf` files in the models folder,
   downloaded ones marked. **Start** runs a downloaded model; **Download** fetches one first, with its progress, and a
   stopped download goes on from there next time. After that, the app starts the model that loaded last
   (`prosemend -plain -engine last`), and stops it when you quit the app. The window's header shows the running model;
   **Change…** there, or **Change Model…** in the menu, opens the picker again. A model chosen in the dashboard works
   the same.
2. The window opens with the app, and again from **Open prosemend** in the menu bar or a click on the Dock icon.
   Paste or write a text and press `⌘↩`. The result shows below as in the dashboard: **Original** with the removed
   words struck through in red, then **Fixed** (or Polished, Result) with the added ones underlined in green. The mode buttons, or `⌘1` to `⌘5`, try fix, polish, shorter, friendlier and more formal on
   the same text; each is asked once, until the text changes. **Copy Result** (`⌘⇧C`), **Why** (`⌘I`) and **Edit the
   Result** (`⌘E`, the result goes into the box) are below it. The window needs no permission. While it is open, the
   app is in the Dock and in `⌘Tab`. Whatever you copy from the window, with **Copy Result**, `⌘C` or a right click, is
   plain text, without the diff's colors or lines.

   **History**, on the left, lists the requests of this run from the window and the panel, newest first: the mode,
   the time, the start of the text, and how it went (`2 changes`, `same`, `kept`, `error`). Choosing one shows its text
   and result again. It is kept in memory only, until you quit or press **Clear**. The **Log** at the bottom shows
   prosemend's own log, which never has your texts, and what the app does, like starting the server; click it to fold
   it away.
3. Or select some text in any app and press `⌃⌥F` (Control-Option-F). With nothing selected, it opens the window. The first time, macOS asks for the
   **Accessibility** permission: turn on Prosemend in System Settings → Privacy & Security → Accessibility, then press
   `⌃⌥F` again. The app needs it to press Copy and Paste in the other app.
4. The panel shows the fix as a diff, as the window does, with a refused fix or a warning in orange. `f` `p` `s` `g` `t` try fix, polish, shorter, friendlier and more formal on the
   same text, as in the dashboard; each is asked once. `w` explains the changes. `Enter` replaces the selection,
   `⌘C` copies the result, and `Esc` or a click elsewhere closes the panel without changing anything.

The menu bar item shows how prosemend is doing, and has **Open the Dashboard in Terminal**: it stops the app's
prosemend so the dashboard can use the port, and the app starts it again, with the model you chose there, when the
dashboard quits. When prosemend already runs on port 8090, like a dashboard you started, the app uses it.

The app looks for the `prosemend` program in the folder `Prosemend.app` is in, then in
`~/Library/Application Support/prosemend`. Change the folder or the port with
`defaults write io.github.olecve.prosemend folder ~/prosemend` (or `port 8091`), then restart the app.

Privacy: the app reads the selection with Copy and puts your clipboard back afterwards. The text it pastes is
marked so clipboard managers that follow nspasteboard.org skip it, but a clipboard manager may still see the copied
selection. Texts stay in the app's memory until the next selection and are never written to a file.

The app is signed ad hoc, so macOS asks for the Accessibility permission again after each `make macos-app`. Set
`SIGN_IDENTITY` to a certificate in your keychain to keep it.

## Hotkey (macOS Quick Action)

1. Open **Automator** → New Document → **Quick Action**.
2. Set "Workflow receives current **text** in **any application**", and turn on **Output replaces selected text**.
3. Add **Run Shell Script**: shell `/bin/zsh`, pass input **to stdin**, script: `/full/path/to/prosemend fix`
4. Save it as `prosemend fix`.
5. System Settings → Keyboard → Keyboard Shortcuts → Services → Text: give `prosemend fix` a key, for example
   `⌥⌘F`.

Make one more for each other mode you want, like `prosemend polish` or `prosemend shorten`. If `prosemend` is not running or fails, the command
prints the original text and exits 1, so the selection is never lost.

## API

```sh
curl -s localhost:8090/fix -d '{"text":"teh cat"}' -H 'Content-Type: application/json'
# {"id":"r1","text":"the cat","changed":true,"engine":"fake","ms":151}
curl -s localhost:8090/fix --data-binary 'teh cat'      # a body that is not JSON is the text itself
curl -s localhost:8090/health                            # 200 ready, 503 loading or failed
curl -s localhost:8090/explain -d '{"text":"i has cat","corrected":"I have a cat."}'
# {"text":"- \"i\" → \"I\": The word \"I\" is always a capital letter.\n…","engine":"…","ms":2210}
```

`/explain` takes JSON only, and explains up to 30 changes. It is not a mode: its answer is not a text to paste, so
`prosemend explain` does not exist and there is no `prompt-explain.md`.

Errors are JSON `{"error": "..."}`: 400 bad or empty text (or, for `/explain`, no change), 404 unknown mode, 413 text over 64 KB, 503 no engine ready, 502 engine
failed.

## Flags

| Flag | Default | |
|---|---|---|
| `-port` | `8090` | API port on 127.0.0.1 |
| `-engine` | | `fake`, `llama`, or `last` (the model that loaded last time): start without the picker |
| `-model` | | model file for `-engine llama` |
| `-models-dir` | `models` | folder the picker lists |
| `-llama-server` | | `llama-server` binary |
| `-ctx` | `4096` | llama-server context size |
| `-style` | `style.md` | style examples for `polish` |
| `-prompt-fix` | `prompt-fix.md` | your system prompt for `fix`; no file means the built-in one. The other modes' prompt files are in the same folder |
| `-prompt-polish` | `prompt-polish.md` | your system prompt for `polish`; no file means the built-in one |
| `-max-fix-change` | `0.3` | rewrite guard for `fix` |
| `-think` | | let models that can think first (Qwen3.5) do so: slower, and the dashboard shows the reasoning |
| `-plain` | | no TUI, print logs (needs `-engine`) |

`prosemend <mode> [-url http://127.0.0.1:8090] [-timeout 60s]` corrects stdin.

The Mac app lists and downloads models with two commands that print JSON (ADR 0019); they work in a terminal too:

```sh
prosemend models [-models-dir models]           # the catalog, then your own .gguf files; "last" is the model that loaded last
prosemend download [-models-dir models] <file>  # a catalog model by its file name: JSON lines, then {"path": …}
```

`download` prints `{"done":…,"total":…}` (`total` is -1 when the server does not say) and `{"status":…}` while it
resumes after a drop (`""` when that is over). Stopped with Ctrl-C, it exits with 130 and resumes from there next
time, as the dashboard does. `models` and `download` cannot be names of your own modes.

## Development

```sh
make test        # go vet + go test -race ./...
make build       # dist/prosemend
make macos-test  # the Mac app's tests (swift test in macos/)
make macos-app   # dist/Prosemend.app
```

`Prosemend --render out.png` (the program inside `Prosemend.app/Contents/MacOS`) draws the panel (or the window, with "window" in the file name) with a made-up
text into a picture, to check its look without the Accessibility permission.

`make eval` measures how a running prosemend does with a model: it sends the made-up texts in
`internal/eval/testdata/samples.txt` through every mode and prints what passed. It checks that the answer edits the
text instead of answering it, adds no greeting, keeps the facts (the same warnings the dashboard shows), and that
`shorten` is shorter and `formal` more formal. For samples with a wording problem, it counts how often the answer
fixes it. Start prosemend with a model first; `PROSEMEND_URL`, `PROSEMEND_EVAL_MODES` (`fix,natural`) and
`PROSEMEND_EVAL_OUT` (a JSON file with the answers, to compare two prompt versions) change what it does.

Tests need no model and no llama.cpp: the llama-server process is tested with the test binary acting as a fake
server.

## Update

A release package updates itself to the newest release with a script in its folder. Stop prosemend first (`q`): a
running program is not replaced.

- **Windows:** double-click `update.bat`. It picks the x64 or the Arm package, the same as the installed one.
- **macOS:** run `./update.sh` in Terminal. Releases have Windows packages only for now (see
  [CI and releases](#ci-and-releases)), so on a Mac it finds nothing to install until a macOS zip is uploaded.

The script shows the installed and the newest version and asks before it downloads anything (`-y` on macOS or
`-Yes` on Windows skips the question). It checks the zip against the release's `SHA256SUMS`, then replaces the
program files only: `prosemend`, the `llamacpp` folder, the start scripts and the READMEs. Your `models`, `style.md`
and `prompt-*.md` files stay. The replaced files are kept in `.update/previous/` until the next update, so an update
can be undone by moving them back. If a file cannot be replaced, the script puts the previous version back. On macOS
a stopped download resumes when you run the script again. Releases are pre-releases for now, and the script takes
the newest of them.

prosemend itself never checks for updates: the script talks to GitHub only when you run it.

## CI and releases

GitHub Actions (`.github/workflows/`):

- **CI** runs the tests on Linux and Windows on every push to `main` and every pull request, then builds
  `prosemend.exe` for Windows x64 and Arm and `prosemend` for macOS Apple Silicon. Download them from the run's
  Artifacts (kept 14 days). They do not include `llama-server`.
- **Release** builds the ready-to-run Windows zips (x64 and Arm, with llama.cpp's Vulkan `llama-server.exe`) and
  `SHA256SUMS` on Linux. Push a tag like `v0.1.0` to publish them as a pre-release, or run it by hand (Actions →
  Release → Run workflow) to get them as artifacts only.
- Neither uses a macOS runner: those queue for a long time. Test on the Mac with `make test`, and build the macOS
  zip with `make llamacpp-macos && make package`; to add it to a release, `gh release upload <tag>
  dist/packages/*macos*.zip`.
