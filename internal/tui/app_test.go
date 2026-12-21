package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	dl "github.com/olecve/prosemend/internal/download"
	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
	"github.com/olecve/prosemend/internal/textdiff"
)

// fakeBackend records calls and runs Try through the real server code with
// the fake engine, so events look like the real ones.
type fakeBackend struct {
	state    *State
	dir      string // ModelsDir; "models" when empty
	models   []ModelFile
	llamaErr error
	startErr error
	started  []Choice
	tries    []string
	quiet    bool   // Try adds no event: the test adds them
	last     Choice // what Last returns
	// Explain's calls and its error.
	explained  []string
	explainErr error
}

func (f *fakeBackend) Addr() string { return "http://127.0.0.1:8090" }
func (f *fakeBackend) ModelsDir() string {
	if f.dir == "" {
		return "models"
	}
	return f.dir
}
func (f *fakeBackend) Models() []ModelFile {
	if f.dir != "" {
		return scanDir(f.dir)
	}
	return f.models
}
func (f *fakeBackend) LlamaServer() (string, error) {
	if f.llamaErr != nil {
		return "", f.llamaErr
	}
	return "/bin/llama-server", nil
}
func (f *fakeBackend) Start(c Choice) error {
	if f.startErr != nil {
		return f.startErr
	}
	f.started = append(f.started, c)
	f.state.SetStatus(Status{Engine: "fake", Ready: true})
	return nil
}
func (f *fakeBackend) Last() (Choice, bool) { return f.last, f.last != Choice{} }
func (f *fakeBackend) Explain(text, corrected string) (string, error) {
	f.explained = append(f.explained, text+" → "+corrected)
	return "- because", f.explainErr
}
func (f *fakeBackend) Try(mode engine.Mode, text string) {
	f.tries = append(f.tries, string(mode)+":"+text)
	if f.quiet {
		return
	}
	out, _ := engine.Fake{}.Correct(context.Background(), engine.Request{Mode: mode, Text: text})
	f.state.AddEvent(server.Event{ID: "r1", Mode: mode, Start: time.Now(), Input: text, Output: out.Text})
}

func newTestModel(f *fakeBackend, start *Choice) model {
	f.state = NewState()
	m := newModel(Options{Backend: f, State: f.state, Version: "test", Start: start})
	m.width, m.height = 100, 30
	return m
}

func key(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "shift+enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "shift+left":
		return tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift}
	}
	if c, ok := strings.CutPrefix(s, "ctrl+"); ok {
		return tea.KeyPressMsg{Code: rune(c[0]), Mod: tea.ModCtrl}
	}
	return tea.KeyPressMsg{Code: rune(s[0]), Text: s}
}

// send feeds msgs to m. A Start command from a key press is run, and its
// result fed back, as Bubble Tea would.
func send(m model, msgs ...tea.Msg) model {
	for _, msg := range msgs {
		next, cmd := m.Update(msg)
		m = next.(model)
		if _, isKey := msg.(tea.KeyPressMsg); isKey && cmd != nil {
			if started, ok := cmd().(startedMsg); ok {
				m = send(m, started)
			}
		}
	}
	return m
}

func screenText(m model) string { return ansi.Strip(m.View().Content) }

func TestPickerListsModelsAndFake(t *testing.T) {
	f := &fakeBackend{models: []ModelFile{{Path: "models/gemma-3-4b-it-Q4_K_M.gguf", Size: 2_500_000_000}}}
	m := newTestModel(f, nil)
	s := screenText(m)
	for _, want := range []string{"Choose an engine", "gemma-3-4b-it-Q4_K_M.gguf", "2.33 GB", "Fake engine", "llama-server: /bin/llama-server"} {
		if !strings.Contains(s, want) {
			t.Errorf("picker lacks %q:\n%s", want, s)
		}
	}
	m = send(m, key("down"), key("enter"))
	if len(f.started) != 1 || !f.started[0].Fake {
		t.Fatalf("started %+v, want the fake engine", f.started)
	}
	if m.screen != screenDashboard {
		t.Error("enter did not open the dashboard")
	}
}

func TestPickerWithoutLlamaServer(t *testing.T) {
	f := &fakeBackend{
		models:   []ModelFile{{Path: "models/m.gguf", Size: 1 << 30}},
		llamaErr: errors.New("llama-server not found"),
	}
	m := newTestModel(f, nil)
	if s := screenText(m); !strings.Contains(s, "needs llama-server") {
		t.Errorf("model row does not say it needs llama-server:\n%s", s)
	}
	m = send(m, key("enter"))
	if len(f.started) != 0 || m.screen != screenPicker {
		t.Error("started a model without llama-server")
	}
	if s := screenText(m); !strings.Contains(s, "llama-server not found") {
		t.Errorf("no error shown:\n%s", s)
	}
}

func TestPickerWithoutModels(t *testing.T) {
	m := newTestModel(&fakeBackend{}, nil)
	if s := screenText(m); !strings.Contains(s, "No models yet") {
		t.Errorf("no hint about the models folder:\n%s", s)
	}
}

