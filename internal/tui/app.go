// Package tui is proofbridge's terminal UI: a model picker, then a
// dashboard with the engine's status, recent corrections and their diffs.
package tui

import (
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/olecve/proofbridge/internal/engine"
	"github.com/olecve/proofbridge/internal/server"
)

// Options configure the UI.
type Options struct {
	Backend Backend
	State   *State
	Version string
	// Start, if set, starts this engine right away and opens the
	// dashboard instead of the picker.
	Start *Choice
}

// Run shows the terminal UI until the user quits.
func Run(opt Options) error {
	_, err := tea.NewProgram(newModel(opt)).Run()
	return err
}

type screen int

const (
	screenPicker screen = iota
	screenDashboard
)

// item is one row of the model picker.
type item struct {
	choice Choice
	size   int64
}

type model struct {
	opt           Options
	width, height int
	screen        screen

	// picker
	items     []item
	cursor    int
	llamaErr  string // why model rows cannot start, or ""
	pickerErr string // the last Start error
	starting  bool   // a Start from the picker is running

	// dashboard
	selectedID string // the selected event's ID; IDs stay put when old events are dropped
	follow     bool   // keep the newest event selected
	inputMode  engine.Mode
	input      []rune
}

type tickMsg time.Time

// startedMsg is the result of a Start run from the picker. Start can take
// seconds (it stops the running llama-server), so it runs as a command.
type startedMsg struct{ err error }

const tickEvery = 250 * time.Millisecond

func tick() tea.Cmd {
	return tea.Tick(tickEvery, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func newModel(opt Options) model {
	m := model{opt: opt, follow: true}
	m.rescan()
	if opt.Start != nil {
		if err := opt.Backend.Start(*opt.Start); err != nil {
			m.pickerErr = err.Error()
		} else {
			m.screen = screenDashboard
		}
	}
	return m
}

func (m *model) rescan() {
	m.items = m.items[:0]
	for _, f := range m.opt.Backend.Models() {
		m.items = append(m.items, item{choice: Choice{Model: f.Path}, size: f.Size})
	}
	m.items = append(m.items, item{choice: Choice{Fake: true}})
	m.llamaErr = ""
	if _, err := m.opt.Backend.LlamaServer(); err != nil {
		m.llamaErr = err.Error()
	}
	m.cursor = min(m.cursor, len(m.items)-1)
}

func (m model) Init() tea.Cmd { return tick() }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		m.syncSelection()
		return m, tick()
	case startedMsg:
		m.starting = false
		if msg.err != nil {
			m.pickerErr = msg.err.Error()
			return m, nil
		}
		m.pickerErr = ""
		m.screen = screenDashboard
	case tea.PasteMsg:
		if m.inputMode != "" {
			m.input = append(m.input, []rune(msg.Content)...)
		}
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.inputMode != "" {
			return m.inputKey(msg)
		}
		if m.screen == screenPicker {
			return m.pickerKey(msg)
		}
		return m.dashboardKey(msg)
	}
	return m, nil
}

// syncSelection keeps the newest event selected while following. When the
// selected event was dropped from the list, the oldest one is selected.
func (m *model) syncSelection() {
	events := m.opt.State.Events()
	switch {
	case len(events) == 0:
		m.selectedID = ""
	case m.follow:
		m.selectedID = events[len(events)-1].ID
	case selectedIndex(events, m.selectedID) < 0:
		m.selectedID = events[0].ID
	}
}

// selectedIndex returns the index of the event with id, or -1.
func selectedIndex(events []server.Event, id string) int {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].ID == id {
			return i
		}
	}
	return -1
}

func (m model) pickerKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc":
		return m, tea.Quit
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, len(m.items)-1)
	case "r":
		m.rescan()
	case "enter":
		if m.starting {
			return m, nil
		}
		it := m.items[m.cursor]
		if !it.choice.Fake && m.llamaErr != "" {
			m.pickerErr = m.llamaErr
			return m, nil
		}
		m.starting = true
		b := m.opt.Backend
		return m, func() tea.Msg { return startedMsg{err: b.Start(it.choice)} }
	}
	return m, nil
}

func (m model) dashboardKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	events := m.opt.State.Events()
	n := len(events)
	sel := selectedIndex(events, m.selectedID)
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "m", "esc":
		m.rescan()
		m.screen = screenPicker
	case "f":
		m.inputMode, m.input = engine.ModeFix, nil
	case "p":
		m.inputMode, m.input = engine.ModePolish, nil
	case "up", "k":
		if n > 0 {
			m.selectedID = events[max(sel-1, 0)].ID
			m.follow = false
		}
	case "down", "j":
		if n > 0 {
			next := min(sel+1, n-1)
			m.selectedID = events[next].ID
			m.follow = next == n-1
		}
	}
	return m, nil
}

func (m model) inputKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.inputMode, m.input = "", nil
	case "enter":
		if len(m.input) > 0 {
			m.opt.Backend.Try(m.inputMode, string(m.input))
			m.follow = true
		}
		m.inputMode, m.input = "", nil
	case "backspace":
		if len(m.input) > 0 {
			m.input = m.input[:len(m.input)-1]
		}
	default:
		if msg.Text != "" {
			m.input = append(m.input, []rune(msg.Text)...)
		}
	}
	return m, nil
}

func (it item) label() string {
	if it.choice.Fake {
		return "Fake engine (no model, for testing)"
	}
	return filepath.Base(it.choice.Model)
}
