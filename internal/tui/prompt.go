package tui

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	tea "charm.land/bubbletea/v2"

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
		m.promptMode = ""
	case "tab", "left", "right", "h", "l":
		m.promptMode = otherMode(m.promptMode)
		m.promptScroll = 0
	case "up", "k":
		m.promptScroll = max(m.promptScroll-1, 0)
	case "down", "j":
		m.promptScroll++ // the view clamps it
	case "e":
		path, err := p.Create(m.promptMode)
		if err != nil {
			m.opt.State.Errorf("cannot create the prompt file: %v", err)
			return m, nil
		}
		mode := m.promptMode
		if m.editCmd == nil {
			m.editCmd = editorCommand
		}
		return m, tea.ExecProcess(m.editCmd(path), func(err error) tea.Msg { return editedMsg{mode, err} })
	case "r":
		if _, custom := p.Active(m.promptMode); custom {
			if err := p.Reset(m.promptMode); err != nil {
				m.opt.State.Errorf("cannot reset the %s prompt: %v", m.promptMode, err)
			} else {
				m.opt.State.Logf("%s prompt reset to the built-in one; the edited one is in %s.bak", m.promptMode, p.Path(m.promptMode))
			}
		}
	}
	return m, nil
}

func otherMode(mode engine.Mode) engine.Mode {
	if mode == engine.ModePolish {
		return engine.ModeFix
	}
	return engine.ModePolish
}

func (m model) promptView() string {
	w := m.width
	p := *m.opt.Prompts
	text, custom := p.Active(m.promptMode)

	tabs := ""
	for _, mode := range []engine.Mode{engine.ModeFix, engine.ModePolish} {
		if mode == m.promptMode {
			tabs += cursorStyle.Render("["+string(mode)+"]") + " "
		} else {
			tabs += dimStyle.Render(" "+string(mode)+" ") + " "
		}
	}
	source := dimStyle.Render("built-in; e saves it to ") + addrStyle.Render(p.Path(m.promptMode)) + dimStyle.Render(" and edits it")
	if custom {
		source = okStyle.Render("edited: ") + addrStyle.Render(p.Path(m.promptMode))
	}
	top := []string{
		cut(m.header()+"  "+boldStyle.Render("Prompt")+"  "+tabs, w),
		cut(source, w),
		cut(dimStyle.Render("Sent as the system prompt, then built-in examples, then your text in <text> tags. Edits apply to the next request."), w),
		"",
	}
	if m.promptMode == engine.ModePolish {
		top = append(top[:3], cut(dimStyle.Render("style.md, if present, is added after it."), w), "")
	}
	keys := []string{"tab", "fix/polish", "↑↓", "scroll", "e", "edit"}
	if custom {
		keys = append(keys, "r", "reset to built-in")
	}
	bottom := keyBar(w, append(keys, "esc", "back")...)

	lines := wrap(text, max(w-2, 10))
	rows := len(lines)
	if m.height > 0 {
		rows = max(m.height-len(top)-2, 1)
	}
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