func TestTryFixShowsDiff(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	if m.screen != screenDashboard {
		t.Fatal("Start option did not open the dashboard")
	}
	m = send(m, key("f"))
	for _, r := range "teh cat" {
		m = send(m, key(string(r)))
	}
	m = send(m, key("backspace"), key("t"))
	if s := screenText(m); !strings.Contains(s, "┃ teh cat") {
		t.Errorf("input line not shown:\n%s", s)
	}
	m = send(m, key("enter"), tickMsg(time.Now()))
	if len(f.tries) != 1 || f.tries[0] != "fix:teh cat" {
		t.Fatalf("tries = %q", f.tries)
	}
	s := screenText(m)
	for _, want := range []string{"● ready", "r1", "-1 +1", "r1  fix", "Original", "teh cat", "Fixed", "the cat"} {
		if !strings.Contains(s, want) {
			t.Errorf("dashboard lacks %q:\n%s", want, s)
		}
	}
}

func TestPasteAndCancel(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	m = send(m, key("p"), tea.PasteMsg{Content: "pasted text"})
	if s := screenText(m); !strings.Contains(s, "┃ pasted text") {
		t.Errorf("paste not shown:\n%s", s)
	}
	m = send(m, key("esc"))
	if m.inputMode != "" || len(f.tries) != 0 {
		t.Error("esc did not cancel")
	}
	// q in the input box is text, not quit.
	m = send(m, key("f"))
	if _, cmd := m.Update(key("q")); cmd != nil {
		t.Error("q quit while typing")
	}
}

func TestDashboardShowsFailure(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.SetStatus(Status{Engine: "llama-server (m.gguf)", Err: "llama-server exited: exit status 1", Detail: []string{"error: failed to load model"}})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Start: time.Now(), Input: "x", Err: errors.New("no engine started")})
	m = send(m, tickMsg(time.Now()))
	s := screenText(m)
	for _, want := range []string{"● failed", "exit status 1", "failed to load model", "error", "no engine started"} {
		if !strings.Contains(s, want) {
			t.Errorf("dashboard lacks %q:\n%s", want, s)
		}
	}
}

func TestRejectedFixShowsAnswer(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Start: time.Now(),
		Input: "short text", Output: "short text", Rejected: true, RejectedAnswer: "long rewrite", RejectReason: "changes 90% of the words", Ratio: 0.9})
	m = send(m, tickMsg(time.Now()))
	s := screenText(m)
	for _, want := range []string{"kept", "which fix mode does not allow", "Original (kept)", "short text", "Answer (not used)", "long rewrite"} {
		if !strings.Contains(s, want) {
			t.Errorf("dashboard lacks %q:\n%s", want, s)
		}
	}
}

func TestSelectionFollowsNewest(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	for _, id := range []string{"r1", "r2", "r3"} {
		f.state.AddEvent(server.Event{ID: id, Mode: engine.ModeFix, Input: id, Output: id})
	}
	m = send(m, tickMsg(time.Now()))
	if m.selectedID != "r3" {
		t.Fatalf("selected %q, want newest", m.selectedID)
	}
	m = send(m, key("up"))
	f.state.AddEvent(server.Event{ID: "r4", Mode: engine.ModeFix})
	m = send(m, tickMsg(time.Now()))
	if m.selectedID != "r2" {
		t.Errorf("selected %q after moving up and a new event, want r2", m.selectedID)
	}
	m = send(m, key("down"), key("down"), tickMsg(time.Now()))
	if m.selectedID != "r4" || !m.follow {
		t.Errorf("selected %q follow %v, want newest and following", m.selectedID, m.follow)
	}
}

func TestSelectionSurvivesDroppedEvents(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	for i := range maxEvents {
		f.state.AddEvent(server.Event{ID: fmt.Sprintf("r%d", i+1), Mode: engine.ModeFix})
	}
	m = send(m, tickMsg(time.Now()), key("up"))
	if m.selectedID != "r99" {
		t.Fatalf("selected %q, want r99", m.selectedID)
	}
	for i := range 10 {
		f.state.AddEvent(server.Event{ID: fmt.Sprintf("r%d", maxEvents+i+1), Mode: engine.ModeFix})
	}
	m = send(m, tickMsg(time.Now()))
	if m.selectedID != "r99" || !strings.Contains(screenText(m), "r99  fix") {
		t.Errorf("selection moved to %q after old events were dropped", m.selectedID)
	}
	// Once the selected event itself is dropped, the oldest is selected.
	for i := range maxEvents {
		f.state.AddEvent(server.Event{ID: fmt.Sprintf("s%d", i+1), Mode: engine.ModeFix})
	}
	m = send(m, tickMsg(time.Now()))
	if m.selectedID != "s1" {
		t.Errorf("selected %q after the selected event was dropped, want the oldest", m.selectedID)
	}
}

