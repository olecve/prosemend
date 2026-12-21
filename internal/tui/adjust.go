package tui

import (
	"fmt"
	"strings"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
	"github.com/olecve/prosemend/internal/textdiff"
)

// Adjusting a result: s, g and t choose a style for the selected result,
// and enter sends it. A style of more than one change runs as steps, one
// mode at a time, as the models follow one direction better than two: the
// tone first, then shorter. A request whose text is an earlier request's
// result is the next step after it, however it was sent.

// style is a style chosen for a result and not sent yet.
type style struct {
	id      string // the request whose result it is for
	shorter bool
	tone    int // -1 friendlier, 0 as it is, 1 more formal
}

// steps are the modes that make the style, in order.
func (s style) steps() []engine.Mode {
	var out []engine.Mode
	switch s.tone {
	case -1:
		out = append(out, engine.ModeFriendly)
	case 1:
		out = append(out, engine.ModeFormal)
	}
	if s.shorter {
		out = append(out, engine.ModeShorten)
	}
	return out
}

// String is the style in words: "friendlier, shorter".
func (s style) String() string {
	var out []string
	for _, mode := range s.steps() {
		out = append(out, stepName[mode])
	}
	return strings.Join(out, ", ")
}

var stepName = map[engine.Mode]string{
	engine.ModeFriendly: "friendlier",
	engine.ModeFormal:   "more formal",
	engine.ModeShorten:  "shorter",
}

// styleRun is a style that was sent: the steps still to go.
type styleRun struct {
	from  string        // the request it started from
	steps []engine.Mode // the steps left; the first one is running
	text  string        // the text the first step works on
	sent  bool          // the first step was sent, rather than found
	last  string        // the request of the last step done
	total int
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

// chooseStyle changes the style for the result of request id with key s,
// g or t. Nothing is sent until sendStyle.
func (m model) chooseStyle(id, key string) model {
	events := m.opt.State.Events()
	i := selectedIndex(events, id)
	switch {
	case i < 0:
		return m
	case m.run != nil:
		m.clipNote = warnStyle.Render("wait for the style that is running")
		return m
	case events[i].Running || resultText(events[i]) == "":
		m.clipNote = warnStyle.Render("no result to adjust yet")
		return m
	}
	st := style{id: id}
	if m.style != nil && m.style.id == id {
		st = *m.style
	}
	switch key {
	case "s":
		st.shorter = !st.shorter
	case "g":
		st.tone = map[bool]int{true: 0, false: -1}[st.tone == -1]
	case "t":
		st.tone = map[bool]int{true: 0, false: 1}[st.tone == 1]
	}
	m.style = nil
	if len(st.steps()) > 0 {
		m.style = &st
	}
	m.detailID = ""
	return m
}

// resultText is the text a style works on: the result, or the text as it is
// when nothing changed.
func resultText(e server.Event) string {
	if t := corrected(e); t != "" {
		return t
	}
	return e.Output
}

// sendStyle sends the chosen style.
func (m model) sendStyle() model {
	events := m.opt.State.Events()
	i := selectedIndex(events, m.style.id)
	st := *m.style
	m.style = nil
	if i < 0 {
		return m
	}
	m.run = &styleRun{from: st.id, steps: st.steps(), text: resultText(events[i]), last: st.id, total: len(st.steps())}
	m.follow = true
	return m.advance()
}

// advance moves a running style on: it sends the next step once the one
// before is done. The models answer a text the same way every time, so a
// step that already ran on the same text is used, not sent again.
func (m model) advance() model {
	r := m.run
	for r != nil && len(r.steps) > 0 {
		mode := r.steps[0]
		j := -1
		for k, e := range m.opt.State.Events() {
			if e.Mode == mode && e.Input == r.text && (e.Err == nil || r.sent) {
				j = k
			}
		}
		if j < 0 {
			if !r.sent {
				m.opt.Backend.Try(mode, r.text)
				r.sent = true
			}
			return m // until the request shows up
		}
		e := m.opt.State.Events()[j]
		switch {
		case e.Running:
			m.selectedID = e.ID
			return m
		case e.Err != nil:
			m.clipNote = errStyle.Render(fmt.Sprintf("%s failed in %s, so the style stopped there", mode, e.ID))
			m.run, m.selectedID = nil, e.ID
			return m
		}
		r.text, r.last, r.sent, r.steps = e.Output, e.ID, false, r.steps[1:]
	}
	if r != nil {
		events := m.opt.State.Events()
		m.selectedID, m.follow = r.last, selectedIndex(events, r.last) == len(events)-1
		if i := selectedIndex(events, r.from); i >= 0 && r.text == resultText(events[i]) {
			m.clipNote = warnStyle.Render("the model keeps this text as it is; try another style, or e to edit it")
		}
		m.run = nil
	}
	return m
}

// styleRows show the style for request e under its result, as two
// switches with the choice lit: what s, g and t change, and enter sends.
// While a style runs, they show its progress.
func (m model) styleRows(e server.Event) []string {
	switch {
	case m.run != nil:
		step := m.run.total - len(m.run.steps) + 1
		return []string{"", "  " + warnStyle.Render(fmt.Sprintf("Making it %s, step %d of %d…", stepName[m.run.steps[0]], step, m.run.total))}
	case e.Running || e.Err != nil:
		return nil
	}
	st := style{id: e.ID}
	if m.style != nil && m.style.id == e.ID {
		st = *m.style
	}
	choice := func(names []string, lit int) string {
		var out []string
		for i, n := range names {
			if i == lit {
				out = append(out, keyStyle.Render(" "+n+" "))
			} else {
				out = append(out, dimStyle.Render(" "+n+" "))
			}
		}
		return strings.Join(out, " ")
	}
	length := 0
	if st.shorter {
		length = 1
	}
	rows := []string{"",
		"  " + dimStyle.Render("Length ") + choice([]string{"as is", "shorter"}, length) + dimStyle.Render("   s"),
		"  " + dimStyle.Render("Tone   ") + choice([]string{"friendlier", "as is", "more formal"}, st.tone+1) + dimStyle.Render("   g t"),
	}
	if len(st.steps()) > 0 {
		rows[1] += "      " + keyBar(0, "enter", "apply", "esc", "cancel")
	}
	for i := range rows {
		rows[i] = cut(rows[i], m.width)
	}
	return rows
}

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
