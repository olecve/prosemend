package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
)

// fakeClipboard replaces the system clipboard for one test.
func fakeClipboard(t *testing.T, text string) *string {
	t.Helper()
	oldRead, oldWrite := readClipboard, writeClipboard
	t.Cleanup(func() { readClipboard, writeClipboard = oldRead, oldWrite })
	readClipboard = func() (string, error) { return text, nil }
	writeClipboard = func(s string) error { text = s; return nil }
	return &text
}

// press sends a key and then the result of its command.
func press(t *testing.T, m model, k string) model {
	t.Helper()
	next, cmd := m.Update(key(k))
	if cmd == nil {
		t.Fatalf("%s did nothing", k)
	}
	msg := cmd()
	if _, quit := msg.(tea.QuitMsg); quit {
		t.Fatalf("%s quit", k)
	}
	return send(next.(model), msg)
}

func openBox(t *testing.T, text string) (model, *fakeBackend) {
	t.Helper()
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	return send(m, key("f"), tea.PasteMsg{Content: text}), f
}

func TestInputArrowsMoveTheCursor(t *testing.T) {
	m, f := openBox(t, "one\ntwo")
	m = send(m, key("left"), key("X"), key("up"), key("Y"), key("shift+enter"), key("ctrl+j"), key("enter"))
	if want := "fix:oneY\n\n\ntwXo"; len(f.tries) != 1 || f.tries[0] != want {
		t.Errorf("tries = %q, want %q", f.tries, want)
	}
}

// The key bar names a new-line key that the terminal can report.
func TestInputNamesAWorkingNewLineKey(t *testing.T) {
	m, _ := openBox(t, "x")
	if s := screenText(m); !strings.Contains(s, "ctrl+j  new line") {
		t.Errorf("plain terminal:\n%s", s)
	}
	m = send(m, tea.KeyboardEnhancementsMsg{Flags: 1})
	if s := screenText(m); !strings.Contains(s, "shift+enter  new line") {
		t.Errorf("terminal with shift+enter:\n%s", s)
	}
}

func TestInputCopyCutPaste(t *testing.T) {
	clip := fakeClipboard(t, "")
	m, f := openBox(t, "teh cät")
	m = send(m, key("shift+left"), key("shift+left"), key("shift+left"))
	m = press(t, m, "ctrl+c")
	if *clip != "cät" || !strings.Contains(screenText(m), "copied") {
		t.Errorf("clipboard = %q\n%s", *clip, screenText(m))
	}
	m = send(m, key("ctrl+a"))
	m = press(t, m, "ctrl+x")
	if *clip != "teh cät" || m.input.Value() != "" {
		t.Errorf("after cut: clipboard = %q, box = %q", *clip, m.input.Value())
	}
	*clip = "a\r\nb"
	m = press(t, m, "ctrl+v")
	send(m, key("enter"))
	if len(f.tries) != 1 || f.tries[0] != "fix:a\nb" {
		t.Errorf("tries = %q", f.tries)
	}
}

// The copied result has the model's line breaks, not the window's.
func TestCopyResultKeepsLineBreaks(t *testing.T) {
	clip := fakeClipboard(t, "")
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	want := strings.Repeat("the long paragraph ", 20) + "\n\nsecond paragraph"
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: "teh", Output: want})
	m = send(m, tea.WindowSizeMsg{Width: 50, Height: 30}, tickMsg(time.Now()))
	m = press(t, m, "c")
	if *clip != want || !strings.Contains(screenText(m), "✓ Copied to clipboard") {
		t.Errorf("dashboard: clipboard = %q\n%s", *clip, screenText(m))
	}
	*clip = ""
	m = send(m, tea.WindowSizeMsg{Width: 80, Height: 30}, key("enter"))
	m = press(t, m, "c")
	if *clip != want || !strings.Contains(screenText(m), "✓ Copied to clipboard") {
		t.Errorf("full view: clipboard = %q\n%s", *clip, screenText(m))
	}
}

