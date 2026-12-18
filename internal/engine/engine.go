// Package engine defines the text correction backends the server can
// forward requests to.
package engine

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sync"
)

// Mode is what a request asks for.
type Mode string

const (
	// ModeFix corrects spelling, grammar and articles and keeps the wording.
	ModeFix Mode = "fix"
	// ModeNatural also fixes phrases a native speaker would not say, and
	// keeps the rest of the wording.
	ModeNatural Mode = "natural"
	// ModePolish may also rewrite for style.
	ModePolish Mode = "polish"
	// ModeShorten says the same in fewer words.
	ModeShorten Mode = "shorten"
	// ModeSimplify uses plain words and short sentences.
	ModeSimplify Mode = "simplify"
	// ModeFormal uses a polite, professional tone.
	ModeFormal Mode = "formal"
	// ModeFriendly uses a warm, casual tone for a chat with a colleague.
	ModeFriendly Mode = "friendly"
)

// ModeExplain explains the changes between a text and its correction, so
// the user can learn from them. It is not a text mode: its answer is not a
// text to use, so it has its own route and is never in BuiltinModes.
const ModeExplain Mode = "explain"

// BuiltinModes are the modes with a built-in prompt. Users add their own
// with prompt files (PromptFiles.Modes).
var BuiltinModes = []Mode{ModeFix, ModeNatural, ModePolish, ModeShorten, ModeSimplify, ModeFormal, ModeFriendly}

// Builtin reports whether m has a built-in prompt.
func (m Mode) Builtin() bool { return slices.Contains(BuiltinModes, m) }

// modeName keeps a mode safe as a part of a file name and of a URL.
var modeName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,19}$`)

// ParseMode returns the Mode named s: a built-in one, or a name that a
// user's own mode can have. Whether that mode exists is for the server to
// say.
func ParseMode(s string) (Mode, error) {
	if !modeName.MatchString(s) {
		return "", fmt.Errorf("bad mode name %q (want up to 20 lower-case letters, digits and dashes)", s)
	}
	if Mode(s) == ModeExplain {
		return "", errors.New(`"explain" is not a text mode`)
	}
	return Mode(s), nil
}

// Request is one correction request.
type Request struct {
	// ID is the request's ID (r42), for log lines about it.
	ID   string
	Mode Mode
	Text string
	// Style holds examples of the user's own writing, for ModePolish.
	// Empty means no examples.
	Style string
	// Prompt replaces the built-in system prompt for Mode. Empty means the
	// built-in one (DefaultPrompt).
	Prompt string
	// For ModeExplain: Text is the original, Corrected its correction, and
	// Changes the list of changes to explain (textdiff.Edits).
	Corrected string
	Changes   []string
}

// Engine corrects text. Implementations need not be safe for concurrent
// Correct calls: the server serializes them.
type Engine interface {
	// Name is a short identifier shown in logs and in /health.
	Name() string
	// Health returns nil when the engine can accept requests.
	Health(ctx context.Context) error
	// Correct returns the corrected text, with numbers about the answer
	// when the engine reports them.
	Correct(ctx context.Context, req Request) (Answer, error)
}

// Answer is an engine's corrected text and what it reports about it.
type Answer struct {
	Text string
	// Reasoning is what a reasoning model thought before answering, or "".
	// It quotes the user's text, so it is shown but never logged.
	Reasoning string
	// Tokens is the number of tokens the model generated, 0 if unknown.
	Tokens int
	// TokensPerSec is the generation speed, 0 if unknown.
	TokensPerSec float64
}

// ErrNotReady marks a Health error that is expected to clear by itself, for
// example while llama-server loads its model.
var ErrNotReady = errors.New("not ready")

// NotReady returns an error that wraps ErrNotReady with a reason.
func NotReady(format string, a ...any) error {
	return &notReady{msg: fmt.Sprintf(format, a...)}
}

type notReady struct{ msg string }

func (e *notReady) Error() string        { return e.msg }
func (e *notReady) Is(target error) bool { return target == ErrNotReady }

// Switch is an Engine that forwards to another one, which can be replaced
// while serving. With no engine set, it is not ready.
type Switch struct {
	mu sync.RWMutex
	e  Engine
}

// Set replaces the engine. nil removes it.
func (s *Switch) Set(e Engine) {
	s.mu.Lock()
	s.e = e
	s.mu.Unlock()
}

// Get returns the current engine, or nil.
func (s *Switch) Get() Engine {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.e
}

func (s *Switch) Name() string {
	if e := s.Get(); e != nil {
		return e.Name()
	}
	return "none"
}

func (s *Switch) Health(ctx context.Context) error {
	e := s.Get()
	if e == nil {
		return NotReady("no engine is running")
	}
	return e.Health(ctx)
}

func (s *Switch) Correct(ctx context.Context, req Request) (Answer, error) {
	e := s.Get()
	if e == nil {
		return Answer{}, NotReady("no engine is running")
	}
	return e.Correct(ctx, req)
}
