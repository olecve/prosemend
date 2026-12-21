// Package tui is prosemend's terminal UI: a model picker, then a
// dashboard with the engine's status, recent corrections and their diffs.
package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	dl "github.com/olecve/prosemend/internal/download"
	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
)

// Options configure the UI.
type Options struct {
	// Context ends the UI when it is done, like a terminal that closed.
	Context context.Context
	Backend Backend
	State   *State
	Version string
	// Start, if set, starts this engine right away and opens the
	// dashboard instead of the picker.
	Start *Choice
	// Download, if set, lets the picker download Catalog models into the
	// backend's models folder.
	Download DownloadFunc
	// Prompts, if set, lets the dashboard show and edit the system prompts.
	Prompts *engine.PromptFiles
}

// DownloadFunc downloads rawURL into the models folder as fileName and
// returns the file's path. It reports progress; total is -1 when unknown.
// Cancelling ctx stops it, and a later call with the same arguments resumes.
type DownloadFunc func(ctx context.Context, rawURL, fileName string, progress func(done, total int64)) (string, error)

// Run shows the terminal UI until the user quits.
func Run(opt Options) error {
	var opts []tea.ProgramOption
	if opt.Context != nil {
		opts = append(opts, tea.WithContext(opt.Context))
	}
	_, err := tea.NewProgram(newModel(opt), opts...).Run()
	if opt.Context != nil && opt.Context.Err() != nil {
		return nil // ended on purpose
	}
	return err
}

type screen int

const (
	screenPicker screen = iota
	screenDashboard
)

// item is one row of the model picker: a model file, a catalog model to
// download (cat set), the paste-a-link row (link set), or the fake engine.
type item struct {
	choice  Choice
	size    int64
	cat     *CatalogModel
	partial bool // cat: a stopped download can resume
	link    bool
}

// download is the running download.
type download struct {
	name        string
	done, total int64
	speed       speedMeter
	status      string // what the download is doing, like resuming after a drop
	cancel      context.CancelFunc
	events      chan tea.Msg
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
	dl        *download
	started   bool // an engine was started, so the dashboard has something to show
	linking   bool // the paste-a-link box is open
	linkText  []rune
	note      string // the last download's outcome
	noteErr   bool

	// dashboard
	selectedID string        // the selected event's ID; IDs stay put when old events are dropped
	follow     bool          // keep the newest event selected
	inputMode  engine.Mode   // the try-it box is open while this is set
	inputModes []engine.Mode // what tab goes through in the box
	input      textarea.Model
	shiftEnter bool                    // the terminal tells shift+enter from enter
	draft      string                  // the text of a box closed with esc, for the next one
	inputStart string                  // the text the box opened with
	lastMode   engine.Mode             // what was sent last; a paste on the dashboard opens the box with it
	explains   map[string]*explanation // by request ID; only in memory, like the texts
	help       bool                    // the help screen is open
	clipNote   string                  // a note on the last key, like "no text to paste", until the next key
	noteStyle  lipgloss.Style          // its color
	copied     copyRef                 // the request text copied last, until the next key
	style      *style                  // a style chosen for a result, not sent yet
	run        *styleRun               // a style that was sent, while its steps run

	// full view of one request, open while detailID is set
	detailID     string
	detailScroll int

	// prompt screen, open while promptMode is set
	promptMode   engine.Mode
	promptScroll int
	promptNote   string                      // the last edit or reset result, shown on the prompt screen
	editCmd      func(path string) *exec.Cmd // tests replace the editor
}

type tickMsg time.Time

// startedMsg is the result of a Start run from the picker. Start can take
// seconds (it stops the running llama-server), so it runs as a command.
type startedMsg struct{ err error }

// Download events, sent from the download's goroutine through its channel.
type (
	dlProgressMsg struct{ done, total int64 }
	dlStatusMsg   struct{ text string }
	dlDoneMsg     struct {
		path     string
		err      error
		canceled bool
	}
)

func waitDownload(ch chan tea.Msg) tea.Cmd {
	return func() tea.Msg { return <-ch }
}

const tickEvery = 250 * time.Millisecond

