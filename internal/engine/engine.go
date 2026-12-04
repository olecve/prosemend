// Package engine defines the text correction backends the server can
// forward requests to.
package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Mode is what a request asks for.
type Mode string

const (
	// ModeFix corrects spelling, grammar and articles and keeps the wording.
	ModeFix Mode = "fix"
	// ModePolish may also rewrite for style.
	ModePolish Mode = "polish"
)

// ParseMode returns the Mode named s.
func ParseMode(s string) (Mode, error) {
	switch Mode(s) {
	case ModeFix, ModePolish:
		return Mode(s), nil
	}
	return "", fmt.Errorf("unknown mode %q (want fix or polish)", s)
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
		return NotReady("no engine started")
	}
	return e.Health(ctx)
}

func (s *Switch) Correct(ctx context.Context, req Request) (Answer, error) {
	e := s.Get()
	if e == nil {
		return Answer{}, NotReady("no engine started")
	}
	return e.Correct(ctx, req)
}
