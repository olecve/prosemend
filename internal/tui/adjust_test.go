package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"time"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
	"github.com/olecve/prosemend/internal/textdiff"
)

func TestAdjustKeysSendTheResult(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: "pls send teh file asap", Output: "pls send the file asap"})
	m = send(m, tickMsg(time.Now()))
	s := screenText(m)
	for _, want := range []string{"s  shorter", "g  friendlier", "t  formal", "5 words", "casual ", " formal"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q:\n%s", want, s)
		}
	}
	m = send(m, key("s"), key("enter"), key("g"), key("t"))
	want := "shorten:pls send the file asap friendly:pls send the file asap formal:pls send the file asap"
	if strings.Join(f.tries, " ") != want {
		t.Errorf("tries = %q", f.tries)
	}
	if m.detailID != "" {
		t.Error("g in the full view did not go back to the dashboard")
	}
}

func TestChainShowsWhereItCameFromAndWarnsAgainstTheStart(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: "we pay 1200 on friday", Output: "We pay 1200 on Friday."})
	f.state.AddEvent(server.Event{ID: "r2", Mode: engine.ModeFormal, Input: "We pay 1200 on Friday.", Output: "We will pay $1,200 on Friday."})
	f.state.AddEvent(server.Event{ID: "r3", Mode: engine.ModeShorten, Input: "We will pay $1,200 on Friday.", Output: "Payment: $1,200, Friday."})
	m = send(m, tickMsg(time.Now()))
	s := screenText(m)
	for _, want := range []string{"← r2", "The result of r2", "Compared with your text in r1: a number changed, a currency sign changed."} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q:\n%s", want, s)
		}
	}
	if events := f.state.Events(); root(events, 2) != 0 || parent(events, 0) != -1 {
		t.Error("root or parent")
	}
}

func TestToneTrack(t *testing.T) {
	if got := ansi.Strip(toneTrack(1, 4)); got != "━○━━●━━" {
		t.Errorf("toneTrack(1, 4) = %q", got)
	}
	if got := ansi.Strip(toneTrack(3, 3)); got != "━━━●━━━" || len([]rune(got)) != textdiff.ToneSteps {
		t.Errorf("toneTrack(3, 3) = %q", got)
	}
	if got := ansi.Strip(measures("a b c d", "a b c")); got != "4 → 3 words  ·  casual ━━━●━━━ formal" {
		t.Errorf("measures = %q", got)
	}
}

func TestPickerStartsOnTheLastModel(t *testing.T) {
	f := &fakeBackend{models: []ModelFile{{Path: "models/a.gguf"}, {Path: "models/b.gguf"}}, last: Choice{Model: "models/b.gguf"}}
	m := newTestModel(f, nil)
	if s := screenText(m); !strings.Contains(s, "▸ b.gguf") {
		t.Errorf("cursor not on the last model:\n%s", s)
	}
	m = send(m, key("enter"))
	if len(f.started) != 1 || f.started[0].Model != "models/b.gguf" {
		t.Errorf("started %+v", f.started)
	}
}

// Asking a mode again for the same text selects the answer there is.
func TestAdjustDoesNotRepeatARequest(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModePolish, Input: "How is it going?", Output: "How is it going?"})
	f.state.AddEvent(server.Event{ID: "r2", Mode: engine.ModeShorten, Input: "How is it going?", Output: "How is it going?"})
	m = send(m, tickMsg(time.Now()), key("up"))
	if s := screenText(m); !strings.Contains(s, "No changes") || strings.Contains(s, "Result") {
		t.Errorf("unchanged text shown twice:\n%s", s)
	}
	m = send(m, key("s"))
	s := screenText(m)
	if len(f.tries) != 0 || m.selectedID != "r2" || !strings.Contains(s, "shorten keeps this text as it is (r2)") {
		t.Errorf("tries %q, selected %s:\n%s", f.tries, m.selectedID, s)
	}
	send(m, key("t"))
	if len(f.tries) != 1 || f.tries[0] != "formal:How is it going?" {
		t.Errorf("tries = %q", f.tries)
	}
}