func tick() tea.Cmd {
	return tea.Tick(tickEvery, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func newModel(opt Options) model {
	m := model{opt: opt, follow: true, lastMode: engine.ModeFix, explains: map[string]*explanation{}}
	m.rescan("")
	if last, ok := opt.Backend.Last(); ok {
		for i, it := range m.items {
			if it.isChoice(last) {
				m.cursor = i
			}
		}
	}
	if opt.Start != nil {
		if err := opt.Backend.Start(*opt.Start); err != nil {
			m.pickerErr = err.Error()
		} else {
			m.screen, m.started = screenDashboard, true
		}
	}
	return m
}

// rescan rebuilds the picker rows: the model files, the catalog models not
// downloaded yet, and the fake engine. With selectPath set, the cursor moves
// to that model.
func (m *model) rescan(selectPath string) {
	m.items = m.items[:0]
	dir := m.opt.Backend.ModelsDir()
	for _, f := range m.opt.Backend.Models() {
		if f.Path == selectPath {
			m.cursor = len(m.items)
		}
		m.items = append(m.items, item{choice: Choice{Model: f.Path}, size: f.Size})
	}
	if m.opt.Download != nil {
		for i := range Catalog {
			c := &Catalog[i]
			if _, err := os.Stat(filepath.Join(dir, c.File)); err == nil {
				continue
			}
			// The downloader resumes only with the .part file's record.
			_, errPart := os.Stat(filepath.Join(dir, c.File+".part"))
			_, errMeta := os.Stat(filepath.Join(dir, c.File+".part.json"))
			m.items = append(m.items, item{cat: c, size: c.Size, partial: errPart == nil && errMeta == nil})
		}
		m.items = append(m.items, item{link: true})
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
		if m.inputMode != "" {
			m.sizeInput()
		}
	case tickMsg:
		m.syncSelection()
		m = m.advance()
		return m, tick()
	case startedMsg:
		m.starting = false
		if msg.err != nil {
			m.pickerErr = msg.err.Error()
			return m, nil
		}
		m.pickerErr = ""
		m.screen, m.started = screenDashboard, true
	case dlProgressMsg:
		if m.dl != nil {
			m.dl.done, m.dl.total = msg.done, msg.total
			m.dl.speed.add(time.Now(), msg.done)
			return m, waitDownload(m.dl.events)
		}
	case dlStatusMsg:
		if m.dl != nil {
			m.dl.status = msg.text
			return m, waitDownload(m.dl.events)
		}
	case dlDoneMsg:
		m.dl = nil
		switch {
		case msg.canceled:
			m.note, m.noteErr = "Download stopped; choose it again to resume.", false
			m.rescan("")
		case msg.err != nil:
			m.note, m.noteErr = "Download failed: "+msg.err.Error(), true
			m.opt.State.Errorf("download failed: %v", msg.err)
			m.rescan("")
		default:
			m.note, m.noteErr = "Saved "+msg.path+". Press Enter to start it.", false
			m.opt.State.Logf("downloaded %s", filepath.Base(msg.path))
			m.rescan(msg.path)
		}
	case editedMsg:
		switch _, custom := m.opt.Prompts.Active(msg.mode); {
		case msg.err != nil:
			m.promptNote = errStyle.Render(fmt.Sprintf("editor: %v (set EDITOR to choose another one)", msg.err))
			m.opt.State.Errorf("editor: %v (set EDITOR to choose another one)", msg.err)
		case custom:
			m.promptNote = okStyle.Render("saved; the next request uses it")
			m.opt.State.Logf("%s prompt saved; the next request uses it", msg.mode)
		case !msg.mode.Builtin():
			m.promptMode = engine.ModeFix
			m.promptNote = warnStyle.Render("the file is empty, so there is no " + string(msg.mode) + " mode")
		default:
			m.promptNote = warnStyle.Render("the file is empty; the built-in prompt applies")
			m.opt.State.Logf("%s prompt file is empty; the built-in prompt applies", msg.mode)
		}
	case tea.PasteMsg:
		if m.linking {
			m.linkText = append(m.linkText, []rune(msg.Content)...)
		}
		switch {
		case m.inputMode != "":
			m.pasteInput(msg.Content)
		case m.screen != screenDashboard || m.help || m.promptMode != "":
		case strings.TrimSpace(msg.Content) == "":
			m.setNote(warnStyle, "no text to paste")
		default:
			m.detailID = ""
			m.openInput(m.lastMode, msg.Content)
		}
	case tea.KeyboardEnhancementsMsg:
		m.shiftEnter = msg.SupportsKeyDisambiguation()
	case copiedMsg:
		switch {
		case msg.err != nil:
			m.setNote(errStyle, "cannot copy: "+msg.err.Error())
		case msg.from.id != "":
			m.copied = msg.from // its label says so
		default:
			m.setNote(okStyle, msg.note)
		}
	case explainedMsg:
		m.explains[msg.id] = &explanation{text: msg.text, err: msg.err}
		if msg.err != nil {
			m.opt.State.Errorf("%s explain failed: %v", msg.id, msg.err)
		} else {
			m.opt.State.RequestLogf("%s explained: %s", msg.id, seconds(msg.took))
		}
	case pasteFailedMsg:
		m.setNote(errStyle, "cannot paste: "+msg.err.Error())
	case tea.KeyPressMsg:
		m.clipNote, m.copied = "", copyRef{}
		copying := m.inputMode != "" && m.input.HasSelection()
		if msg.String() == "ctrl+c" && !copying {
			return m, tea.Quit
		}
		if m.inputMode != "" {
			return m.inputKey(msg)
		}
		if m.linking {
			return m.linkKey(msg)
		}
		if m.screen == screenPicker {
			return m.pickerKey(msg)
		}
		if m.help {
			if msg.String() == "q" {
				return m, tea.Quit
			}
			m.help = false
			return m, nil
		}
		if m.promptMode != "" {
			return m.promptKey(msg)
		}
		if m.detailID != "" {
			return m.detailKey(msg)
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
	case "esc", "x":
		if m.dl != nil {
			m.dl.cancel() // the download ends with a canceled dlDoneMsg
			return m, nil
		}
		if msg.String() == "esc" {
			if m.started { // opened from the dashboard: go back to it
				m.screen = screenDashboard
				return m, nil
			}
			return m, tea.Quit
		}
	case "q":
		return m, tea.Quit
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, len(m.items)-1)
	case "r":
		m.rescan("")
	case "enter":
		if m.starting {
			return m, nil
		}
		it := m.items[m.cursor]
		if it.cat != nil || it.link {
			if m.dl != nil {
				m.note, m.noteErr = "One download at a time: wait, or press x to stop it.", true
				return m, nil
			}
			if it.link {
				m.linking, m.linkText, m.note = true, nil, ""
				return m, nil
			}
			return m.startDownload(it.cat.URL, it.cat.File, it.cat.Name)
		}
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
	case "x":
		if m.dl != nil {
			m.dl.cancel() // the download ends with a canceled dlDoneMsg
		}
	case "m":
		m.rescan("")
		m.screen = screenPicker
		// On the running or failed model, so that enter restarts it.
		for i, it := range m.items {
			if it.isChoice(m.opt.State.Status().Choice) {
				m.cursor = i
			}
		}
	case "?":
		m.help = true
	case "esc":
		if m.style == nil && m.run != nil {
			// The request already sent still finishes, in History.
			m.run = nil
			m.setNote(warnStyle, "stopped the style")
		}
		m.style = nil
	case "enter":
		// A style chosen for another request stays chosen there, unsent.
		if m.style != nil && m.style.id == m.selectedID {
			return m.sendStyle(), nil
		}
		if sel >= 0 {
			m.detailID, m.detailScroll = events[sel].ID, 0
		}
	case "c":
		return m.copyResult(m.selectedID)
	case "a":
		return m.copyAnswer(m.selectedID)
	case "w":
		return m.explain(m.selectedID)
	case "s", "g", "t":
		return m.chooseStyle(m.selectedID, msg.String()), nil
	case "e":
		m.reuse(m.selectedID)
	case "ctrl+v", "super+v":
		return m, pasteText
	case "f":
		m.openInput(engine.ModeFix, m.draft)
	case "p":
		m.openInput(engine.ModePolish, m.draft)
	case "v":
		if m.opt.Prompts != nil {
			m.promptMode, m.promptScroll, m.promptNote = engine.ModeFix, 0, ""
		}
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

// detailKey scrolls the full view of a request.
func (m model) detailKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	_, lines, rows := m.detailLines()
	end := max(len(lines)-rows, 0)
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "c":
		return m.copyResult(m.detailID)
	case "a":
		return m.copyAnswer(m.detailID)
	case "w":
		return m.explain(m.detailID)
	case "s", "g", "t":
		return m.chooseStyle(m.detailID, msg.String()), nil
	case "e":
		m.reuse(m.detailID)
		return m, nil
	case "ctrl+v", "super+v":
		return m, pasteText
	case "esc", "enter":
		m.detailID = ""
	case "up", "k":
		m.detailScroll = max(m.detailScroll-1, 0)
	case "down", "j":
		m.detailScroll = min(m.detailScroll+1, end)
	case "pgup", "b":
		m.detailScroll = max(m.detailScroll-rows, 0)
	case "pgdown", "space", " ":
		m.detailScroll = min(m.detailScroll+rows, end)
	case "home":
		m.detailScroll = 0
	case "end", "G":
		m.detailScroll = end
	}
	if lines == nil { // the request was dropped from the list
		m.detailID = ""
	}
	return m, nil
}

// linkKey handles the paste-a-link box. Enter downloads the link; the file
// name comes from the server.
func (m model) linkKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.linking, m.linkText = false, nil
	case "enter":
		text := strings.TrimSpace(string(m.linkText))
		m.linking, m.linkText = false, nil
		if text == "" {
			return m, nil
		}
		u, err := dl.Normalize(text)
		if err != nil {
			// Keep the box open with the link, so it can be corrected.
			m.linking, m.linkText = true, []rune(text)
			m.note, m.noteErr = err.Error(), true
			return m, nil
		}
		return m.startDownload(u, "", path.Base(u))
	case "backspace":
		if len(m.linkText) > 0 {
			m.linkText = m.linkText[:len(m.linkText)-1]
		}
	case "ctrl+u":
		m.linkText = nil
	default:
		if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			m.linkText = append(m.linkText, []rune(msg.Text)...)
		}
	}
	return m, nil
}

