// Package server is prosemend's HTTP API: POST /<mode> (/fix, /polish
// or a user's own mode) takes a text and returns the corrected text; GET /health reports the engine.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/textdiff"
)

// MaxText is the largest text accepted, in bytes.
const MaxText = 64 << 10

// DefaultMaxFixChange is the default Server.MaxFixChange.
const DefaultMaxFixChange = 0.3

// Request is the JSON body of POST /<mode>. A body that is not JSON is
// taken as the text itself.
type Request struct {
	Text string `json:"text"`
}

// Response is the JSON answer of POST /<mode>.
type Response struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	// Changed is false when Text equals the input.
	Changed bool `json:"changed"`
	// Rejected is set when the engine's answer changed too much, or changed
	// the meaning, for fix mode; Text is then the input, unchanged. Reason
	// says why.
	Rejected bool   `json:"rejected,omitempty"`
	Reason   string `json:"reason,omitempty"`
	// Warning says what to check in a rewrite (every mode but fix), or "".
	Warning string `json:"warning,omitempty"`
	Engine  string `json:"engine"`
	Ms      int64  `json:"ms"`
}

// ExplainRequest is the JSON body of POST /explain: a text and its
// correction, as /fix or another mode returned it.
type ExplainRequest struct {
	Text      string `json:"text"`
	Corrected string `json:"corrected"`
}

// ExplainResponse is the JSON answer of POST /explain.
type ExplainResponse struct {
	// Text has a line for each change, saying why it was made.
	Text   string `json:"text"`
	Engine string `json:"engine"`
	Ms     int64  `json:"ms"`
}

// maxExplained bounds the changes one explanation covers. A small model
// cannot explain a whole rewrite well, and it would take minutes.
const maxExplained = 30

// ErrorResponse is the JSON body of every non-200 answer.
type ErrorResponse struct {
	Error string `json:"error"`
}

// Event describes one request, for the TUI. OnEvent gets it twice: with
// Running set when the request arrives, then finished, with the same ID.
type Event struct {
	ID       string
	Running  bool
	Mode     engine.Mode
	Start    time.Time
	Duration time.Duration
	Input    string
	Output   string
	Rejected bool
	// RejectedAnswer is the engine's answer when Rejected; Output is then
	// the input.
	RejectedAnswer string
	// RejectReason says why, for the dashboard: "changes a number".
	RejectReason string
	// Warning says what to check in the Output of a rewrite, or "".
	Warning string
	Ratio   float64
	Err     error
	// Reasoning is what a reasoning model thought before answering, or "".
	Reasoning string
	// Tokens and TokensPerSec are the engine's generation numbers, 0 when
	// it does not report them.
	Tokens       int
	TokensPerSec float64
}

// Server handles the API.
type Server struct {
	Engine engine.Engine
	// Style returns examples of the user's writing for polish mode. nil
	// means none.
	Style func() string
	// Prompt returns the system prompt for a mode, or "" for the built-in
	// one. A mode that has neither does not exist. nil means always the
	// built-in ones.
	Prompt func(engine.Mode) string
	// MaxFixChange is the largest textdiff.ChangeRatio a fix answer may
	// have. Above it, the answer is treated as a rewrite and the input is
	// returned unchanged. 0 means DefaultMaxFixChange.
	MaxFixChange float64
	// OnEvent, if set, is called when a correction request arrives (the
	// Event has Running set) and again when it ends.
	OnEvent func(Event)
	// Timeout bounds one correction, so a stuck engine cannot hold the
	// queue forever. 0 means DefaultTimeout.
	Timeout time.Duration

	// slot lets one correction run at a time (a local model has one GPU).
	// Unlike a mutex, waiting for it ends when the client hangs up.
	slotOnce sync.Once
	slot     chan struct{}
	seq      atomic.Int64
}

// DefaultTimeout is the default Server.Timeout.
const DefaultTimeout = 2 * time.Minute

// Handler returns the API's routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("POST /explain", s.explain)
	mux.HandleFunc("POST /{mode}", s.correct)
	return mux
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	err := s.Engine.Health(r.Context())
	body := map[string]string{"status": "ok", "engine": s.Engine.Name()}
	code := http.StatusOK
	switch {
	case errors.Is(err, engine.ErrNotReady):
		body["status"], body["error"], code = "loading", err.Error(), http.StatusServiceUnavailable
	case err != nil:
		body["status"], body["error"], code = "error", err.Error(), http.StatusServiceUnavailable
	}
	writeJSON(w, code, body)
}

func (s *Server) correct(w http.ResponseWriter, r *http.Request) {
	mode, err := engine.ParseMode(r.PathValue("mode"))
	if err == nil && !mode.Builtin() && (s.Prompt == nil || s.Prompt(mode) == "") {
		err = fmt.Errorf("unknown mode %q: no built-in mode and no prompt-%s.md", mode, mode)
	}
	if err != nil {
		writeJSON(w, http.StatusNotFound, ErrorResponse{err.Error()})
		return
	}
	text, err := readText(r)
	if err != nil {
		code := http.StatusBadRequest
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			code = http.StatusRequestEntityTooLarge
			err = fmt.Errorf("text is larger than %d KB", MaxText>>10)
		}
		writeJSON(w, code, ErrorResponse{err.Error()})
		return
	}
	if strings.TrimSpace(text) == "" {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{"text is empty"})
		return
	}
	resp, err := s.run(r.Context(), mode, text)
	switch {
	case errors.Is(err, engine.ErrNotReady):
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{err.Error()})
	case errors.Is(err, context.Canceled):
		// The client hung up; nobody reads the answer.
	case err != nil:
		writeJSON(w, http.StatusBadGateway, ErrorResponse{err.Error()})
	default:
		writeJSON(w, http.StatusOK, resp)
	}
}