func TestInputShowsClipboardErrors(t *testing.T) {
	fakeClipboard(t, "")
	readClipboard = func() (string, error) { return "", errors.New("no clipboard") }
	m, _ := openBox(t, "x")
	m = press(t, m, "ctrl+v")
	if s := screenText(m); !strings.Contains(s, "cannot paste: no clipboard") {
		t.Errorf("no error shown:\n%s", s)
	}
}

func TestCtrlCWithoutSelectionQuits(t *testing.T) {
	m, _ := openBox(t, "x")
	_, cmd := m.Update(key("ctrl+c"))
	if cmd == nil {
		t.Fatal("ctrl+c did nothing")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("ctrl+c did not quit")
	}
}

// A text longer than the box is kept whole, and the screen keeps its height.
func TestLongInputScrollsAndIsKept(t *testing.T) {
	text := strings.TrimSuffix(strings.Repeat("a line\n", 300), "\n") + strings.Repeat(" word", 200) + " END"
	m, f := openBox(t, text)
	for _, size := range []tea.WindowSizeMsg{{Width: 100, Height: 30}, {Width: 40, Height: 12}, {Width: 120, Height: 50}} {
		m = send(m, size)
		lines := strings.Split(screenText(m), "\n")
		if len(lines) != size.Height {
			t.Errorf("%dx%d: view has %d lines", size.Width, size.Height, len(lines))
		}
		if s := strings.Join(lines, "\n"); !strings.Contains(s, " END") || !strings.Contains(s, "esc  back") {
			t.Errorf("%dx%d: the cursor or the keys are not in view:\n%s", size.Width, size.Height, s)
		}
	}
	send(m, key("enter"))
	if len(f.tries) != 1 || f.tries[0] != "fix:"+text {
		t.Error("the sent text is not the pasted text")
	}
}

func TestTabSwitchesTheMode(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "prompt-email.md"), []byte("Write an email."), 0o644); err != nil {
		t.Fatal(err)
	}
	m, f := openBox(t, "hi")
	m.opt.Prompts = &engine.PromptFiles{Fix: filepath.Join(dir, "prompt-fix.md"), Polish: filepath.Join(dir, "prompt-polish.md")}
	m = send(m, key("esc"), key("p"), key("tab"))
	if s := screenText(m); !strings.Contains(s, "fix  natural  polish  [shorten]  simplify  formal  friendly  email") {
		t.Errorf("modes not shown:\n%s", s)
	}
	// A narrow window keeps the current mode in view.
	m = send(m, tea.WindowSizeMsg{Width: 30, Height: 30}, key("tab"), key("tab"), key("tab"), key("tab"))
	if s := screenText(m); !strings.Contains(s, "[email]") {
		t.Errorf("current mode not in view:\n%s", s)
	}
	send(m, key("enter"))
	if len(f.tries) != 1 || f.tries[0] != "email:hi" {
		t.Errorf("tries = %q", f.tries)
	}
	// The prompt screen shows it too, and has nothing to reset it to.
	m = send(m, tea.WindowSizeMsg{Width: 100, Height: 40}, key("esc"), key("v"), key("shift+tab"))
	s := screenText(m)
	if !strings.Contains(s, "[email]") || !strings.Contains(s, "Write an email.") || strings.Contains(s, "reset") {
		t.Errorf("prompt screen:\n%s", s)
	}
	m = send(m, key("r"))
	if _, err := os.Stat(filepath.Join(dir, "prompt-email.md")); err != nil {
		t.Error("r moved the user's own mode away")
	}
}

func TestDashboardShowsWarning(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFormal, Input: "pay 12", Output: "pay $12", Warning: "a currency sign changed"})
	m = send(m, tickMsg(time.Now()))
	s := screenText(m)
	for _, want := range []string{"a currency sign changed", "Check the result: a currency sign changed.", "Result"} {
		if !strings.Contains(s, want) {
			t.Errorf("dashboard lacks %q:\n%s", want, s)
		}
	}
}
