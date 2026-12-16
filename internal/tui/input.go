package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/atotto/clipboard"

	"github.com/olecve/prosemend/internal/engine"
)

// The try-it box: a text area on the dashboard for the text to fix or polish.

// Tests replace the system clipboard.
var (
	readClipboard  = clipboard.ReadAll
	writeClipboard = clipboard.WriteAll
)

// copiedMsg is the result of copying text to the clipboard.
type copiedMsg struct{ err error }

// pasteFailedMsg says that the clipboard could not be read. A paste that
// works arrives as a tea.PasteMsg, like a paste from the terminal.
type pasteFailedMsg struct{ err error }

func copyText(s string) tea.Cmd {
	return func() tea.Msg { return copiedMsg{writeClipboard(s)} }
}

// copyResult copies the result of the request with id as the model wrote it,
// without the line breaks that the window's width adds on the screen.
func (m model) copyResult(id string) (tea.Model, tea.Cmd) {
	events := m.opt.State.Events()
	i := selectedIndex(events, id)
	if i < 0 {
		return m, nil
	}
	if e := events[i]; e.Output != "" {
		return m, copyText(e.Output)
	}
	m.clipNote = warnStyle.Render("no result to copy")
	return m, nil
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
	t.CharLimit = 0 // the server refuses a text that is too long, and says so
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

func (m *model) openInput(mode engine.Mode) {
	m.inputMode, m.input, m.clipNote = mode, newInput(), ""
	m.sizeInput()
}

func (m *model) closeInput() {
	m.inputMode, m.input, m.clipNote = "", textarea.Model{}, ""
}

// sizeInput fits the box to the window: it grows with the text, to at most a
// third of the window.
func (m *model) sizeInput() {
	width := m.width
	if width <= 0 {
		width = 80
	}
	m.input.MaxHeight = max(m.height/3, 1)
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
	case "esc":
		m.closeInput()
		return m, nil
	case "enter", "ctrl+enter", "super+enter":
		if text := m.input.Value(); text != "" {
			m.opt.Backend.Try(m.inputMode, text)
			m.follow = true
		}
		m.closeInput()
		return m, nil
	case "ctrl+c", "ctrl+shift+c", "super+c": // ctrl+c without a selection quits, in Update
		if m.input.HasSelection() {
			return m, copyText(m.input.SelectedText())
		}
		return m, nil
	case "ctrl+x", "super+x":
		if !m.input.HasSelection() {
			return m, nil
		}
		text := m.input.SelectedText()
		m.input.DeleteSelection()
		m.input, _ = m.input.Update(nil)
		return m, copyText(text)
	case "ctrl+v", "super+v":
		return m, pasteText
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// inputView is the box with a title line above and the keys below.
func (m model) inputView() []string {
	title := boldStyle.Render("Text to "+string(m.inputMode)) + "  "
	if m.clipNote != "" {
		title += m.clipNote
	} else if n := m.input.LineCount(); n > 1 {
		title += dimStyle.Render(fmt.Sprintf("line %d of %d", m.input.Line()+1, n))
	}
	newLine := "ctrl+j"
	if m.shiftEnter {
		newLine = "shift+enter"
	}
	keys := []string{"enter", "send", newLine, "new line"}
	if m.input.HasSelection() {
		keys = append(keys, "ctrl+c", "copy", "ctrl+x", "cut")
	} else {
		keys = append(keys, "ctrl+v", "paste", "shift+arrows", "select", "ctrl+a", "select all")
	}
	out := []string{cut(title, m.width)}
	out = append(out, strings.Split(m.input.View(), "\n")...)
	return append(out, keyBar(m.width, append(keys, "esc", "cancel")...))
}
