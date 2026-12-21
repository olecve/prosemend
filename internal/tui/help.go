package tui

import (
	"fmt"
	"strings"
)

// helpKeys are the dashboard's keys, for the help screen. An empty pair is a
// blank line.
var helpKeys = [][2]string{
	{"f  p", "write a text to fix or to polish; tab changes the mode"},
	{"ctrl+v", "paste a text into the box, in the mode you used last"},
	{"↑↓", "select a request"},
	{"enter", "open the selected request in full"},
	{"c", "copy the result"},
	{"a", "copy the answer that fix did not use"},
	{"w", "why: the model explains each change, to learn from your mistakes"},
	{"s", "style: shorter; press again to drop it"},
	{"g  t", "style: friendlier or more formal"},
	{"", "enter applies the chosen style, esc drops it or stops it"},
	{"e", "put the original text back in the box, to send it again"},
	{"x", "stop a download"},
	{},
	{"m", "models: start, restart or download"},
	{"v", "prompts: see and edit what each mode asks for"},
	{"q", "quit"},
}

func (m model) helpView() string {
	out := []string{cut(m.header()+"  "+boldStyle.Render("Help"), m.width), ""}
	for _, k := range helpKeys {
		out = append(out, cut("  "+boldStyle.Render(fmt.Sprintf("%-6s", k[0]))+"  "+k[1], m.width))
	}
	out = append(out, "",
		cut("  From other programs: "+addrStyle.Render("POST "+m.opt.Backend.Addr()+"/fix"), m.width),
		cut(dimStyle.Render("  or /polish, /shorten and the other modes"), m.width))
	if m.height > 0 {
		// Cut to the height, so the key bar stays in view.
		out = out[:min(len(out), max(m.height-1, 0))]
		for len(out) < m.height-1 {
			out = append(out, "")
		}
	}
	return strings.Join(append(out, keyBar(m.width, "esc", "back")), "\n")
}
