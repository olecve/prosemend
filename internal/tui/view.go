package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
	"github.com/olecve/prosemend/internal/textdiff"
)

func (m model) View() tea.View {
	var content string
	switch {
	case m.screen == screenPicker:
		content = m.pickerView()
	case m.promptMode != "":
		content = m.promptView()
	case m.detailID != "":
		content = m.detailView()
	default:
		content = m.dashboardView()
	}
	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

func (m model) header() string {
	return titleStyle.Render("prosemend") + dimStyle.Render(" "+m.opt.Version)
}

func (m model) pickerView() string {
	w := m.width
	head := []string{m.header(), "", boldStyle.Render("Choose an engine"), ""}
	var b []string // the list; the selected row is b[cursorLine]
	cursorLine := 0
	for i, it := range m.items {
		if it.cat != nil && (i == 0 || m.items[i-1].cat == nil) {
			b = append(b, "", dimStyle.Render("  Download"))
		}
		if it.choice.Fake && i > 0 {
			b = append(b, "")
		}
		var extra string
		switch {
		case it.link:
			extra = dimStyle.Render("  a Hugging Face file page or a direct .gguf link")
		case it.cat != nil:
			// The resume hint goes before the note, which may be cut.
			extra = dimStyle.Render("  " + humanSize(it.size))
			if it.partial {
				extra += warnStyle.Render("  partly downloaded, Enter resumes")
			}
			extra += dimStyle.Render("  " + it.cat.Note)
		case !it.choice.Fake:
			extra = dimStyle.Render("  " + humanSize(it.size))
			if m.llamaErr != "" {
				extra += warnStyle.Render("  needs llama-server")
			}
		}
		label := it.label()
		if it.cat != nil || it.link {
			label = "↓ " + label
		}
		line := "  " + label + extra
		if i == m.cursor {
			line = cursorStyle.Render("▸ ") + boldStyle.Render(label) + extra
		}
		if i == m.cursor {
			cursorLine = len(b)
		}
		b = append(b, cut(line, w))
		if i == m.cursor && it.cat != nil && it.cat.Page != "" {
			b = append(b, cut(dimStyle.Render("    about it: ")+addrStyle.Render(it.cat.Page), w))
		}
	}
	list := b
	b = []string{""} // the footer, below the list
	if len(m.opt.Backend.Models()) == 0 {
		hint := "No models yet. Download one above, or put a .gguf file in " + m.opt.Backend.ModelsDir() + " and press r."
		if m.opt.Download == nil {
			hint = "No models yet. Put a .gguf file in " + m.opt.Backend.ModelsDir() + " and press r."
		}
		b = append(b, cut(dimStyle.Render(hint), w))
	}
	if m.dl != nil {
		b = append(b, m.downloadView()...)
	}
	if m.note != "" {
		st := okStyle
		if m.noteErr {
			st = errStyle
		}
		for _, l := range wrap(m.note, max(w, 20)) {
			b = append(b, st.Render(l))
		}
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
	switch {
	case m.linking:
		b = append(b, m.linkLine(), dimStyle.Render("  A Hugging Face file page (…/blob/main/x.gguf) or a direct link to a .gguf file."),
			"", keyBar(w, "enter", "download", "ctrl+u", "clear", "esc", "cancel"))
	case m.dl != nil:
		b = append(b, "", keyBar(w, "enter", m.enterLabel(), "↑↓", "move", "x", "stop download", "q", "quit"))
	case m.started:
		b = append(b, "", keyBar(w, "enter", m.enterLabel(), "↑↓", "move", "r", "rescan", "q", "quit", "esc", "back"))
	default:
		b = append(b, "", keyBar(w, "enter", m.enterLabel(), "↑↓", "move", "r", "rescan", "q", "quit"))
	}
	if m.height > 0 {
		list = scrollList(list, cursorLine, m.height-len(head)-len(b))
	}
	return strings.Join(append(append(head, list...), b...), "\n")
}

// scrollList shows the part of a list that fits in rows lines, with the
// line at cursor (and the one after it, its details) in view. The first and
// last lines say how many lines are above and below. With room for all of
// it, the list is unchanged.
func scrollList(list []string, cursor, rows int) []string {
	rows = max(rows, 5) // too little room: the footer scrolls out instead
	if len(list) <= rows {
		return list
	}
	start := min(max(cursor-rows/2, 0), len(list)-rows)
	shown := slices.Clone(list[start : start+rows])
	if start > 0 {
		shown[0] = dimStyle.Render(fmt.Sprintf("  ↑ %d more", start+1))
	}
	if below := len(list) - start - rows; below > 0 {
		shown[rows-1] = dimStyle.Render(fmt.Sprintf("  ↓ %d more", below+1))
	}
	return shown
}

// enterLabel says what Enter does on the selected picker row.
func (m model) enterLabel() string {
	if m.cursor >= len(m.items) {
		return "start"
	}
	switch it := m.items[m.cursor]; {
	case it.link:
		return "paste a link"
	case it.cat != nil && it.partial:
		return "resume download"
	case it.cat != nil:
		return "download"
	}
	return "start"
}

// downloadView shows the running download: name, a progress bar with size
// and speed, and its status, like resuming after a dropped connection.
func (m model) downloadView() []string {
	d := m.dl
	lines := []string{cut("Downloading "+boldStyle.Render(d.name), m.width)}
	speed := ""
	if rate, ok := d.speed.rate(time.Now()); ok {
		speed = "  " + humanSize(int64(rate)) + "/s"
	}
	if d.total > 0 {
		pct := int(d.done * 100 / d.total)
		lines = append(lines, cut(fmt.Sprintf("%s %3d%%  %s / %s%s", okStyle.Render(bar(d.done, d.total, 30)), pct, humanSize(d.done), humanSize(d.total), speed), m.width))
	} else {
		lines = append(lines, cut(humanSize(d.done)+speed, m.width))
	}
	if d.status != "" {
		lines = append(lines, cut(warnStyle.Render(d.status), m.width))
	}
	return lines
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
	// The hardware goes first on the second line, so a long model name
	// cannot push it off the screen.
	top = append(top,
		cut(m.header()+"  "+status+"  "+st.Engine, w),
		cut(hardware(st)+dimStyle.Render("API ")+addrStyle.Render(m.opt.Backend.Addr())+dimStyle.Render("  (POST /fix, /polish)"), w),
	)
	if m.dl != nil {
		// A download started in the picker keeps running here.
		pct := ""
		if m.dl.total > 0 {
			pct = fmt.Sprintf(" %d%%", m.dl.done*100/m.dl.total)
		}
		top = append(top, cut(warnStyle.Render("Downloading "+m.dl.name+pct)+dimStyle.Render("  (x stops it)"), w))
	}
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
		keys := []string{"f", "try fix", "p", "try polish", "↑↓", "select"}
		if len(events) > 0 {
			keys = append(keys, "enter", "full view")
		}
		if m.opt.Prompts != nil {
			keys = append(keys, "v", "prompts")
		}
		bottom = append(bottom, keyBar(w, append(keys, "m", "models", "q", "quit")...))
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

// linkLine shows the paste-a-link box on one line, with the end of a long
// link visible.
func (m model) linkLine() string {
	prefix := boldStyle.Render("link> ")
	text := string(m.linkText)
	if avail := m.width - ansi.StringWidth(prefix) - 1; m.width > 0 && ansi.StringWidth(text) > avail {
		text = ansi.TruncateLeft(text, ansi.StringWidth(text)-avail+1, "…")
	}
	return cut(prefix+text+cursorStyle.Render("█"), m.width)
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
		speed := "          "
		if e.TokensPerSec > 0 {
			speed = fmt.Sprintf("%4.0f tok/s", e.TokensPerSec)
		}
		d := e.Duration
		if e.Running {
			d = time.Since(e.Start) // counts up with the ticks
		}
		line := fmt.Sprintf("%s  %-4s %-6s %5d ms %s  %s", e.Start.Format("15:04:05"), e.ID, e.Mode, d.Milliseconds(), speed, eventSummary(e))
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
	case e.Running:
		return warnStyle.Render("running…")
	case e.Err != nil:
		return errStyle.Render("error")
	case e.Rejected:
		return warnStyle.Render("kept original: " + e.RejectReason)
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
	return m.eventDiff(events[sel], rows)
}

// eventDiff shows a request's texts in at most rows lines, or all of them
// with unlimited rows.
func (m model) eventDiff(e server.Event, rows int) []string {
	out := []string{boldStyle.Render("Changes in " + e.ID)}
	rows-- // the heading above
	label := "Fixed"
	if e.Mode == engine.ModePolish {
		label = "Polished"
	}
	switch {
	case e.Running:
		out = append(out, cut("  "+warnStyle.Render("The model is working on it…"), m.width))
		return append(out, m.block("Original", e.Input, rows-1)...)
	case e.Err != nil:
		out = append(out, cut("  "+errStyle.Render(e.Err.Error()), m.width))
		return append(out, m.block("Original (kept)", e.Input, rows-1)...)
	case e.Rejected:
		chunks := textdiff.Words(e.Input, e.RejectedAnswer)
		out = append(out, cut("  "+warnStyle.Render("The answer "+e.RejectReason+", which fix mode does not allow, so the original was kept."), m.width))
		rows--
		out = append(out, m.block("Original (kept)", renderSide(chunks, textdiff.Delete), (rows+1)/2)...)
		return append(out, m.block("Answer (not used)", renderSide(chunks, textdiff.Insert), rows/2)...)
	}
	chunks := textdiff.Words(e.Input, e.Output)
	if e.Reasoning == "" {
		out = append(out, m.block("Original", renderSide(chunks, textdiff.Delete), (rows+1)/2)...)
		return append(out, m.block(label, renderSide(chunks, textdiff.Insert), rows/2)...)
	}
	// A reasoning model's thinking goes last, in what room is left.
	out = append(out, m.block("Original", renderSide(chunks, textdiff.Delete), (rows+2)/3)...)
	out = append(out, m.block(label, renderSide(chunks, textdiff.Insert), (rows+1)/3)...)
	return append(out, m.block("Model's reasoning", dimStyle.Render(e.Reasoning), rows/3)...)
}

// block shows a label and a wrapped, indented text in at most rows lines.
func (m model) block(label, text string, rows int) []string {
	out := []string{"  " + dimStyle.Render(label)}
	lines := wrap(text, max(m.width-4, 10))
	if avail := max(rows-1, 1); len(lines) > avail {
		lines = append(lines[:avail-1], dimStyle.Render(fmt.Sprintf("… %d more lines (enter shows all)", len(lines)-avail+1)))
	}
	for _, l := range lines {
		out = append(out, "    "+l)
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

// hardware sums up where the model runs and the RAM llama-server uses:
// "  GPU 35/35 layers  RAM 2.61 GB". CPU-only is a warning: it is slow.
// hardware shows where llama-server runs the model and its memory, followed
// by two spaces, or "" for an engine without llama-server.
func hardware(st Status) string {
	var out string
	switch {
	case st.TotalLayers == 0 && st.Ready && st.Memory > 0:
		out += dimStyle.Render("GPU use not reported") + "  "
	case st.TotalLayers == 0:
	case st.GPULayers == 0:
		out += warnStyle.Render("CPU only") + "  "
	case st.GPULayers < st.TotalLayers:
		out += warnStyle.Render(fmt.Sprintf("GPU %d/%d layers", st.GPULayers, st.TotalLayers)) + "  "
	default:
		out += okStyle.Render(fmt.Sprintf("GPU %d/%d layers", st.GPULayers, st.TotalLayers)) + "  "
	}
	if st.Memory > 0 {
		out += dimStyle.Render("RAM "+humanSize(int64(st.Memory))) + "  "
	}
	return out
}

// unlimited is a row count that no text reaches.
const unlimited = 1 << 30

// detailLines is the full view's top line and its scrollable lines, and how
// many of them fit; nil lines when the request is no longer in the list.
func (m model) detailLines() (top string, lines []string, rows int) {
	events := m.opt.State.Events()
	i := selectedIndex(events, m.detailID)
	if i < 0 {
		return "", nil, 0
	}
	e := events[i]
	d := e.Duration
	if e.Running {
		d = time.Since(e.Start)
	}
	top = cut(m.header()+"  "+boldStyle.Render("Request "+e.ID)+dimStyle.Render(fmt.Sprintf("  %s  %s  %d ms  ", e.Mode, e.Start.Format("15:04:05"), d.Milliseconds()))+eventSummary(e), m.width)
	lines = m.eventDiff(e, unlimited)[1:] // the heading is in top
	var wrapped []string
	for _, l := range lines {
		wrapped = append(wrapped, cut(l, m.width))
	}
	rows = len(wrapped)
	if m.height > 0 {
		rows = max(m.height-3, 1) // top, a blank line, the key bar
	}
	return top, wrapped, rows
}

// detailView shows one request in full, scrolled by detailScroll.
func (m model) detailView() string {
	top, lines, rows := m.detailLines()
	if lines == nil {
		return top
	}
	scroll := min(m.detailScroll, max(len(lines)-rows, 0))
	shown := lines[scroll:min(scroll+rows, len(lines))]
	out := append([]string{top, ""}, shown...)
	if more := len(lines) - scroll - len(shown); more > 0 && len(shown) > 0 {
		out[len(out)-1] = "  " + dimStyle.Render(fmt.Sprintf("… %d more lines (↓)", more+1))
	}
	if m.height > 0 {
		for len(out) < m.height-1 {
			out = append(out, "")
		}
	}
	return strings.Join(append(out, keyBar(m.width, "↑↓", "scroll", "pgup pgdn", "page", "esc", "back")), "\n")
}
