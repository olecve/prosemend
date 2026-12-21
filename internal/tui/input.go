package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
)

// The try-it box: a text area on the dashboard for the text to fix or polish.

// Tests replace the system clipboard.
var (
	readClipboard  = clipboard.ReadAll
	writeClipboard = clipboard.WriteAll
)

// copiedMsg is the result of copying text to the clipboard.
type copiedMsg struct {
	note string  // what to say when it worked, for a copy from the text box
	from copyRef // what was copied, for a copy of a request's text
	err  error
}

// copyRef names a text of a request: its result, its original or the
// answer that fix did not use.
type copyRef struct{ id, what string }

// pasteFailedMsg says that the clipboard could not be read. A paste that
// works arrives as a tea.PasteMsg, like a paste from the terminal.
type pasteFailedMsg struct{ err error }

func copyText(s, note string) tea.Cmd {
	return func() tea.Msg { return copiedMsg{note: note, err: writeClipboard(s)} }
}

// copyRequestText copies a text of a request; its label then says so.
func copyRequestText(s string, from copyRef) tea.Cmd {
	return func() tea.Msg { return copiedMsg{from: from, err: writeClipboard(s)} }
}

// copyResult copies the result of the request with id as the model wrote it,
// without the line breaks that the window's width adds on the screen.
func (m model) copyResult(id string) (tea.Model, tea.Cmd) {
	events := m.opt.State.Events()
	i := selectedIndex(events, id)
	if i < 0 {
		return m, nil
	}
	switch e := events[i]; {
	case e.Output == "":
		m.setNote(warnStyle, "no result to copy")
		return m, nil
	case e.Rejected:
		return m, copyRequestText(e.Output, copyRef{e.ID, "original"})
	default:
		return m, copyRequestText(e.Output, copyRef{e.ID, "result"})
	}
}

// copyAnswer copies the answer that fix did not use.
func (m model) copyAnswer(id string) (tea.Model, tea.Cmd) {
	events := m.opt.State.Events()
	if i := selectedIndex(events, id); i >= 0 && events[i].Rejected {
		return m, copyRequestText(events[i].RejectedAnswer, copyRef{events[i].ID, "answer"})
	}
	return m, nil
}

// reuse opens the box with the original text of the request with id, to send
// it again in another mode or with changes.
func (m *model) reuse(id string) {
	events := m.opt.State.Events()
	if i := selectedIndex(events, id); i >= 0 {
		m.detailID = ""
		m.openInput(events[i].Mode, events[i].Input)
	}
}

func pasteText() tea.Msg {
	s, err := readClipboard()
	if err != nil {
		return pasteFailedMsg{err}
	}
	return tea.PasteMsg{Content: s}
}

func newInput() textarea.Model {
	t := textarea.New()
	t.Prompt = "┃ "
	t.ShowLineNumbers = false
	t.CharLimit = 0 // enter says when a text is too long, and keeps it
	t.MaxWidth = 0
	t.DynamicHeight = true
	// Without this, MaxHeight limits the text and not only the box.
	t.MaxContentHeight = unlimited

	k := &t.KeyMap
	// As in chat apps: enter sends (in inputKey), shift+enter starts a new line.
	// Terminals that send shift+enter as a plain enter have ctrl+j.
	k.InsertNewline.SetKeys("shift+enter", "ctrl+j", "alt+enter")
	k.LineStart.SetKeys("home")
	k.SelectAll.SetKeys("ctrl+a", "super+a")
	// inputKey copies and pastes itself: the text area would turn each
	// Windows line break (\r\n) into two.
	k.CopySelection.SetEnabled(false)
	k.Paste.SetEnabled(false)

	// Only the theme's own colors: the defaults put a fixed background
	// behind the cursor's line and the selection.
	plain := textarea.StyleState{
		Prompt:    cursorStyle,
		Selection: lipgloss.NewStyle().Reverse(true),
	}
	t.SetStyles(textarea.Styles{
		Focused: plain,
		Blurred: plain,
		Cursor:  textarea.CursorStyle{Color: lipgloss.Color("4")},
	})
	t.Focus() // the cursor does not blink, so there is no command to run
	return t
}

// openInput opens the box with text in it and the cursor at its end.
func (m *model) openInput(mode engine.Mode, text string) {
	m.inputMode, m.input, m.clipNote = mode, newInput(), ""
	m.inputModes = m.modes() // once: it reads the prompts' folder
	m.sizeInput()
	if text != "" {
		m.pasteInput(text)
	}
	m.inputStart = m.input.Value() // tabs have become spaces
}

func (m *model) closeInput() {
	m.inputMode, m.input, m.clipNote = "", textarea.Model{}, ""
}

// modes are the built-in modes and the user's own ones.
func (m model) modes() []engine.Mode {
	if m.opt.Prompts == nil {
		return engine.BuiltinModes
	}
	return m.opt.Prompts.Modes()
}

// nextMode is the mode step places after mode in modes, around the end.
func nextMode(modes []engine.Mode, mode engine.Mode, step int) engine.Mode {
	i := max(slices.Index(modes, mode), 0)
	return modes[(i+step+len(modes))%len(modes)]
}

