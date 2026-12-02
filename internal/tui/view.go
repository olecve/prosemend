package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/olecve/proofbridge/internal/server"
	"github.com/olecve/proofbridge/internal/textdiff"
)

func (m model) View() tea.View {
	var content string
	if m.screen == screenPicker {
		content = m.pickerView()
	} else {
		content = m.dashboardView()
	}
	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

func (m model) header() string {
	return titleStyle.Render("proofbridge") + dimStyle.Render(" "+m.opt.Version)
}

func (m model) pickerView() string {
	w := m.width
	var b []string
	b = append(b, m.header(), "", boldStyle.Render("Choose an engine"), "")
	for i, it := range m.items {
		line := "  " + it.label()
		if !it.choice.Fake {
			line += dimStyle.Render("  " + humanSize(it.size))
			if m.llamaErr != "" {
				line += warnStyle.Render("  needs llama-server")
			}
		}
		if i == m.cursor {
			line = cursorStyle.Render("▸ ") + boldStyle.Render(it.label()) + strings.TrimPrefix(line, "  "+it.label())
		}
		b = append(b, cut(line, w))
	}
	b = append(b, "")
	if len(m.items) == 1 {
		b = append(b, cut(dimStyle.Render("No models yet. Put a .gguf file in "+m.opt.Backend.ModelsDir()+" and press r."), w))
	}
	if m.llamaErr != "" {
		b = append(b, cut(warnStyle.Render(m.llamaErr), w))
	} else if bin, _ := m.opt.Backend.LlamaServer(); bin != "" {
		b = append(b, cut(dimStyle.Render("llama-server: "+bin), w))
	}
	if m.starting {
		b = append(b, "", cut(warnStyle.Render("Starting…"), w))
	}
	if m.pickerErr != "" {
		b = append(b, "", cut(errStyle.Render(m.pickerErr), w))
	}
	b = append(b, "", keyBar(w, "↑↓", "move", "enter", "start", "r", "rescan", "q", "quit"))
	return strings.Join(b, "\n")
}

func (m model) dashboardView() string {
	w := m.width
	st := m.opt.State.Status()
	events := m.opt.State.Events()

	var top []string
	status := warnStyle.Render("● starting")
	switch {
	case st.Err != "":
		status = errStyle.Render("● failed")
	case st.Ready:
		status = okStyle.Render("● ready")
	}
	top = append(top,
		cut(m.header()+"  "+status+"  "+st.Engine, w),
		cut(dimStyle.Render("API ")+addrStyle.Render(m.opt.Backend.Addr())+dimStyle.Render("  (POST /fix, /polish)"), w),
	)
	if st.Err != "" {
		top = append(top, cut(errStyle.Render(st.Err), w))
		for _, l := range st.Detail {
			top = append(top, cut(dimStyle.Render("  "+l), w))
		}
	}
	top = append(top, "")

	var bottom []string
	if m.inputMode != "" {
		bottom = append(bottom, m.inputLine(),
			keyBar(w, "enter", "send", "esc", "cancel"))
	} else {
		bottom = append(bottom, keyBar(w, "f", "try fix", "p", "try polish", "↑↓", "select", "m", "models", "q", "quit"))
	}

	// Split the rest between the request list, the diff and the log.
	rest := max(m.height-len(top)-len(bottom)-1, 9)
	listRows := min(max(len(events), 1), max(rest/4, 3))
	logRows := max(rest/5, 2)
	diffRows := max(rest-listRows-logRows-4, 2)

	mid := []string{boldStyle.Render("Recent requests")}
	mid = append(mid, m.eventList(events, listRows)...)
	mid = append(mid, "")
	mid = append(mid, m.diffView(events, diffRows)...)
	mid = append(mid, "", boldStyle.Render("Log"))
	mid = append(mid, m.logView(logRows)...)

	all := append(top, mid...)
	if m.height > 0 {
		// Fill or cut to the screen height, so the key bar stays at the bottom.
		for len(all)+len(bottom) < m.height {
			all = append(all, "")
		}
		all = all[:max(min(len(all), m.height-len(bottom)), 0)]
	}
	return strings.Join(append(all, bottom...), "\n")
}

// inputLine shows the try-it box on one line: line breaks as ⏎, and the
// end of a long text, where the typing happens.
func (m model) inputLine() string {
	prefix := boldStyle.Render(string(m.inputMode) + "> ")
	text := strings.NewReplacer("\r\n", "⏎", "\n", "⏎", "\r", "⏎").Replace(string(m.input))
	if avail := m.width - ansi.StringWidth(prefix) - 1; m.width > 0 && ansi.StringWidth(text) > avail {
		text = ansi.TruncateLeft(text, ansi.StringWidth(text)-avail+1, "…")
	}
	return cut(prefix+text+cursorStyle.Render("█"), m.width)
}

func (m model) eventList(events []server.Event, rows int) []string {
	if len(events) == 0 {
		return []string{dimStyle.Render("  none yet: press f, or use the Quick Action")}
	}
	// Keep the selection in view.
	sel := selectedIndex(events, m.selectedID)
	start := max(0, min(sel-rows/2, len(events)-rows))
	var out []string
	for i := start; i < len(events) && len(out) < rows; i++ {
		e := events[i]
		line := fmt.Sprintf("%s  %-4s %-6s %5d ms  %s", e.Start.Format("15:04:05"), e.ID, e.Mode, e.Duration.Milliseconds(), eventSummary(e))
		if i == sel {
			out = append(out, cut(cursorStyle.Render("▸ ")+line, m.width))
		} else {
			out = append(out, cut("  "+line, m.width))
		}
	}
	return out
}

func eventSummary(e server.Event) string {
	switch {
	case e.Err != nil:
		return errStyle.Render("error")
	case e.Rejected:
		return warnStyle.Render(fmt.Sprintf("kept original (%.0f%% changed)", e.Ratio*100))
	}
	d, i := textdiff.Changes(textdiff.Words(e.Input, e.Output))
	if d+i == 0 {
		return dimStyle.Render("no changes")
	}
	return okStyle.Render(fmt.Sprintf("-%d +%d words", d, i))
}

func (m model) diffView(events []server.Event, rows int) []string {
	sel := selectedIndex(events, m.selectedID)
	if sel < 0 {
		return nil
	}
	e := events[sel]
	out := []string{boldStyle.Render("Changes in " + e.ID)}
	var body string
	switch {
	case e.Err != nil:
		body = errStyle.Render(e.Err.Error())
	case e.Rejected:
		body = warnStyle.Render("The answer changed too much for fix mode, so the text was kept. The answer was:") +
			"\n" + renderDiff(textdiff.Words(e.Input, e.RejectedAnswer))
	default:
		body = renderDiff(textdiff.Words(e.Input, e.Output))
	}
	lines := wrap(body, max(m.width-2, 10))
	if len(lines) > rows {
		lines = append(lines[:rows-1], dimStyle.Render(fmt.Sprintf("… %d more lines", len(lines)-rows+1)))
	}
	for _, l := range lines {
		out = append(out, "  "+l)
	}
	return out
}

func (m model) logView(rows int) []string {
	logs := m.opt.State.Logs()
	if len(logs) > rows {
		logs = logs[len(logs)-rows:]
	}
	var out []string
	for _, l := range logs {
		text := l.Time.Format("15:04:05") + "  " + l.Text
		if l.Err {
			text = errStyle.Render(text)
		} else {
			text = dimStyle.Render(text)
		}
		out = append(out, cut("  "+text, m.width))
	}
	return out
}
