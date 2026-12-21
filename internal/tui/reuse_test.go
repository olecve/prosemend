package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
)

func TestEscKeepsTheDraft(t *testing.T) {
	m, f := openBox(t, "a long draft")
	m = send(m, key("esc"), key("p"))
	if got := m.input.Value(); got != "a long draft" {
		t.Fatalf("reopened box has %q", got)
	}
	m = send(m, key("enter"), key("f"))
	if got := m.input.Value(); len(f.tries) != 1 || f.tries[0] != "polish:a long draft" || got != "" {
		t.Errorf("tries = %q, box after sending = %q", f.tries, got)
	}
	// A draft that the user emptied is gone.
	m = send(m, tea.PasteMsg{Content: "x"}, key("esc"), key("f"), key("backspace"), key("esc"), key("f"))
	if got := m.input.Value(); got != "" {
		t.Errorf("emptied draft came back: %q", got)
	}
}

func TestReuseOpensTheOriginalText(t *testing.T) {
	m, f := openBox(t, "my draft")
	m = send(m, key("esc"))
	f.state.AddEvent(server.Event{ID: "r7", Mode: engine.ModePolish, Input: "teh\tcat\n\nsat", Output: "The cat sat."})
	m = send(m, tickMsg(time.Now()), key("enter"), key("e"))
	if m.detailID != "" || m.inputMode != engine.ModePolish || m.input.Value() != "teh    cat\n\nsat" {
		t.Fatalf("mode %q, box %q", m.inputMode, m.input.Value())
	}
	// Opened and closed without a change: the draft is still there.
	m = send(m, key("esc"), key("f"))
	if got := m.input.Value(); got != "my draft" {
		t.Errorf("draft = %q", got)
	}
}

func TestCopyRefusedAnswer(t *testing.T) {
	clip := fakeClipboard(t, "")
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: "teh", Output: "teh", Rejected: true, RejectedAnswer: "the answer"})
	m = send(m, tickMsg(time.Now()))
	if s := screenText(m); !strings.Contains(s, "a  copy answer") {
		t.Errorf("no key shown:\n%s", s)
	}
	for _, where := range []string{"dashboard", "full view"} {
		m = press(t, m, "a")
		if *clip != "the answer" || !strings.Contains(screenText(m), "✓ Answer copied") {
			t.Errorf("%s: clipboard = %q\n%s", where, *clip, screenText(m))
		}
		m = press(t, m, "c")
		if *clip != "teh" || !strings.Contains(screenText(m), "✓ Original copied") {
			t.Errorf("%s: clipboard = %q\n%s", where, *clip, screenText(m))
		}
		m = send(m, key("enter"))
	}
}

func TestPickerMarksTheRunningModel(t *testing.T) {
	f := &fakeBackend{models: []ModelFile{{Path: "models/a.gguf"}, {Path: "models/b.gguf"}}}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.SetStatus(Status{Engine: "b", Choice: Choice{Model: "models/b.gguf"}, Err: "exited"})
	if s := screenText(m); !strings.Contains(s, "Press m, then enter to start it again") {
		t.Errorf("no way out shown:\n%s", s)
	}
	m = send(m, key("m"))
	s := screenText(m)
	if !strings.Contains(s, "▸ b.gguf  0 KB  ● failed") || strings.Contains(s, "a.gguf  0 KB  ●") || strings.Contains(s, "Fake engine (no model, for testing)  ●") || !strings.Contains(s, "enter  restart") {
		t.Errorf("picker:\n%s", s)
	}
	send(m, key("enter"))
	if last := f.started[len(f.started)-1]; last.Model != "models/b.gguf" {
		t.Errorf("enter started %+v", last)
	}
}

func TestHelp(t *testing.T) {
	m := newTestModel(&fakeBackend{}, &Choice{Fake: true})
	for _, size := range []tea.WindowSizeMsg{{Width: 100, Height: 30}, {Width: 45, Height: 12}} {
		m = send(m, size)
		if s := screenText(m); !strings.Contains(s, "?  help") || !strings.Contains(s, "q  quit") {
			t.Errorf("no help or quit key at %d columns:\n%s", size.Width, s)
		}
		m = send(m, key("?"))
		s := screenText(m)
		if !strings.Contains(s, "select a request") || !strings.Contains(s, "esc  back") || strings.Count(s, "\n") != size.Height-1 {
			t.Errorf("help:\n%s", s)
		}
		m = send(m, key("esc"))
	}
}

func TestSeconds(t *testing.T) {
	for d, want := range map[time.Duration]string{562 * time.Millisecond: "562 ms", 14834 * time.Millisecond: "14.8 s"} {
		if got := seconds(d); got != want {
			t.Errorf("seconds(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestPasteOnTheDashboardOpensTheBox(t *testing.T) {
	clip := fakeClipboard(t, " \n")
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	m = press(t, m, "ctrl+v")
	if s := screenText(m); m.inputMode != "" || !strings.Contains(s, "no text to paste") {
		t.Errorf("empty clipboard:\n%s", s)
	}
	*clip = "teh cat"
	m = send(press(t, m, "ctrl+v"), key("tab"), key("tab"), key("enter"), tickMsg(time.Now()))
	if s := screenText(m); !strings.Contains(s, "c  copy") {
		t.Errorf("no copy key next to the result:\n%s", s)
	}
	// The terminal's own paste, from the full view, in the mode used last.
	m = send(m, key("enter"), tea.PasteMsg{Content: "two"}, key("enter"))
	if want := "polish:teh cat polish:two"; strings.Join(f.tries, " ") != want {
		t.Errorf("tries = %q, want %q", f.tries, want)
	}
	// Other screens ignore it.
	if m = send(m, key("?"), tea.PasteMsg{Content: "x"}); m.inputMode != "" {
		t.Error("a paste on the help screen opened the box")
	}
}

// A text the server would refuse stays in the box, with the reason; a blank
// one is not sent.
func TestTooLongTextStaysInTheBox(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	m = send(m, tea.PasteMsg{Content: strings.Repeat("word ", server.MaxText/5+1)}, key("enter"))
	if s := screenText(m); len(f.tries) != 0 || m.inputMode == "" || !strings.Contains(s, "larger than 64 KB") {
		t.Errorf("tries %d, box open %v:\n%s", len(f.tries), m.inputMode != "", s)
	}
	m = send(m, key("esc"), key("f"), tea.PasteMsg{Content: "  \n "}, key("enter"))
	if len(f.tries) != 0 || m.inputMode != "" {
		t.Errorf("blank text: tries %q, box open %v", f.tries, m.inputMode != "")
	}
}
