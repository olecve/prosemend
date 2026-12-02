package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/olecve/proofbridge/internal/engine"
	"github.com/olecve/proofbridge/internal/server"
)

// fakeBackend records calls and runs Try through the real server code with
// the fake engine, so events look like the real ones.
type fakeBackend struct {
	state    *State
	models   []ModelFile
	llamaErr error
	startErr error
	started  []Choice
	tries    []string
}

func (f *fakeBackend) Addr() string        { return "http://127.0.0.1:8090" }
func (f *fakeBackend) ModelsDir() string   { return "models" }
func (f *fakeBackend) Models() []ModelFile { return f.models }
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
func (f *fakeBackend) Try(mode engine.Mode, text string) {
	f.tries = append(f.tries, string(mode)+":"+text)
	out, _ := engine.Fake{}.Correct(context.Background(), engine.Request{Mode: mode, Text: text})
	f.state.AddEvent(server.Event{ID: "r1", Mode: mode, Start: time.Now(), Input: text, Output: out})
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
	for _, want := range []string{"Choose an engine", "gemma-3-4b-it-Q4_K_M.gguf", "2.3 GB", "Fake engine", "llama-server: /bin/llama-server"} {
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
	if s := screenText(m); !strings.Contains(s, "fix> teh cat") {
		t.Errorf("input line not shown:\n%s", s)
	}
	m = send(m, key("enter"), tickMsg(time.Now()))
	if len(f.tries) != 1 || f.tries[0] != "fix:teh cat" {
		t.Fatalf("tries = %q", f.tries)
	}
	s := screenText(m)
	for _, want := range []string{"● ready", "r1", "-1 +1 words", "Changes in r1", "tehthe cat"} {
		if !strings.Contains(s, want) {
			t.Errorf("dashboard lacks %q:\n%s", want, s)
		}
	}
}

func TestPasteAndCancel(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	m = send(m, key("p"), tea.PasteMsg{Content: "pasted text"})
	if s := screenText(m); !strings.Contains(s, "polish> pasted text") {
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
		Input: "short text", Output: "short text", Rejected: true, RejectedAnswer: "long rewrite", Ratio: 0.9})
	m = send(m, tickMsg(time.Now()))
	s := screenText(m)
	for _, want := range []string{"kept original (90% changed)", "changed too much", "shortlong textrewrite"} {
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
	if m.selectedID != "r99" || !strings.Contains(screenText(m), "Changes in r99") {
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

func TestMultilineInputStaysOnOneLine(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	m = send(m, key("f"), tea.PasteMsg{Content: "one\ntwo\r\nthree\n" + strings.Repeat("x", 200) + "END"})
	s := screenText(m)
	lines := strings.Split(s, "\n")
	if len(lines) != m.height {
		t.Errorf("view has %d lines, want %d", len(lines), m.height)
	}
	input := lines[len(lines)-2]
	if !strings.HasPrefix(input, "fix> …") || !strings.Contains(input, "xEND█") {
		t.Errorf("input line does not show the end of the text: %q", input)
	}
	if strings.Contains(string(m.input), "⏎") {
		t.Error("the shown ⏎ leaked into the text that is sent")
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
		if len(lines) != h || !strings.Contains(lines[len(lines)-1], "quit") {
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
