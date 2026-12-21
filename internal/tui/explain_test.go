package tui

import (
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
)

func TestWhyExplainsTheChanges(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: "same", Output: "same"})
	f.state.AddEvent(server.Event{ID: "r2", Mode: engine.ModeFix, Input: "teh cat", Output: "teh cat", Rejected: true, RejectedAnswer: "The cat."})
	m = send(m, tickMsg(time.Now()))
	if s := screenText(m); !strings.Contains(s, "w  why") {
		t.Errorf("no why key:\n%s", s)
	}

	// The answer that fix did not use is explained, as it is what is shown.
	next, cmd := m.Update(key("w"))
	m = next.(model)
	if s := screenText(m); !strings.Contains(s, "The model is explaining the changes…") {
		t.Errorf("no progress shown:\n%s", s)
	}
	m = send(m, cmd())
	s := screenText(m)
	if len(f.explained) != 1 || f.explained[0] != "teh cat → The cat." || !strings.Contains(s, "Why   the model can be wrong") || !strings.Contains(s, "- because") {
		t.Errorf("explained %q:\n%s", f.explained, s)
	}
	if _, cmd := m.Update(key("w")); cmd != nil {
		t.Error("w asked again for an explanation that is there")
	}
	// It is in the full view too, which has the key.
	if s := screenText(send(m, key("enter"))); !strings.Contains(s, "- because") || !strings.Contains(s, "w  why") {
		t.Errorf("full view:\n%s", s)
	}

	// A request that changed nothing has nothing to explain.
	m = send(m, key("up"))
	if _, cmd := m.Update(key("w")); cmd != nil {
		t.Error("w asked to explain no change")
	}
	if s := screenText(send(m, key("w"))); !strings.Contains(s, "no changes to explain") {
		t.Errorf("no note:\n%s", s)
	}
}

func TestWhyErrorCanBeRetried(t *testing.T) {
	f := &fakeBackend{explainErr: errors.New("prosemend: no engine is running")}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModePolish, Input: "a", Output: "b"})
	m = send(m, tickMsg(time.Now()))
	m = press(t, m, "w")
	if s := screenText(m); !strings.Contains(s, "no engine is running  (w tries again)") {
		t.Errorf("error:\n%s", s)
	}
	f.explainErr = nil
	m = press(t, m, "w")
	if s := screenText(m); !strings.Contains(s, "- because") || len(f.explained) != 2 {
		t.Errorf("retry:\n%s", s)
	}
}

// The explanation shares the room with the texts, and the screen keeps its height.
func TestLongExplanationFits(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	long := strings.Repeat("line\n", 40)
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: long + "teh", Output: long + "the"})
	m = send(m, tickMsg(time.Now()), tea.WindowSizeMsg{Width: 80, Height: 30})
	m.explains["r1"] = &explanation{text: strings.Repeat("- reason\n", 40)}
	s := screenText(m)
	if lines := strings.Split(s, "\n"); len(lines) != 30 || !strings.Contains(s, "Fixed") || !strings.Contains(s, "- reason") || !strings.Contains(s, "quit") {
		t.Errorf("%d lines:\n%s", len(lines), s)
	}
}

func TestCutBlockKeepsSomeText(t *testing.T) {
	b := []string{"label", "1", "2", "3", "4"}
	if got := cutBlock(b, 1); len(got) != 3 || got[1] != "1" || !strings.Contains(got[2], "3 more lines") {
		t.Errorf("cut to 1: %q", got)
	}
	if got := cutBlock(b, 4); len(got) != 5 {
		t.Errorf("one line too long: %q", got)
	}
}

func TestPickerKeepsKeysInATinyWindow(t *testing.T) {
	f := &fakeBackend{}
	for _, name := range strings.Fields("a b c d e f g h i j") {
		f.models = append(f.models, ModelFile{Path: "models/" + name + ".gguf"})
	}
	m := send(newTestModel(f, nil), tea.WindowSizeMsg{Width: 45, Height: 12})
	lines := strings.Split(screenText(m), "\n")
	if len(lines) != 12 || !strings.Contains(lines[11], "quit") {
		t.Errorf("%d lines:\n%s", len(lines), strings.Join(lines, "\n"))
	}
}

func TestDashboardHintsAtWhyAndKeepsRequestsOutOfTheLog(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: "teh cat", Output: "the cat"})
	m = send(m, tickMsg(time.Now()), tea.WindowSizeMsg{Width: 120, Height: 30})
	s := screenText(m)
	if !regexpMatch(`Original\n.*teh cat\n.*Fixed   c  copy\n.*the cat`, s) {
		t.Errorf("the result is not below the original:\n%s", s)
	}
	// The keys for the request are at the bottom, above the bar for all.
	if !regexpMatch(` c  copy   w  why   e  edit original   enter  full view\n`, s) {
		t.Errorf("no request keys above the key bar:\n%s", s)
	}
	// The log leaves out what the request list shows.
	if strings.Contains(s, "r1 fix:") {
		t.Errorf("request in the log:\n%s", s)
	}
}

func regexpMatch(re, s string) bool { return regexp.MustCompile(re).MatchString(s) }

func TestWhyLinesPutChangesInAColumn(t *testing.T) {
	text := `- "hey" → "Hey": A sentence starts with a capital letter.
- added "the": Both of you know which meeting it is, so it is "the meeting".
- "Each of the teams have" → "Each of the teams has": Each is one, so the verb is "has".
- added ".": A sentence ends with a full stop.
A note the model added.`
	got := strings.Join(whyLines(text, 60), "\n")
	want := strings.Join([]string{
		"hey → Hey   A sentence starts with a capital letter.",
		"added the   Both of you know which meeting it is, so it is",
		`            "the meeting".`,
		"Each of the teams have → Each of the teams has",
		`            Each is one, so the verb is "has".`,
		`added "."   A sentence ends with a full stop.`,
		"A note the model added.",
	}, "\n")
	if ansi.Strip(got) != want {
		t.Errorf("got\n%s\nwant\n%s", ansi.Strip(got), want)
	}
}
