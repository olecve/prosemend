package tui

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/olecve/prosemend/internal/engine"
)

// The prompt screen shows the system prompt each mode sends to the model,
// and opens it in a text editor. An edited prompt lives in a file
// (engine.PromptFiles) that the server reads on every request.

// editedMsg is sent when the editor exits.
type editedMsg struct {
	mode engine.Mode
	err  error
}

// editorCommand opens path in the user's editor: $VISUAL or $EDITOR, else
// Notepad on Windows and nano elsewhere. The UI waits until it exits.
func editorCommand(path string) *exec.Cmd {
	for _, env := range []string{"VISUAL", "EDITOR"} {
		if e := strings.Fields(os.Getenv(env)); len(e) > 0 {
			return exec.Command(e[0], append(e[1:], path)...)
		}
	}
	if runtime.GOOS == "windows" {
		return exec.Command("notepad.exe", path)
	}
	return exec.Command("nano", path)
}

func (m model) promptKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := *m.opt.Prompts
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "esc", "v":
		m.promptMode, m.promptNote = "", ""
	case "tab", "right", "l", "shift+tab", "left", "h":
		step := 1
		if s := msg.String(); s == "shift+tab" || s == "left" || s == "h" {
			step = -1
		}
		m.promptMode = nextMode(p.Modes(), m.promptMode, step)
		m.promptScroll, m.promptNote = 0, ""
	case "up", "k":
		m.promptScroll = max(m.promptScroll-1, 0)
	case "down", "j":
		_, lines, rows := m.promptLayout()
		m.promptScroll = min(m.promptScroll+1, max(len(lines)-rows, 0))
	case "e":
		path, err := p.Create(m.promptMode)
		if err != nil {
			m.promptNote = errStyle.Render("cannot create the prompt file: " + err.Error())
			m.opt.State.Errorf("cannot create the prompt file: %v", err)
			return m, nil
		}
		mode := m.promptMode
		if m.editCmd == nil {
			m.editCmd = editorCommand
		}
		return m, tea.ExecProcess(m.editCmd(path), func(err error) tea.Msg { return editedMsg{mode, err} })
	case "r":
		if _, custom := p.Active(m.promptMode); custom && m.promptMode.Builtin() {
			backup, err := p.Reset(m.promptMode)
			if err != nil {
				m.promptNote = errStyle.Render("cannot reset: " + err.Error())
				m.opt.State.Errorf("cannot reset the %s prompt: %v", m.promptMode, err)
			} else {
				m.promptNote = okStyle.Render("back to the built-in prompt; your edit is in ") + addrStyle.Render(backup)
				m.opt.State.Logf("%s prompt reset to the built-in one; the edited one is in %s", m.promptMode, backup)
			}
			m.promptScroll = 0
		}
	}
	return m, nil
}

// promptLayout is the prompt screen's top lines, the prompt's wrapped lines
// and how many of them fit.
func (m model) promptLayout() (top, lines []string, rows int) {
	w := m.width
	p := *m.opt.Prompts
	text, custom := p.Active(m.promptMode)

	title := m.header() + "  " + boldStyle.Render("Prompt") + "  "
	tabsWidth := 0
	if w > 0 {
		tabsWidth = max(w-ansi.StringWidth(title), 10)
	}
	source := dimStyle.Render("built-in; e saves it to ") + addrStyle.Render(p.Path(m.promptMode)) + dimStyle.Render(" and edits it")
	if custom {
		label := "edited: "
		if !m.promptMode.Builtin() {
			label = "your own mode, and the rules every mode needs: "
		}
		source = okStyle.Render(label) + addrStyle.Render(p.Path(m.promptMode))
	}
	top = []string{
		cut(title+modeTabs(p.Modes(), m.promptMode, tabsWidth), w),
		cut(source, w),
		cut(dimStyle.Render("Sent as the system prompt, then built-in examples, then your text in <text> tags. Edits apply to the next request."), w),
		"",
	}
	if m.promptMode == engine.ModePolish {
		top = append(top[:3], cut(dimStyle.Render("style.md, if present, is added after it."), w), "")
	}
	if m.promptNote != "" {
		top = append(top[:len(top)-1], cut(m.promptNote, w), "")
	}
	lines = wrap(text, max(w-2, 10))
	rows = len(lines)
	if m.height > 0 {
		rows = max(m.height-len(top)-2, 1)
	}
	return top, lines, rows
}

func (m model) promptView() string {
	w := m.width
	_, custom := m.opt.Prompts.Active(m.promptMode)
	top, lines, rows := m.promptLayout()
	keys := []string{"tab", "mode", "↑↓", "scroll", "e", "edit"}
	if custom && m.promptMode.Builtin() {
		keys = append(keys, "r", "reset to built-in")
	}
	bottom := keyBar(w, append(keys, "esc", "back")...)

	scroll := min(m.promptScroll, max(len(lines)-rows, 0))
	shown := lines[scroll:min(scroll+rows, len(lines))]
	var out []string
	out = append(out, top...)
	for _, l := range shown {
		out = append(out, "  "+l)
	}
	if more := len(lines) - scroll - len(shown); more > 0 && len(shown) > 0 {
		out[len(out)-1] = "  " + dimStyle.Render(fmt.Sprintf("… %d more lines (↓)", more+1))
	}
	if m.height > 0 {
		for len(out) < m.height-1 {
			out = append(out, "")
		}
	}
	return strings.Join(append(out, bottom), "\n")
}
