package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/olecve/prosemend/internal/server"
)

// explanation is the model's answer to "why", for one request. While it is
// on the way, it is there and empty.
type explanation struct {
	text string
	err  error
}

// explainedMsg is the answer of Backend.Explain for request id.
type explainedMsg struct {
	id   string
	text string
	err  error
	took time.Duration
}

// corrected is what the request with e changed the text to: the result, or
// the answer that fix did not use. "" when it changed nothing.
func corrected(e server.Event) string {
	switch {
	case e.Running || e.Err != nil:
		return ""
	case e.Rejected:
		return e.RejectedAnswer
	case e.Output != e.Input:
		return e.Output
	}
	return ""
}

// explain asks the model why each change of the request with id was made.
func (m model) explain(id string) (tea.Model, tea.Cmd) {
	events := m.opt.State.Events()
	i := selectedIndex(events, id)
	if i < 0 {
		return m, nil
	}
	e := events[i]
	to := corrected(e)
	switch x := m.explains[id]; {
	case to == "":
		m.clipNote = warnStyle.Render("no changes to explain")
		return m, nil
	case x != nil && x.err == nil:
		return m, nil // asked already; an error can be retried
	}
	m.explains[id] = &explanation{}
	b := m.opt.Backend
	return m, func() tea.Msg {
		start := time.Now()
		text, err := b.Explain(e.Input, to)
		return explainedMsg{id: id, text: text, err: err, took: time.Since(start)}
	}
}