func TestStartFailureKeepsPicker(t *testing.T) {
	f := &fakeBackend{startErr: errors.New("model not found: models/m.gguf")}
	f.models = []ModelFile{{Path: "models/m.gguf", Size: 1}}
	m := newTestModel(f, nil)
	next, cmd := m.Update(key("enter"))
	m = next.(model)
	if !m.starting || cmd == nil || len(f.started) != 0 {
		t.Fatal("enter did not start in the background")
	}
	if s := screenText(m); !strings.Contains(s, "Starting…") {
		t.Errorf("no starting note:\n%s", s)
	}
	m = send(m, cmd())
	if m.screen != screenPicker || m.starting || !strings.Contains(screenText(m), "model not found") {
		t.Errorf("failed start: screen %v starting %v\n%s", m.screen, m.starting, screenText(m))
	}
}

func TestShortTerminalKeepsKeyBar(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: "teh", Output: "the"})
	for _, h := range []int{3, 10, 14} {
		m.height = h
		m = send(m, tickMsg(time.Now()))
		lines := strings.Split(screenText(m), "\n")
		if len(lines) != h || !strings.Contains(strings.Join(lines, "\n"), "quit") {
			t.Errorf("height %d: %d lines, last %q", h, len(lines), lines[len(lines)-1])
		}
	}
}

func TestLogsSince(t *testing.T) {
	s := NewState()
	for i := range maxLogs + 10 {
		s.Logf("line %d", i)
	}
	lines, n := s.LogsSince(0)
	if len(lines) != maxLogs || n != maxLogs+10 || lines[0].Text != "line 10" {
		t.Errorf("LogsSince(0) = %d lines from %q, n %d", len(lines), lines[0].Text, n)
	}
	s.Logf("new")
	lines, n = s.LogsSince(n)
	if len(lines) != 1 || lines[0].Text != "new" || n != maxLogs+11 {
		t.Errorf("LogsSince(n) = %+v, %d", lines, n)
	}
}

// fileBackend lists the .gguf files in a real folder, like the bridge.
func fileBackend(t *testing.T) *fakeBackend {
	t.Helper()
	return &fakeBackend{dir: t.TempDir()}
}

func scanDir(dir string) []ModelFile {
	var out []ModelFile
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".gguf" {
			info, _ := e.Info()
			out = append(out, ModelFile{Path: filepath.Join(dir, e.Name()), Size: info.Size()})
		}
	}
	return out
}

// runDownload feeds the download's messages back into m until it ends.
func runDownload(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	for cmd != nil {
		msg := cmd()
		next, c := m.Update(msg)
		m = next.(model)
		if _, done := msg.(dlDoneMsg); done {
			return m
		}
		cmd = c
	}
	t.Fatal("download ended without a done message")
	return m
}

func newDownloadModel(f *fakeBackend, fetch DownloadFunc) model {
	f.state = NewState()
	m := newModel(Options{Backend: f, State: f.state, Version: "test", Download: fetch})
	m.width, m.height = 120, 40
	return m
}