// startDownload downloads rawURL in the background, as fileName (or the
// server's name when empty). Progress, status and the result come back
// through the download's channel. total is -1 until the server says.
func (m model) startDownload(rawURL, fileName, name string) (tea.Model, tea.Cmd) {
	ctx, cancel := context.WithCancel(context.Background())
	events := make(chan tea.Msg, 16)
	m.dl = &download{name: name, total: -1, cancel: cancel, events: events}
	m.note = ""
	ctx = dl.WithStatus(ctx, func(s string) { events <- dlStatusMsg{s} })
	fetch := m.opt.Download
	go func() {
		path, err := fetch(ctx, rawURL, fileName, func(done, total int64) {
			select {
			case events <- dlProgressMsg{done, total}:
			default: // the UI is behind; the next update carries the new numbers
			}
		})
		canceled := ctx.Err() != nil && err != nil
		if canceled {
			err = fmt.Errorf("stopped")
		}
		events <- dlDoneMsg{path, err, canceled}
	}()
	return m, waitDownload(events)
}

// isChoice reports whether the row starts c.
func (it item) isChoice(c Choice) bool {
	return it.cat == nil && !it.link && it.choice == c
}

func (it item) label() string {
	if it.link {
		return "Paste a link…"
	}
	if it.cat != nil {
		return it.cat.Name
	}
	if it.choice.Fake {
		return "Fake engine (no model, for testing)"
	}
	return filepath.Base(it.choice.Model)
}

// setNote sets the note on the last key, in the color of st: okStyle,
// warnStyle or errStyle.
func (m *model) setNote(st lipgloss.Style, text string) {
	m.clipNote, m.noteStyle = text, st
}

// noteText is the note on the last key, in its color, or "".
func (m model) noteText() string {
	if m.clipNote == "" {
		return ""
	}
	return m.noteStyle.Render(m.clipNote)
}
