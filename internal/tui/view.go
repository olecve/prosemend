package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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
	case m.help:
		content = m.helpView()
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
	st := m.opt.State.Status()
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
		if it.isChoice(st.Choice) {
			extra += "  " + statusBadge(st)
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
	all := append(append(head, list...), b...)
	if m.height > 0 && len(all) > m.height {
		// Too short for all of it: the key bar stays, in place of a line
		// of the footer.
		all = append(all[:m.height-1], all[len(all)-1])
	}
	return strings.Join(all, "\n")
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
	case it.isChoice(m.opt.State.Status().Choice):
		return "restart"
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

	// The hardware goes before the model's name, so a long name cannot push
	// it off the screen. The API's address is on the help screen.
	top := []string{cut(m.header()+"  "+statusBadge(st)+"  "+hardware(st)+engineName(st.Engine), w)}
	if m.dl != nil {
		// A download started in the picker keeps running here.
		pct := ""
		if m.dl.total > 0 {
			pct = fmt.Sprintf(" %d%%", m.dl.done*100/m.dl.total)
		}
		top = append(top, cut(warnStyle.Render("Downloading "+m.dl.name+pct)+dimStyle.Render("  (x stops it)"), w))
	}
	if st.Err != "" {
		top = append(top, cut(errStyle.Render(st.Err), w),
			cut("Press "+boldStyle.Render("m")+", then "+boldStyle.Render("enter")+" to start it again, or choose another model.", w))
		for _, l := range st.Detail {
			top = append(top, cut(dimStyle.Render("  "+l), w))
		}
	}
	top = append(top, "")

	var bottom []string
	if m.inputMode != "" {
		bottom = m.inputView()
	} else {
		// All keys are at the bottom: first the ones for the selected
		// request, or a note about the last key, then the ones for all.
		keys := []string{"f", "fix", "p", "polish", "ctrl+v", "paste"}
		sel := selectedIndex(events, m.selectedID)
		switch {
		case m.styleLine() != "":
			bottom = append(bottom, cut(m.styleLine(), w))
		case m.clipNote != "" && (sel >= 0 || len(events) > 0):
			bottom = append(bottom, cut(" "+m.clipNote, w))
		case sel >= 0 && actionKeys(events[sel]) != nil:
			bottom = append(bottom, cut(boldStyle.Render(" "+events[sel].ID)+" "+keyBar(w, actionKeys(events[sel])...), w))
		}
		switch {
		case m.style != nil: // enter sends it; the line above says so
			keys = append(keys, "↑↓", "select")
		case sel >= 0:
			keys = append(keys, "↑↓", "select", "enter", "open")
		}
		keys = append(keys, "m", "models")
		if m.opt.Prompts != nil {
			keys = append(keys, "v", "prompts")
		}
		bottom = append(bottom, keyBar(w, append(keys, "?", "help", "q", "quit")...))
	}

	// Split the rest between the request list, the diff and the log.
	rest := max(m.height-len(top)-len(bottom)-1, 9)
	listRows := min(max(len(events), 1), max(rest/4, 3))
	logRows := min(max(len(m.dashboardLogs()), 1), max(rest/6, 2)) + 2 // and a blank line and the heading
	diffRows := max(rest-listRows-logRows-2, 2)

	mid := []string{boldStyle.Render("Requests")}
	if len(events) == 0 && m.clipNote != "" && m.inputMode == "" {
		mid[0] = cut(mid[0]+"  "+m.clipNote, w) // otherwise it is above the key bar
	}
	mid = append(mid, m.eventList(events, listRows)...)
	mid = append(mid, "")
	mid = append(mid, m.diffView(events, diffRows)...)
	mid = append(mid, "", boldStyle.Render("Log"))
	mid = append(mid, m.logView(logRows-2)...)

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

// engineName is the engine's name without "llama-server (…)" around the
// model's file name.
func engineName(name string) string {
	if inner, ok := strings.CutPrefix(name, "llama-server ("); ok {
		return strings.TrimSuffix(inner, ")")
	}
	return name
}

func statusBadge(st Status) string {
	switch {
	case st.Err != "":
		return errStyle.Render("● failed")
	case st.Ready:
		return okStyle.Render("● ready")
	}
	return warnStyle.Render("● starting")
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

func (m model) eventList(events []server.Event, rows int) []string {
	if len(events) == 0 {
		return []string{dimStyle.Render("  none yet: press f to write, ctrl+v to paste, or use the Quick Action")}
	}
	// Keep the selection in view.
	sel := selectedIndex(events, m.selectedID)
	start := max(0, min(sel-rows/2, len(events)-rows))
	var out []string
	for i := start; i < len(events) && len(out) < rows; i++ {
		e := events[i]
		d := e.Duration
		if e.Running {
			d = time.Since(e.Start) // counts up with the ticks
		}
		summary := eventSummary(e)
		if p := parent(events, i); p >= 0 {
			summary = dimStyle.Render("← "+events[p].ID+"  ") + summary
		}
		line := fmt.Sprintf("%s  %-4s %-8s %7s  %s", e.Start.Format("15:04:05"), e.ID, e.Mode, seconds(d), summary)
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
	out := okStyle.Render(fmt.Sprintf("-%d +%d words", d, i))
	if d+i == 0 {
		out = dimStyle.Render("no changes")
	}
	if e.Warning != "" {
		out += warnStyle.Render("  check: " + e.Warning)
	}
	return out
}

func (m model) diffView(events []server.Event, rows int) []string {
	sel := selectedIndex(events, m.selectedID)
	if sel < 0 {
		return nil
	}
	return m.eventDiff(events, sel, rows)
}

// eventDiff shows the texts of request events[i] in at most rows lines, or
// all of them with unlimited rows. The keys for it are in the key bar.
func (m model) eventDiff(events []server.Event, i, rows int) []string {
	e := events[i]
	from, chainWarning := chainNote(events, i)
	original := "Original"
	if from != "" {
		original = "The result of " + from
	}
	label := "Result"
	switch e.Mode {
	case engine.ModeFix, engine.ModeNatural:
		label = "Fixed"
	case engine.ModePolish:
		label = "Polished"
	}
	head := boldStyle.Render(e.ID) + dimStyle.Render("  "+string(e.Mode))
	if to := corrected(e); to != "" {
		head += dimStyle.Render("  ·  ") + measures(e.Input, to)
	}
	out := []string{cut(head, m.width)}
	rows-- // the heading
	note := func(st lipgloss.Style, s string) {
		out = append(out, cut("  "+st.Render(s), m.width))
		rows--
	}
	switch {
	case e.Running:
		note(warnStyle, "The model is working on it…")
		return append(out, m.block(original, e.Input, rows)...)
	case e.Err != nil:
		note(errStyle, e.Err.Error())
		return append(out, m.block("Original (kept)", e.Input, rows)...)
	case e.Rejected:
		chunks := textdiff.Words(e.Input, e.RejectedAnswer)
		note(warnStyle, "The answer "+e.RejectReason+", which fix mode does not allow, so the original was kept.")
		return append(out, m.blocks(rows,
			withKey(m.block("Original (kept)", renderSide(chunks, textdiff.Delete), 0), "c", "copy"),
			withKey(m.block("Answer (not used)", renderSide(chunks, textdiff.Insert), 0), "a", "copy"),
			m.explainBlock(e))...)
	}
	if e.Warning != "" {
		note(warnStyle, "Check the result: "+e.Warning+".")
	}
	if chainWarning != "" {
		note(warnStyle, chainWarning)
	}
	if e.Output == e.Input {
		return append(out, m.blocks(rows, withKey(m.block("No changes", e.Input, 0), "c", "copy"), m.explainBlock(e))...)
	}
	chunks := textdiff.Words(e.Input, e.Output)
	var reasoning []string
	if e.Reasoning != "" {
		reasoning = m.block("Model's reasoning", dimStyle.Render(e.Reasoning), 0)
	}
	return append(out, m.blocks(rows,
		m.block(original, renderSide(chunks, textdiff.Delete), 0),
		withKey(m.block(label, renderSide(chunks, textdiff.Insert), 0), "c", "copy"),
		m.explainBlock(e),
		reasoning)...)
}

// measures shows the length and the tone of a change, for the heading:
// "23 → 18 words  casual ━○●━━━━ formal".
func measures(before, after string) string {
	wb, wa := textdiff.WordCount(before), textdiff.WordCount(after)
	length := fmt.Sprintf("%d words", wa)
	if wb != wa {
		length = fmt.Sprintf("%d → %d words", wb, wa)
	}
	return dimStyle.Render(length+"  ·  casual ") + toneTrack(textdiff.Tone(before), textdiff.Tone(after)) + dimStyle.Render(" formal")
}

// actionKeys are the keys for request e, as key bar pairs. The copy keys are
// next to the texts they copy (withKey).
func actionKeys(e server.Event) []string {
	switch {
	case e.Running:
		return nil
	case e.Err != nil:
		return []string{"e", "edit"}
	case corrected(e) == "" && !e.Rejected:
		return []string{"s", "shorter", "g", "friendlier", "t", "formal", "e", "edit"}
	}
	return []string{"w", "why", "s", "shorter", "g", "friendlier", "t", "formal", "e", "edit"}
}

// withKey puts a key next to a block's label: "Fixed   c  copy".
func withKey(block []string, key, what string) []string {
	block[0] += "  " + keyStyle.Render(" "+key+" ") + " " + dimStyle.Render(what)
	return block
}

// explainBlock is the model's explanation of e's changes, or nil before w.
func (m model) explainBlock(e server.Event) []string {
	x := m.explains[e.ID]
	switch {
	case x == nil:
		return nil
	case x.err != nil:
		return m.block("Why", errStyle.Render(x.err.Error())+dimStyle.Render("  (w tries again)"), 0)
	case x.text == "":
		return m.block("Why", warnStyle.Render("The model is explaining the changes…"), 0)
	}
	return m.block("Why (from the model, which can be wrong)", x.text, 0)
}

// blocks shares rows lines between labelled blocks (from block with
// unlimited rows), cutting the long ones first. A nil block is left out.
func (m model) blocks(rows int, blocks ...[]string) []string {
	blocks = slices.DeleteFunc(blocks, func(b []string) bool { return b == nil })
	sizes := make([]int, len(blocks))
	left := rows
	// Each round gives every block still growing an equal share.
	for growing := len(blocks); growing > 0 && left > 0; {
		share := max(left/growing, 1)
		growing = 0
		for i, b := range blocks {
			if add := min(len(b)-sizes[i], share, left); add > 0 {
				sizes[i] += add
				left -= add
				if sizes[i] < len(b) {
					growing++
				}
			}
		}
	}
	var out []string
	for i, b := range blocks {
		out = append(out, cutBlock(b, sizes[i])...)
	}
	return out
}

// cutBlock shortens a block to rows lines, with the last one saying how many
// lines are left out. It keeps the label and a line of text at least, and a
// block one line too long whole: the note would take that line anyway.
func cutBlock(b []string, rows int) []string {
	rows = max(rows, 3)
	if len(b) <= rows+1 {
		return b
	}
	return append(b[:rows-1:rows-1], "    "+dimStyle.Render(fmt.Sprintf("… %d more lines (enter shows all)", len(b)-rows+1)))
}

// block shows a label and a wrapped, indented text. With rows over 0, it has
// at most rows lines.
func (m model) block(label, text string, rows int) []string {
	out := []string{"  " + dimStyle.Render(label)}
	lines := wrap(text, max(m.width-4, 10))
	if avail := max(rows-1, 1); rows > 0 && len(lines) > avail {
		lines = append(lines[:avail-1], dimStyle.Render(fmt.Sprintf("… %d more lines (enter shows all)", len(lines)-avail+1)))
	}
	for _, l := range lines {
		out = append(out, "    "+l)
	}
	return out
}

// dashboardLogs are the log lines worth the room: the list of requests shows
// how each one went, unless it failed.
func (m model) dashboardLogs() []LogLine {
	return slices.DeleteFunc(m.opt.State.Logs(), func(l LogLine) bool { return l.Request && !l.Err })
}

func (m model) logView(rows int) []string {
	logs := m.dashboardLogs()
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

// hardware shows where llama-server runs the model and its memory, followed
// by two spaces, or "" for an engine without llama-server. CPU-only is a
// warning: it is slow. Some llama-server builds do not say where it runs.
func hardware(st Status) string {
	var out string
	switch {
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
	summary := eventSummary(e)
	if e.TokensPerSec > 0 {
		summary = fmt.Sprintf("%.0f tok/s  ", e.TokensPerSec) + summary
	}
	if m.clipNote != "" {
		summary = m.clipNote
	}
	top = cut(m.header()+"  "+boldStyle.Render("Request "+e.ID)+dimStyle.Render(fmt.Sprintf("  %s  %s  %s  ", e.Mode, e.Start.Format("15:04:05"), seconds(d)))+summary, m.width)
	lines = m.eventDiff(events, i, unlimited)[1:] // the heading is in top
	if e.Input != "" && corrected(e) != "" {
		lines = append([]string{"  " + measures(e.Input, corrected(e)), ""}, lines...)
	}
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
	keys := []string{"↑↓", "scroll"}
	if events := m.opt.State.Events(); selectedIndex(events, m.detailID) >= 0 {
		keys = append(keys, actionKeys(events[selectedIndex(events, m.detailID)])...)
	}
	return strings.Join(append(out, keyBar(m.width, append(keys, "esc", "back")...)), "\n")
}