func TestPickerOffersCatalogDownloads(t *testing.T) {
	f := fileBackend(t)
	// The first catalog model is already there; the second was stopped halfway.
	if err := os.WriteFile(filepath.Join(f.dir, Catalog[0].File), []byte("gguf"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The second was stopped halfway (a .part file and its record); the
	// third has a .part file without a record, which cannot resume.
	for _, name := range []string{Catalog[1].File + ".part", Catalog[1].File + ".part.json", Catalog[2].File + ".part"} {
		if err := os.WriteFile(filepath.Join(f.dir, name), []byte("gg"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := newDownloadModel(f, func(context.Context, string, string, func(int64, int64)) (string, error) { return "", nil })
	s := screenText(m)
	if strings.Contains(s, "↓ "+Catalog[0].Name) {
		t.Errorf("offers a model that is already downloaded:\n%s", s)
	}
	for _, want := range []string{"Download", "↓ " + Catalog[1].Name, "partly downloaded, Enter resumes", "↓ " + Catalog[2].Name, humanSize(Catalog[2].Size)} {
		if !strings.Contains(s, want) {
			t.Errorf("picker lacks %q:\n%s", want, s)
		}
	}
	if strings.Count(s, "partly downloaded") != 1 {
		t.Errorf("a .part file without its record is shown as resumable:\n%s", s)
	}

	// Without a download function there is no Download list.
	m = newTestModel(&fakeBackend{}, nil)
	if s := screenText(m); strings.Contains(s, "↓ "+Catalog[0].Name) || strings.Contains(s, "download") || strings.Contains(s, "Paste a link") || !strings.Contains(s, "No models yet. Put a .gguf file") {
		t.Errorf("download rows without a downloader:\n%s", s)
	}
}

func TestDownloadFromPicker(t *testing.T) {
	f := fileBackend(t)
	var gotURL, gotFile string
	fetch := func(_ context.Context, rawURL, fileName string, progress func(int64, int64)) (string, error) {
		gotURL, gotFile = rawURL, fileName
		progress(10, 20)
		path := filepath.Join(f.dir, fileName)
		if err := os.WriteFile(path, []byte("gguf"), 0o644); err != nil {
			return "", err
		}
		return path, nil
	}
	m := newDownloadModel(f, fetch)
	if m.items[0].cat == nil || m.cursor != 0 {
		t.Fatalf("with no models, the cursor should start on the first download, got %+v", m.items[0])
	}
	next, cmd := m.Update(key("enter"))
	m = next.(model)
	if m.dl == nil || !strings.Contains(screenText(m), "Downloading "+Catalog[0].Name) {
		t.Fatalf("no download shown:\n%s", screenText(m))
	}
	m = runDownload(t, m, cmd)
	if gotURL != Catalog[0].URL || gotFile != Catalog[0].File {
		t.Errorf("fetched %s as %s", gotURL, gotFile)
	}
	s := screenText(m)
	// The note wraps, and a long temp folder (Windows) can put the break
	// inside the sentence.
	flat := strings.Join(strings.Fields(s), " ")
	if m.dl != nil || !strings.Contains(flat, "Saved ") || !strings.Contains(flat, "Press Enter to start it") {
		t.Errorf("after the download:\n%s", s)
	}
	it := m.items[m.cursor]
	if it.cat != nil || filepath.Base(it.choice.Model) != Catalog[0].File {
		t.Errorf("cursor on %+v, want the new model", it)
	}
	if strings.Contains(s, "↓ "+Catalog[0].Name) {
		t.Errorf("the downloaded model is still offered:\n%s", s)
	}
}

func TestDownloadProgressAndStatus(t *testing.T) {
	m := newDownloadModel(fileBackend(t), nil)
	m.dl = &download{name: "Gemma", total: 2 << 30, events: make(chan tea.Msg, 1)}
	m = send(m, dlProgressMsg{1 << 30, 2 << 30}, dlStatusMsg{"connection lost; resuming in 2s (1/5)"})
	s := screenText(m)
	for _, want := range []string{"Downloading Gemma", " 50%", "1.00 GB / 2.00 GB", "resuming in 2s", "stop download"} {
		if !strings.Contains(s, want) {
			t.Errorf("download view lacks %q:\n%s", want, s)
		}
	}
}

func TestStopDownloadThenResume(t *testing.T) {
	f := fileBackend(t)
	started := make(chan struct{}, 1)
	fetch := func(ctx context.Context, _, _ string, _ func(int64, int64)) (string, error) {
		started <- struct{}{}
		<-ctx.Done()
		return "", ctx.Err()
	}
	m := newDownloadModel(f, fetch)
	next, cmd := m.Update(key("enter"))
	m = next.(model)
	<-started
	// A second download waits for the first.
	m = send(m, key("down"))
	next, _ = m.Update(key("enter"))
	m = next.(model)
	if !strings.Contains(screenText(m), "One download at a time") {
		t.Errorf("second download not refused:\n%s", screenText(m))
	}
	// x stops the download; the picker stays open.
	next, quit := m.Update(key("x"))
	m = next.(model)
	if quit != nil {
		t.Fatal("x returned a command; it should only stop the download")
	}
	m = runDownload(t, m, cmd)
	if m.dl != nil || !strings.Contains(screenText(m), "choose it again to resume") || m.screen != screenPicker {
		t.Errorf("after stopping:\n%s", screenText(m))
	}
	// With no download running, esc quits again.
	if _, cmd := m.Update(key("esc")); cmd == nil {
		t.Error("esc did not quit")
	}
}

func TestDownloadFailureShown(t *testing.T) {
	f := fileBackend(t)
	m := newDownloadModel(f, func(context.Context, string, string, func(int64, int64)) (string, error) {
		return "", dl.ErrWebPage
	})
	next, cmd := m.Update(key("enter"))
	m = runDownload(t, next.(model), cmd)
	if s := screenText(m); !strings.Contains(s, "Download failed: the link returned a web page") {
		t.Errorf("failure not shown:\n%s", s)
	}
	if logs := f.state.Logs(); len(logs) == 0 || !logs[len(logs)-1].Err {
		t.Errorf("failure not logged: %+v", logs)
	}
}

func TestCatalogEntries(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range Catalog {
		if !strings.HasPrefix(c.URL, "https://huggingface.co/") || !strings.HasSuffix(c.URL, "/"+c.File) {
			t.Errorf("%s: URL %s does not end in its file name", c.Name, c.URL)
		}
		if filepath.Ext(c.File) != ".gguf" || c.Size <= 0 || seen[c.File] {
			t.Errorf("%s: bad file %q or size %d", c.Name, c.File, c.Size)
		}
		seen[c.File] = true
	}
}

func TestSpeedMeterIgnoresResumedBytesAndFallsWhenStalled(t *testing.T) {
	var s speedMeter
	t0 := time.Unix(1000, 0)
	// Resumed at 5 GB: the first reading is the starting point, not speed.
	s.add(t0, 5<<30)
	s.add(t0.Add(time.Second), 5<<30+10<<20)
	s.add(t0.Add(2*time.Second), 5<<30+20<<20)
	rate, ok := s.rate(t0.Add(2 * time.Second))
	if !ok || rate < 9<<20 || rate > 11<<20 {
		t.Fatalf("rate %.0f B/s, want about 10 MB/s", rate)
	}
	// No data for 8 seconds: the speed falls.
	rate, _ = s.rate(t0.Add(10 * time.Second))
	if rate > 3<<20 {
		t.Fatalf("rate %.0f B/s after a stall, want it falling", rate)
	}
}

func TestDownloadFromPastedLink(t *testing.T) {
	f := fileBackend(t)
	var gotURL, gotFile string
	fetch := func(_ context.Context, rawURL, fileName string, progress func(int64, int64)) (string, error) {
		gotURL, gotFile = rawURL, fileName
		path := filepath.Join(f.dir, "my-model.gguf") // the name the server gives
		return path, os.WriteFile(path, []byte("gguf"), 0o644)
	}
	m := newDownloadModel(f, fetch)
	for m.items[m.cursor].link == false {
		m = send(m, key("down"))
	}
	m = send(m, key("enter"))
	if !m.linking || !strings.Contains(screenText(m), "link> ") {
		t.Fatalf("link box not open:\n%s", screenText(m))
	}
	// q and x are text in the box, not quit or stop.
	m = send(m, tea.PasteMsg{Content: "https://huggingface.co/org/repo/blob/main/my-model.gguf"})
	next, cmd := m.Update(key("enter"))
	m = runDownload(t, next.(model), cmd)
	if gotURL != "https://huggingface.co/org/repo/resolve/main/my-model.gguf" || gotFile != "" {
		t.Errorf("fetched %q as %q; want the resolve link and the server's name", gotURL, gotFile)
	}
	if it := m.items[m.cursor]; filepath.Base(it.choice.Model) != "my-model.gguf" {
		t.Errorf("cursor on %+v, want the new model", it)
	}
}

func TestPastedLinkErrors(t *testing.T) {
	f := fileBackend(t)
	called := false
	m := newDownloadModel(f, func(context.Context, string, string, func(int64, int64)) (string, error) {
		called = true
		return "", nil
	})
	for m.items[m.cursor].link == false {
		m = send(m, key("down"))
	}
	m = send(m, key("enter"))
	for _, r := range "not a link" {
		m = send(m, key(string(r)))
	}
	m = send(m, key("enter"))
	// The box stays open with the link, to correct it.
	if !m.linking || string(m.linkText) != "not a link" || called || !strings.Contains(screenText(m), "not a web link") {
		t.Errorf("bad link: linking %v, text %q, fetched %v\n%s", m.linking, string(m.linkText), called, screenText(m))
	}
	// esc closes the box without quitting or downloading.
	m = send(m, key("q"))
	next, cmd := m.Update(key("esc"))
	m = next.(model)
	if cmd != nil || m.linking || called {
		t.Errorf("esc in the link box: cmd %v, linking %v, fetched %v", cmd != nil, m.linking, called)
	}
}

func TestDashboardShowsAndStopsDownload(t *testing.T) {
	f := fileBackend(t)
	m := newDownloadModel(f, nil)
	canceled := false
	m.dl = &download{name: "Gemma", done: 1, total: 4, cancel: func() { canceled = true }, events: make(chan tea.Msg, 1)}
	m.screen = screenDashboard
	if s := screenText(m); !strings.Contains(s, "Downloading Gemma 25%") || !strings.Contains(s, "x stops it") {
		t.Errorf("dashboard does not show the download:\n%s", s)
	}
	m = send(m, key("x"))
	if !canceled {
		t.Error("x on the dashboard did not stop the download")
	}
}

func TestRenderSideHighlightsChangedWords(t *testing.T) {
	chunks := textdiff.Words("i see cat", "I see a cat")
	if got := ansi.Strip(renderSide(chunks, textdiff.Delete)); got != "i see cat" {
		t.Errorf("original side = %q", got)
	}
	if got := ansi.Strip(renderSide(chunks, textdiff.Insert)); got != "I see a cat" {
		t.Errorf("new side = %q", got)
	}
	// Only the changed words are styled, not the words around them or the
	// spaces between them.
	if got, want := renderSide(chunks, textdiff.Insert), insStyle.Render("I")+" see "+insStyle.Render("a")+" cat"; got != want {
		t.Errorf("new side = %q, want %q", got, want)
	}
	if got, want := renderSide(chunks, textdiff.Delete), delStyle.Render("i")+" see cat"; got != want {
		t.Errorf("original side = %q, want %q", got, want)
	}
	// A change of spaces only is still visible.
	if got := ansi.Strip(renderSide(textdiff.Words("a  b", "a b"), textdiff.Delete)); !strings.Contains(got, "·") {
		t.Errorf("space-only change hidden: %q", got)
	}
}

func TestPromptScreen(t *testing.T) {
	dir := t.TempDir()
	prompts := &engine.PromptFiles{Fix: filepath.Join(dir, "prompt-fix.md"), Polish: filepath.Join(dir, "prompt-polish.md")}
	f := &fakeBackend{}
	f.state = NewState()
	m := newModel(Options{Backend: f, State: f.state, Version: "test", Start: &Choice{Fake: true}, Prompts: prompts})
	m.width, m.height = 100, 40
	if s := screenText(send(m, key("?"))); !strings.Contains(s, "prompts: see and edit") {
		t.Errorf("no prompts key in the help:\n%s", s)
	}

	m = send(m, key("v"))
	s := screenText(m)
	for _, want := range []string{"[fix]", "built-in", "You are a proofreader", "e  edit"} {
		if !strings.Contains(s, want) {
			t.Errorf("fix prompt screen lacks %q:\n%s", want, s)
		}
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyTab}, tea.KeyPressMsg{Code: tea.KeyTab}) // past natural
	if s := screenText(m); !strings.Contains(s, "[polish]") || !strings.Contains(s, "You are an editor") || !strings.Contains(s, "style.md") {
		t.Errorf("polish prompt screen:\n%s", s)
	}

	// e saves the built-in prompt to the file and opens the editor on it.
	var edited string
	m.editCmd = func(path string) *exec.Cmd { edited = path; return exec.Command("true") }
	next, cmd := m.Update(key("e"))
	m = next.(model)
	if cmd == nil || edited != prompts.Polish {
		t.Fatalf("editor not opened on %s (got %q)", prompts.Polish, edited)
	}
	if prompts.Load(engine.ModePolish) == "" {
		t.Error("the built-in prompt was not saved before editing")
	}
	// The user edits the prompt; the editor exits.
	if err := os.WriteFile(prompts.Polish, []byte("Be brief."), 0o644); err != nil {
		t.Fatal(err)
	}
	m = send(m, editedMsg{mode: engine.ModePolish})
	if s := screenText(m); !strings.Contains(s, "edited: ") || !strings.Contains(s, "Be brief.") || !strings.Contains(s, "r  reset") {
		t.Errorf("after editing:\n%s", s)
	}
	if !strings.Contains(screenText(m), "saved; the next request uses it") {
		t.Errorf("no saved note on the prompt screen:\n%s", screenText(m))
	}
	if !strings.Contains(logText(f.state), "polish prompt saved") {
		t.Errorf("log = %q", logText(f.state))
	}

	// r goes back to the built-in prompt and keeps the edit in a .bak file.
	m = send(m, key("r"))
	if s := screenText(m); !strings.Contains(s, "You are an editor") || !strings.Contains(s, "your edit is in") {
		t.Errorf("after reset:\n%s", s)
	}
	if _, err := os.Stat(prompts.Polish + ".bak"); err != nil {
		t.Error(err)
	}

	m = send(m, key("esc"))
	if m.promptMode != "" || !strings.Contains(screenText(m), "Log") {
		t.Errorf("esc did not go back:\n%s", screenText(m))
	}
}

func TestNoPromptsKeyWithoutFiles(t *testing.T) {
	m := newTestModel(&fakeBackend{}, &Choice{Fake: true})
	m = send(m, key("v"))
	if m.promptMode != "" || strings.Contains(screenText(m), "prompts") {
		t.Error("the prompt screen opened without prompt files")
	}
}

func logText(st *State) string {
	var b strings.Builder
	for _, l := range st.Logs() {
		b.WriteString(l.Text + "\n")
	}
	return b.String()
}

func TestDashboardShowsHardwareSpeedAndReasoning(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.SetStatus(Status{Engine: "llama-server (m.gguf)", Ready: true, GPULayers: 35, TotalLayers: 35, Memory: 2803 << 20})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Start: time.Now(), Duration: 900 * time.Millisecond,
		Input: "i saw cat", Output: "I saw a cat", TokensPerSec: 41.6, Tokens: 5, Reasoning: "Adds the missing article."})
	m = send(m, tickMsg(time.Now()))
	s := screenText(m)
	for _, want := range []string{"GPU 35/35 layers", "RAM 2.74 GB", "900 ms", "Model's reasoning", "Adds the missing article."} {
		if !strings.Contains(s, want) {
			t.Errorf("dashboard lacks %q:\n%s", want, s)
		}
	}
	if s := screenText(send(m, key("enter"))); !strings.Contains(s, "42 tok/s") {
		t.Errorf("full view lacks the speed:\n%s", s)
	}
	for _, c := range []struct {
		st   Status
		want string
	}{
		{Status{TotalLayers: 27}, "CPU only"},
		{Status{GPULayers: 10, TotalLayers: 27}, "GPU 10/27 layers"},
	} {
		if got := ansi.Strip(hardware(c.st)); !strings.Contains(got, c.want) {
			t.Errorf("hardware(%+v) = %q, want %q", c.st, got, c.want)
		}
	}
	if got := hardware(Status{}); got != "" {
		t.Errorf("unknown hardware shown as %q", got)
	}
}

func TestPickerShowsModelPage(t *testing.T) {
	f := &fakeBackend{}
	m := newDownloadModel(f, func(context.Context, string, string, func(int64, int64)) (string, error) { return "", nil })
	s := screenText(m)
	if !strings.Contains(s, "about it: "+Catalog[0].Page) || strings.Contains(s, Catalog[1].Page) {
		t.Errorf("want only the selected model's page:\n%s", s)
	}
	m = send(m, key("down"))
	if s := screenText(m); !strings.Contains(s, Catalog[1].Page) || strings.Contains(s, Catalog[0].Page) {
		t.Errorf("the page did not follow the cursor:\n%s", s)
	}
	for _, c := range Catalog {
		if !strings.HasPrefix(c.Page, "https://huggingface.co/") || !strings.HasPrefix(c.URL, "https://huggingface.co/") ||
			!strings.HasSuffix(c.URL, "/"+c.File) || c.Size <= 0 {
			t.Errorf("bad catalog entry %+v", c)
		}
	}
}

func TestPickerEscGoesBackToTheDashboard(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	// esc on the dashboard does nothing; m opens the picker.
	m = send(m, key("esc"))
	if m.screen != screenDashboard {
		t.Fatal("esc left the dashboard")
	}
	m = send(m, key("m"))
	if s := screenText(m); m.screen != screenPicker || !strings.Contains(s, "esc  back") {
		t.Fatalf("picker from the dashboard:\n%s", s)
	}
	next, cmd := m.Update(key("esc"))
	if m = next.(model); cmd != nil || m.screen != screenDashboard {
		t.Errorf("esc in the picker: quit %v, screen %v", cmd != nil, m.screen)
	}
}

func TestPickerEnterSaysWhatItDoes(t *testing.T) {
	f := fileBackend(t)
	m := newDownloadModel(f, func(context.Context, string, string, func(int64, int64)) (string, error) { return "", nil })
	if s := screenText(m); !strings.Contains(s, "enter  download") {
		t.Errorf("on a catalog row:\n%s", s)
	}
	for !m.items[m.cursor].choice.Fake {
		m = send(m, key("down"))
	}
	if s := screenText(m); !strings.Contains(s, "enter  start") {
		t.Errorf("on the fake engine:\n%s", s)
	}
}

func TestKeyBarDropsWholePairsAndKeepsTheLast(t *testing.T) {
	full := ansi.Strip(keyBar(0, "f", "try fix", "p", "try polish", "m", "models", "q", "quit"))
	narrow := ansi.Strip(keyBar(30, "f", "try fix", "p", "try polish", "m", "models", "q", "quit"))
	if !strings.Contains(full, "m  models") || ansi.StringWidth(narrow) > 30 {
		t.Fatalf("full %q, narrow %q", full, narrow)
	}
	if !strings.HasSuffix(narrow, "q  quit") || strings.Contains(narrow, "…") || strings.Contains(narrow, "models") {
		t.Errorf("narrow key bar = %q", narrow)
	}
}

func TestPromptScrollStopsAtTheEnd(t *testing.T) {
	dir := t.TempDir()
	prompts := &engine.PromptFiles{Fix: filepath.Join(dir, "prompt-fix.md"), Polish: filepath.Join(dir, "prompt-polish.md")}
	f := &fakeBackend{}
	f.state = NewState()
	m := newModel(Options{Backend: f, State: f.state, Version: "test", Start: &Choice{Fake: true}, Prompts: prompts})
	m.width, m.height = 60, 12
	m = send(m, key("v"))
	for range 200 {
		m = send(m, key("down"))
	}
	end := m.promptScroll
	m = send(m, key("up"))
	if m.promptScroll != end-1 || end == 0 {
		t.Errorf("after 200 downs the scroll is %d, after one up %d", end, m.promptScroll)
	}
}

func TestRunningRequestShowsUntilItEnds(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	start := time.Now().Add(-1500 * time.Millisecond)
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Start: start, Input: "teh cat", Running: true})
	m = send(m, tickMsg(time.Now()))
	s := screenText(m)
	for _, want := range []string{"Working on it", "teh cat"} {
		if !strings.Contains(s, want) {
			t.Errorf("running request lacks %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "    0 ms") {
		t.Errorf("a running request shows 0 ms:\n%s", s)
	}
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Start: start, Duration: time.Second, Input: "teh cat", Output: "the cat"})
	m = send(m, tickMsg(time.Now()))
	s = screenText(m)
	if strings.Contains(s, "Working on it") || !strings.Contains(s, "-1 +1") || len(f.state.Events()) != 1 {
		t.Errorf("after it ended (%d events):\n%s", len(f.state.Events()), s)
	}
}