func (s *Server) run(ctx context.Context, mode engine.Mode, text string) (Response, error) {
	ev := Event{ID: fmt.Sprintf("r%d", s.seq.Add(1)), Mode: mode, Start: time.Now(), Input: text, Running: true}
	if s.OnEvent != nil {
		s.OnEvent(ev)
	}
	ev.Running = false
	defer func() {
		ev.Duration = time.Since(ev.Start)
		if s.OnEvent != nil {
			s.OnEvent(ev)
		}
	}()

	ctx, release, err := s.takeSlot(ctx)
	if err != nil {
		ev.Err = err
		return Response{}, err
	}
	defer release()

	req := engine.Request{ID: ev.ID, Mode: mode, Text: text}
	if mode == engine.ModePolish && s.Style != nil {
		req.Style = s.Style()
	}
	if s.Prompt != nil {
		req.Prompt = s.Prompt(mode)
	}
	ans, err := s.Engine.Correct(ctx, req)
	if err != nil {
		ev.Err = err
		return Response{}, err
	}
	out := ans.Text
	ev.Reasoning, ev.Tokens, ev.TokensPerSec = ans.Reasoning, ans.Tokens, ans.TokensPerSec
	ev.Ratio = textdiff.ChangeRatio(text, out)
	if mode == engine.ModeFix {
		reason := textdiff.MeaningChange(text, out)
		if reason == "" && ev.Ratio > s.maxFixChange() {
			reason = fmt.Sprintf("changes %.0f%% of the words", ev.Ratio*100)
		}
		if reason != "" {
			ev.Rejected, ev.RejectedAnswer, ev.RejectReason = true, out, reason
			out = text
		}
	} else {
		ev.Warning = strings.Join(textdiff.Warnings(text, out), ", ")
	}
	ev.Output = out
	return Response{
		ID:       ev.ID,
		Text:     out,
		Changed:  out != text,
		Rejected: ev.Rejected,
		Reason:   ev.RejectReason,
		Warning:  ev.Warning,
		Engine:   s.Engine.Name(),
		Ms:       time.Since(ev.Start).Milliseconds(),
	}, nil
}

// takeSlot waits for the engine and returns a context that ends after
// Timeout, and a func to free the engine for the next request.
func (s *Server) takeSlot(ctx context.Context) (context.Context, func(), error) {
	s.slotOnce.Do(func() { s.slot = make(chan struct{}, 1) })
	select {
	case s.slot <- struct{}{}:
	case <-ctx.Done():
		return ctx, nil, ctx.Err()
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	return ctx, func() { cancel(); <-s.slot }, nil
}

// explain asks the engine why each change between a text and its correction
// was made. It is not a correction: no Event, and nothing is logged.
func (s *Server) explain(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var req ExplainRequest
	raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 12*MaxText+1024))
	if err == nil {
		err = json.Unmarshal(raw, &req)
	}
	switch {
	case err != nil:
		writeJSON(w, http.StatusBadRequest, ErrorResponse{"want JSON {\"text\": ..., \"corrected\": ...}: " + err.Error()})
		return
	case len(req.Text) > MaxText || len(req.Corrected) > MaxText:
		writeJSON(w, http.StatusRequestEntityTooLarge, ErrorResponse{fmt.Sprintf("text is larger than %d KB", MaxText>>10)})
		return
	}
	changes := textdiff.Edits(req.Text, req.Corrected)
	if len(changes) == 0 {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{"nothing changed, so there is nothing to explain"})
		return
	}
	changes = changes[:min(len(changes), maxExplained)]
	ctx, release, err := s.takeSlot(r.Context())
	if err == nil {
		defer release()
		var ans engine.Answer
		ans, err = s.Engine.Correct(ctx, engine.Request{Mode: engine.ModeExplain, Text: req.Text, Corrected: req.Corrected, Changes: changes})
		if err == nil {
			writeJSON(w, http.StatusOK, ExplainResponse{Text: ans.Text, Engine: s.Engine.Name(), Ms: time.Since(start).Milliseconds()})
			return
		}
	}
	switch {
	case errors.Is(err, engine.ErrNotReady):
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{err.Error()})
	case errors.Is(err, context.Canceled):
	default:
		writeJSON(w, http.StatusBadGateway, ErrorResponse{err.Error()})
	}
}

func (s *Server) maxFixChange() float64 {
	if s.MaxFixChange > 0 {
		return s.MaxFixChange
	}
	return DefaultMaxFixChange
}

func readText(r *http.Request) (string, error) {
	// JSON escaping can make the body up to 6 times the text ("<" is
	// "\u003c"); the text itself is checked against MaxText below.
	raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 6*MaxText+1024))
	if err != nil {
		return "", err
	}
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct != "application/json" {
		if len(raw) > MaxText {
			return "", &http.MaxBytesError{Limit: MaxText}
		}
		return string(raw), nil
	}
	var req Request
	if err := json.Unmarshal(raw, &req); err != nil {
		return "", fmt.Errorf("bad JSON body: %v", err)
	}
	if len(req.Text) > MaxText {
		return "", &http.MaxBytesError{Limit: MaxText}
	}
	return req.Text, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
