package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
	"github.com/olecve/prosemend/internal/textdiff"
)

// Adjusting a result: s, g and t send the selected result through another
// mode, as the next step of a chain. A request whose text is an earlier
// request's result is the next step after it, however it was sent.

// adjustKeys are the keys that adjust a result, and their modes.
var adjustKeys = map[string]engine.Mode{
	"s": engine.ModeShorten,
	"g": engine.ModeFriendly,
	"t": engine.ModeFormal,
}

// parent is the index of the request whose result is the text of
// events[i], or -1.
func parent(events []server.Event, i int) int {
	for j := i - 1; j >= 0; j-- {
		if e := events[j]; !e.Running && e.Err == nil && e.Output != e.Input && e.Output == events[i].Input {
			return j
		}
	}
	return -1
}

// root is the index of the first request of the chain that events[i] is in:
// the one with the user's own text.
func root(events []server.Event, i int) int {
	for p := parent(events, i); p >= 0; p = parent(events, i) {
		i = p
	}
	return i
}

// adjust sends the result of the request with id through mode.
func (m model) adjust(id string, mode engine.Mode) (tea.Model, tea.Cmd) {
	events := m.opt.State.Events()
	i := selectedIndex(events, id)
	if i < 0 {
		return m, nil
	}
	text := corrected(events[i])
	if text == "" {
		text = events[i].Output // no change: adjust the text as it is
	}
	if text == "" || events[i].Running {
		m.clipNote = warnStyle.Render("no result to adjust yet")
		return m, nil
	}
	m.detailID = ""
	m.follow = true
	m.opt.Backend.Try(mode, text)
	return m, nil
}

// adjustBlock shows the result's length and tone, as gauges with the keys
// that move them. Before is the text the request started from.
func adjustBlock(before, after string) []string {
	wb, wa := textdiff.WordCount(before), textdiff.WordCount(after)
	length := fmt.Sprintf("%d words", wa)
	if wb != wa && wb > 0 {
		length = fmt.Sprintf("%d → %d words (%+d%%)", wb, wa, (wa-wb)*100/wb)
	}
	track := toneTrack(textdiff.Tone(before), textdiff.Tone(after))
	pad := func(s string) string { return s + strings.Repeat(" ", max(30-len([]rune(s)), 2)) }
	k := func(key, label string) string { return keyStyle.Render(" "+key+" ") + " " + label }
	return []string{
		"  " + dimStyle.Render("length  ") + pad(length) + k("s", "shorter"),
		"  " + dimStyle.Render("tone    ") + dimStyle.Render("casual ") + track + dimStyle.Render(" formal") +
			strings.Repeat(" ", 30-ToneWidth-14) + k("g", "friendlier") + "   " + k("t", "more formal"),
	}
}

// ToneWidth is the width of a toneTrack.
const ToneWidth = textdiff.ToneSteps

// toneTrack draws the tone as a slider: ● where the text is now, ○ where it
// was before, when that is somewhere else.
func toneTrack(before, after int) string {
	var b strings.Builder
	for i := range textdiff.ToneSteps {
		switch i {
		case after:
			b.WriteString(cursorStyle.Render("●"))
		case before:
			b.WriteString(dimStyle.Render("○"))
		default:
			b.WriteString(dimStyle.Render("━"))
		}
	}
	return b.String()
}

// chainNote says which request's result e started from, and what changed
// against the user's own text at the start of the chain: "", or a line.
func chainNote(events []server.Event, i int) (from string, warning string) {
	p := parent(events, i)
	if p < 0 {
		return "", ""
	}
	r := root(events, i)
	if w := textdiff.Warnings(events[r].Input, events[i].Output); len(w) > 0 && events[i].Output != "" {
		warning = fmt.Sprintf("Compared with your text in %s: %s.", events[r].ID, strings.Join(w, ", "))
	}
	return events[p].ID, warning
}