func TestFullViewShowsAndScrollsALongRequest(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	var in, out []string
	for i := range 60 {
		in = append(in, fmt.Sprintf("line %d has teh typo.", i))
		out = append(out, fmt.Sprintf("line %d has the typo.", i))
	}
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Start: time.Now(), Duration: time.Second,
		Input: strings.Join(in, "\n"), Output: strings.Join(out, "\n"), Reasoning: "the last thought"})
	m = send(m, tickMsg(time.Now()))
	if s := screenText(m); !strings.Contains(s, "enter shows all") || !strings.Contains(s, "enter  full view") {
		t.Fatalf("the dashboard does not point at the full view:\n%s", s)
	}

	m = send(m, key("enter"))
	s := screenText(m)
	if !strings.Contains(s, "Request r1") || !strings.Contains(s, "line 0 has teh typo.") || !strings.Contains(s, "more lines (↓)") {
		t.Fatalf("full view:\n%s", s)
	}
	if strings.Contains(s, "the last thought") {
		t.Fatalf("the end shows before scrolling:\n%s", s)
	}
	m = send(m, key("end"))
	s = screenText(m)
	if !strings.Contains(s, "the last thought") || !strings.Contains(s, "line 59 has the typo.") || strings.Contains(s, "more lines") {
		t.Errorf("after end:\n%s", s)
	}
	end := m.detailScroll
	m = send(m, key("down"))
	if m.detailScroll != end {
		t.Errorf("down past the end moved the scroll from %d to %d", end, m.detailScroll)
	}
	m = send(m, key("esc"))
	if m.detailID != "" || !strings.Contains(screenText(m), "Log") {
		t.Errorf("esc did not go back:\n%s", screenText(m))
	}
}