// modeTabs shows the modes on one line of at most width cells, with the
// current one in brackets. When they do not fit, the first ones are left out
// until the current one is in view.
func modeTabs(modes []engine.Mode, current engine.Mode, width int) string {
	at := max(slices.Index(modes, current), 0)
	for start := 0; ; start++ {
		var tabs []string
		used := 0
		for i, mode := range modes[start:] {
			st, name := dimStyle, string(mode)
			if start+i == at {
				st, name = cursorStyle, "["+name+"]"
			}
			if start+i <= at {
				used += len(name) + 2
			}
			tabs = append(tabs, st.Render(name))
		}
		if width <= 0 || used <= width || start == at {
			return cut(strings.Join(tabs, "  "), width)
		}
	}
}

// sizeInput fits the box to the window: it grows with the text, to at most a
// third of the window.
func (m *model) sizeInput() {
	width := m.paneWidth()
	m.input.MaxHeight = max(m.height-18, 3) // the rest of the workspace
	m.input.MinHeight = min(3, m.input.MaxHeight)
	m.input.SetWidth(width)
	// Update sets the height again from the text and the new width.
	m.input, _ = m.input.Update(nil)
}

// pasteInput puts a pasted text at the cursor, in place of the selection.
func (m *model) pasteInput(s string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	m.clipNote = ""
	m.input, _ = m.input.Update(tea.PasteMsg{Content: s})
}

func (m model) inputKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "tab":
		m.inputMode = nextMode(m.inputModes, m.inputMode, 1)
		return m, nil
	case "shift+tab":
		m.inputMode = nextMode(m.inputModes, m.inputMode, -1)
		return m, nil
	case "esc":
		// Keep what was typed. A text that was only opened and closed is not
		// a draft, and must not replace one.
		if text := m.input.Value(); text != m.inputStart {
			m.draft = text
		}
		m.closeInput()
		return m, nil
	case "enter", "ctrl+enter", "super+enter":
		text := m.input.Value()
		// The server would refuse it before it shows up in History, and the
		// box would close without a word: keep the text and say why.
		if len(text) > server.MaxText {
			m.setNote(errStyle, fmt.Sprintf("the text is larger than %d KB; send a part of it", server.MaxText>>10))
			return m, nil
		}
		if strings.TrimSpace(text) != "" {
			m.opt.Backend.Try(m.inputMode, text)
			m.follow, m.lastMode = true, m.inputMode
			if m.inputStart == m.draft {
				m.draft = ""
			}
		}
		m.closeInput()
		return m, nil
	case "ctrl+c", "ctrl+shift+c", "super+c": // ctrl+c without a selection quits, in Update
		if m.input.HasSelection() {
			return m, copyText(m.input.SelectedText(), "copied")
		}
		return m, nil
	case "ctrl+x", "super+x":
		if !m.input.HasSelection() {
			return m, nil
		}
		text := m.input.SelectedText()
		m.input.DeleteSelection()
		m.input, _ = m.input.Update(nil)
		return m, copyText(text, "cut")
	case "ctrl+v", "super+v":
		return m, pasteText
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// inputView is the box with a title line above and the keys below.
// composer is the text box in the workspace: the modes, what the chosen
// one does, and the text, in at most rows lines: a short screen keeps the
// text and the modes.
func (m model) composer(rows int) []string {
	note := m.noteText()
	if n := m.input.LineCount(); note == "" && n > 1 {
		note = dimStyle.Render(fmt.Sprintf("line %d of %d", m.input.Line()+1, n))
	}
	out := []string{cut(boldStyle.Render("New text")+"    "+note, m.width), ""}
	tabs := modeTabs(m.inputModes, m.inputMode, m.width)
	if m.tabHintFits() {
		tabs += "   " + boldStyle.Render("tab") + dimStyle.Render(" →")
	}
	out = append(out, tabs)
	if hint := modeHints[m.inputMode]; hint != "" {
		out = append(out, cut(dimStyle.Render(hint), m.width))
	}
	out = append(out, "")
	box := strings.Split(m.input.View(), "\n")
	if len(out)+len(box) > rows {
		out = []string{modeTabs(m.inputModes, m.inputMode, m.width)}
	}
	return append(out, box...)
}

// tabHintFits says whether "tab →" fits after all the mode tabs, next to
// what tab changes; otherwise it is with the other keys.
func (m model) tabHintFits() bool {
	tabs := modeTabs(m.inputModes, m.inputMode, 0)
	return m.width <= 0 || ansi.StringWidth(tabs)+8 <= m.width
}

// modeHints say what each built-in mode does, under the mode tabs.
var modeHints = map[engine.Mode]string{
	engine.ModeFix:      "Fix spelling, grammar and missing articles. Keeps your words.",
	engine.ModeNatural:  "Fix the mistakes and make it sound like everyday English.",
	engine.ModePolish:   "Improve the wording and the flow.",
	engine.ModeShorten:  "Say the same in fewer words.",
	engine.ModeSimplify: "Use plain words and short sentences.",
	engine.ModeFormal:   "A polite, professional tone for work email.",
	engine.ModeFriendly: "A warm, casual tone, as in a chat with a colleague.",
}

// composerKeys are the keys of the text box.
func (m model) composerKeys() string {
	newLine := "ctrl+j"
	if m.shiftEnter {
		newLine = "shift+enter"
	}
	keys := []string{"enter", "send", "tab", "mode", newLine, "new line"}
	if m.tabHintFits() { // it is next to the modes
		keys = []string{"enter", "send", newLine, "new line"}
	}
	if m.input.HasSelection() {
		keys = append(keys, "ctrl+c", "copy", "ctrl+x", "cut")
	} else {
		keys = append(keys, "ctrl+v", "paste")
	}
	return keyBar(m.width, append(keys, "esc", "back")...)
}
