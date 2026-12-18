package tui

import (
	"fmt"
	"sync"
	"time"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
)

// ModelFile is a .gguf file in the models folder.
type ModelFile struct {
	Path string
	Size int64
}

// Choice is the engine to start.
type Choice struct {
	// Fake starts the fake engine; Model is then ignored.
	Fake  bool
	Model string
}

// Backend is what the TUI needs from the program around it.
type Backend interface {
	// Addr is the API's address, like http://127.0.0.1:8090.
	Addr() string
	// ModelsDir is the folder Models scans.
	ModelsDir() string
	// Models lists the .gguf files in ModelsDir.
	Models() []ModelFile
	// LlamaServer returns the llama-server binary, or why there is none.
	LlamaServer() (string, error)
	// Start replaces the running engine. It returns before a model has
	// loaded; State's status says when it is ready.
	Start(Choice) error
	// Try sends text through the API, like the Quick Action does. The
	// result arrives as an Event in State.
	Try(mode engine.Mode, text string)
	// Last is the choice that loaded last time, for the picker to start on.
	Last() (Choice, bool)
	// Explain asks the engine why each change from text to corrected was
	// made. It waits for the answer.
	Explain(text, corrected string) (string, error)
}

// Status is the engine's state, for the dashboard header.
type Status struct {
	Engine string
	// Choice is what runs or failed, so the picker can mark it. Empty when
	// nothing was started.
	Choice Choice
	Ready  bool
	// Err is why the engine cannot serve, or "" while it is ready or
	// starting.
	Err string
	// Detail is shown under Err, for example llama-server's last lines.
	Detail []string
	// GPULayers of TotalLayers model layers run on the GPU. TotalLayers is
	// 0 until llama-server reports it.
	GPULayers, TotalLayers int
	// Memory is the RAM llama-server uses, 0 if unknown.
	Memory uint64
}

// LogLine is one line of the dashboard's log.
type LogLine struct {
	Time time.Time
	Text string
	Err  bool
	// Request marks a line about one request, which the request list
	// shows too.
	Request bool
}

const (
	maxEvents = 100
	maxLogs   = 200
)

// State collects what the server and the backend report, for the TUI to
// show. It is safe for concurrent use.
type State struct {
	mu     sync.Mutex
	events []server.Event
	logs   []LogLine
	nlogs  int // log lines ever added, for LogsSince
	status Status
	now    func() time.Time
}

// NewState returns an empty State.
func NewState() *State { return &State{now: time.Now} }

// AddEvent records a request: a running one as a new row, and a finished
// one in place of its running row.
func (s *State) AddEvent(e server.Event) {
	s.mu.Lock()
	replaced := false
	for i := len(s.events) - 1; i >= 0 && !e.Running; i-- {
		if s.events[i].ID == e.ID {
			s.events[i], replaced = e, true
			break
		}
	}
	if !replaced {
		s.events = append(s.events, e)
	}
	if len(s.events) > maxEvents {
		s.events = s.events[len(s.events)-maxEvents:]
	}
	s.mu.Unlock()
	switch {
	case e.Running:
	case e.Err != nil:
		s.log(true, true, "%s %s failed: %v", e.ID, e.Mode, e.Err)
	case e.Rejected:
		s.log(false, true, "%s %s: the answer %s, kept the original", e.ID, e.Mode, e.RejectReason)
	case e.Warning != "":
		s.log(false, true, "%s %s: %s, check the result: %s", e.ID, e.Mode, seconds(e.Duration), e.Warning)
	default:
		s.log(false, true, "%s %s: %s", e.ID, e.Mode, seconds(e.Duration))
	}
}

// Events returns the recorded requests, oldest first.
func (s *State) Events() []server.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]server.Event(nil), s.events...)
}

// Logf adds a log line. Never log the texts people correct.
func (s *State) Logf(format string, a ...any) { s.log(false, false, format, a...) }

// Errorf adds an error log line.
func (s *State) Errorf(format string, a ...any) { s.log(true, false, format, a...) }

// RequestLogf adds a log line about one request.
func (s *State) RequestLogf(format string, a ...any) { s.log(false, true, format, a...) }

func (s *State) log(isErr, request bool, format string, a ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = append(s.logs, LogLine{Time: s.now(), Text: fmt.Sprintf(format, a...), Err: isErr, Request: request})
	s.nlogs++
	if len(s.logs) > maxLogs {
		s.logs = s.logs[len(s.logs)-maxLogs:]
	}
}

// Logs returns the log lines, oldest first.
func (s *State) Logs() []LogLine {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]LogLine(nil), s.logs...)
}

// LogsSince returns the log lines added after the first n ever added, and
// the new n. Lines dropped to keep the log short are skipped.
func (s *State) LogsSince(n int) ([]LogLine, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	first := s.nlogs - len(s.logs) // number of the oldest kept line
	from := max(n-first, 0)
	if from > len(s.logs) {
		from = len(s.logs)
	}
	return append([]LogLine(nil), s.logs[from:]...), s.nlogs
}

// SetStatus replaces the engine status.
func (s *State) SetStatus(st Status) {
	s.mu.Lock()
	s.status = st
	s.mu.Unlock()
}

// Status returns the engine status.
func (s *State) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}