func TestPickerScrollsInAShortWindow(t *testing.T) {
	f := fileBackend(t)
	for i := range 30 {
		if err := os.WriteFile(filepath.Join(f.ModelsDir(), fmt.Sprintf("model-%02d.gguf", i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := newDownloadModel(f, func(context.Context, string, string, func(int64, int64)) (string, error) { return "", nil })
	m.width, m.height = 100, 20
	m.rescan("")
	check := func(name string) {
		t.Helper()
		lines := strings.Split(screenText(m), "\n")
		if len(lines) > m.height {
			t.Errorf("%s: %d lines in a %d-line window:\n%s", name, len(lines), m.height, screenText(m))
		}
		s := screenText(m)
		if !strings.Contains(s, "▸") || !strings.Contains(lines[len(lines)-1], "quit") {
			t.Errorf("%s: the selection or the key bar is off screen:\n%s", name, s)
		}
	}
	check("top")
	if s := screenText(m); !strings.Contains(s, "↓") || !strings.Contains(s, "more") {
		t.Errorf("no sign of the rows below:\n%s", s)
	}
	for range 20 {
		m = send(m, key("down"))
	}
	check("middle")
	if s := screenText(m); !strings.Contains(s, "↑") {
		t.Errorf("no sign of the rows above:\n%s", s)
	}
	for range 40 {
		m = send(m, key("down"))
	}
	check("bottom")
}

// A narrow header drops the version, then cuts the model's name, and keeps
// the way to another model.
func TestNarrowHeaderKeepsTheModelsKey(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.SetStatus(Status{Engine: "llama-server (a-very-long-model-name-that-goes-on-and-on-Q4_K_M.gguf)", Ready: true})
	for _, width := range []int{80, 60} {
		m = send(m, tea.WindowSizeMsg{Width: width, Height: 24})
		head := strings.Split(screenText(m), "\n")[0]
		if !strings.HasSuffix(head, "m models") || strings.Contains(head, "test") || !strings.Contains(head, "a-very-long") {
			t.Errorf("%d columns: %q", width, head)
		}
	}
}

// From the dashboard, the picker is a box over it, so the text stays in
// sight; before the first start, and in a small window, it is the screen.
func TestPickerIsABoxOverTheDashboard(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, nil)
	if s := screenText(m); strings.Contains(s, "╭") || !strings.Contains(s, "Choose an engine") {
		t.Errorf("first start:\n%s", s)
	}
	m = newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: "teh report", Output: "the report"})
	m = send(m, tickMsg(time.Now()), key("m"))
	s := screenText(m)
	for _, want := range []string{"╭", "Choose an engine", "esc  back", "teh report", "prosemend test"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q:\n%s", want, s)
		}
	}
	if lines := strings.Split(s, "\n"); len(lines) != 30 {
		t.Errorf("%d lines", len(lines))
	}
	if s := screenText(send(m, tea.WindowSizeMsg{Width: 50, Height: 14})); strings.Contains(s, "╭") || !strings.Contains(s, "Choose an engine") {
		t.Errorf("small window:\n%s", s)
	}
	if m = send(m, key("esc")); m.screen != screenDashboard {
		t.Error("esc did not go back")
	}
}
