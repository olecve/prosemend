package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"time"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
	"github.com/olecve/prosemend/internal/textdiff"
)

// s, g and t choose a style; enter sends it, as steps one after another.
func TestStyleIsChosenThenSentInSteps(t *testing.T) {
	f := &fakeBackend{quiet: true}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: "pls send teh file asap", Output: "pls send the file asap"})
	m = send(m, tickMsg(time.Now()))
	s := screenText(m)
	for _, want := range []string{"Adjust   s  shorter      g  friendlier      t  more formal", "5 words", "casual ", " formal"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q:\n%s", want, s)
		}
	}
	m = send(m, key("s"), key("g"), key("t"), key("t"), key("t"))
	if len(f.tries) != 0 {
		t.Fatalf("choosing sent %q", f.tries)
	}
	if s := screenText(m); !regexpMatch(`s  shorter ✓ .* g  friendlier .* t  more formal ✓ *\n.* enter  apply   esc  cancel   more formal → shorter`, s) || strings.Contains(s, "enter  open") {
		t.Errorf("no chosen style:\n%s", s)
	}
	m = send(m, key("esc"))
	if m.style != nil || len(f.tries) != 0 {
		t.Errorf("esc kept the style %+v, tries %q", m.style, f.tries)
	}

	m = send(m, key("g"), key("s"), key("enter"))
	if strings.Join(f.tries, " ") != "friendly:pls send the file asap" {
		t.Fatalf("first step: tries = %q", f.tries)
	}
	if s := screenText(m); !strings.Contains(s, "Making it friendlier…  step 1 of 2") {
		t.Errorf("no progress:\n%s", s)
	}
	f.state.AddEvent(server.Event{ID: "r2", Mode: engine.ModeFriendly, Input: "pls send the file asap", Running: true})
	m = send(m, tickMsg(time.Now()))
	f.state.AddEvent(server.Event{ID: "r2", Mode: engine.ModeFriendly, Input: "pls send the file asap", Output: "Could you send the file soon?"})
	m = send(m, tickMsg(time.Now()))
	if strings.Join(f.tries, " ") != "friendly:pls send the file asap shorten:Could you send the file soon?" {
		t.Fatalf("second step: tries = %q", f.tries)
	}
	f.state.AddEvent(server.Event{ID: "r3", Mode: engine.ModeShorten, Input: "Could you send the file soon?", Output: "Send the file soon?"})
	m = send(m, tickMsg(time.Now()))
	if m.run != nil || m.selectedID != "r3" {
		t.Errorf("after the last step: run %+v, selected %s", m.run, m.selectedID)
	}

	// The same style again uses the steps there are.
	m = send(m, key("up"), key("up"), key("g"), key("s"), key("enter"))
	if len(f.tries) != 2 || m.run != nil || m.selectedID != "r3" {
		t.Errorf("repeated: tries %q, run %+v, selected %s", f.tries, m.run, m.selectedID)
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
	for _, want := range []string{"← r2", "↳r2  formal", "↳r3  shorten", "Before (the result of r2)", "Compared with your text in r1: a number changed, a currency sign"} {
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

// A style the model does not change the text for says so.
func TestStyleThatChangesNothingSaysSo(t *testing.T) {
	f := &fakeBackend{}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModePolish, Input: "How is it going?", Output: "How is it going?"})
	f.state.AddEvent(server.Event{ID: "r2", Mode: engine.ModeShorten, Input: "How is it going?", Output: "How is it going?"})
	m = send(m, tickMsg(time.Now()), key("up"))
	if s := screenText(m); !strings.Contains(s, "No changes") || regexpMatch(`│   Result`, s) {
		t.Errorf("unchanged text shown twice:\n%s", s)
	}
	m = send(m, key("s"), key("enter"))
	if s := screenText(m); len(f.tries) != 0 || m.selectedID != "r2" || !strings.Contains(s, "the model keeps this text as it is") {
		t.Errorf("tries %q, selected %s:\n%s", f.tries, m.selectedID, s)
	}
}

// A fix that kept the original is styled from the original, not from the
// answer it refused.
func TestStyleOnAKeptOriginalUsesTheOriginal(t *testing.T) {
	f := &fakeBackend{quiet: true}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: "we pay 1000", Output: "we pay 1000", Rejected: true, RejectedAnswer: "We pay 9000."})
	m = send(m, tickMsg(time.Now()), key("t"), key("enter"))
	if strings.Join(f.tries, " ") != "formal:we pay 1000" {
		t.Errorf("tries = %q", f.tries)
	}
}

// A style is sent only from the request it was chosen for: on another one,
// enter opens the full view.
func TestEnterOnAnotherRequestOpensIt(t *testing.T) {
	f := &fakeBackend{quiet: true}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: "teh cat", Output: "the cat"})
	f.state.AddEvent(server.Event{ID: "r2", Mode: engine.ModeFix, Input: "teh dog", Output: "the dog"})
	m = send(m, tickMsg(time.Now()), key("s"), key("up"))
	if s := screenText(m); !strings.Contains(s, "enter  full view") {
		t.Errorf("no full view key on r1:\n%s", s)
	}
	m = send(m, key("enter"))
	if len(f.tries) != 0 || m.detailID != "r1" {
		t.Errorf("tries %q, full view of %q", f.tries, m.detailID)
	}
	m = send(m, key("esc"), key("down"), key("enter"))
	if strings.Join(f.tries, " ") != "shorten:the dog" {
		t.Errorf("back on r2: tries %q", f.tries)
	}
}

// A step sent again waits for its new request, not an older one that failed
// on the same text; esc stops a style that waits.
func TestStyleWaitsForItsOwnRequest(t *testing.T) {
	f := &fakeBackend{quiet: true}
	m := newTestModel(f, &Choice{Fake: true})
	f.state.AddEvent(server.Event{ID: "r1", Mode: engine.ModeFix, Input: "teh cat", Output: "the cat"})
	f.state.AddEvent(server.Event{ID: "r2", Mode: engine.ModeShorten, Input: "the cat", Err: errors.New("no engine is running")})
	m = send(m, tickMsg(time.Now()), key("up"), key("s"), key("enter"), tickMsg(time.Now()))
	if m.run == nil || strings.Contains(screenText(m), "the style stopped there") {
		t.Fatalf("stopped on the old request:\n%s", screenText(m))
	}
	if s := screenText(m); !strings.Contains(s, "esc  stop") {
		t.Errorf("no esc key:\n%s", s)
	}
	m = send(m, key("esc"))
	if m.run != nil || !strings.Contains(screenText(m), "stopped the style") {
		t.Errorf("esc: run %+v:\n%s", m.run, screenText(m))
	}
}
