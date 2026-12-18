package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"unicode"
)

// Llama forwards requests to a running llama.cpp llama-server through its
// OpenAI-compatible /v1/chat/completions route.
type Llama struct {
	// BaseURL is the llama-server address, for example http://127.0.0.1:41234.
	BaseURL string
	// Model is the model file's name, for Name.
	Model string
	// APIKey is sent as a bearer token; llama-server was started with it.
	APIKey string
	// Think lets a model that can think before answering (Qwen3.5) do so.
	// Off by default: thinking makes a one-line fix take many seconds.
	Think bool
	// Client is used for all requests. nil means a client that does not
	// follow redirects.
	Client *http.Client

	// wasReady is set once Health succeeded; after that, losing contact is
	// a failure, not "still starting".
	wasReady atomic.Bool
}

func (l *Llama) Name() string {
	if l.Model == "" {
		return "llama-server"
	}
	return "llama-server (" + l.Model + ")"
}

func (l *Llama) client() *http.Client {
	if l.Client != nil {
		return l.Client
	}
	return noRedirects
}

func (l *Llama) auth(req *http.Request) {
	if l.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+l.APIKey)
	}
}

// noRedirects never follows a redirect, so a request that carries the
// user's text cannot be sent on to another address.
var noRedirects = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// upstreamMessage shortens an error message from llama-server to one line
// of at most 160 characters, so that an error echoing part of the prompt
// cannot carry the user's text into the logs.
func upstreamMessage(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 160 {
		s = string(r[:160]) + "…"
	}
	return s
}

func (l *Llama) url(path string) string {
	return strings.TrimRight(l.BaseURL, "/") + path
}

// Health checks llama-server's /health route. It answers 503 while the model
// loads, which counts as not ready.
func (l *Llama) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.url("/health"), nil)
	if err != nil {
		return err
	}
	l.auth(req)
	resp, err := l.client().Do(req)
	if err != nil {
		if l.wasReady.Load() {
			return fmt.Errorf("llama-server at %s stopped answering: %v", l.BaseURL, err)
		}
		return NotReady("llama-server not reachable at %s (still starting?)", l.BaseURL)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	switch resp.StatusCode {
	case http.StatusOK:
		l.wasReady.Store(true)
		return nil
	case http.StatusServiceUnavailable:
		return NotReady("llama-server is loading the model")
	}
	return fmt.Errorf("llama-server at %s answered /health with HTTP %d", l.BaseURL, resp.StatusCode)
}

type chatRequest struct {
	Messages    []Message `json:"messages"`
	Temperature float64   `json:"temperature"`
	MaxTokens   int       `json:"max_tokens"`
	Stream      bool      `json:"stream"`
	// ChatTemplateKwargs go to the model's chat template; enable_thinking
	// turns thinking on or off in the templates that support it.
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message      Message `json:"message"`
		FinishReason string  `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
	// Timings is llama-server's own report on the request.
	Timings *struct {
		PredictedN         int     `json:"predicted_n"`
		PredictedPerSecond float64 `json:"predicted_per_second"`
	} `json:"timings"`
}

func (l *Llama) Correct(ctx context.Context, req Request) (Answer, error) {
	body, err := json.Marshal(chatRequest{
		Messages:           Messages(req),
		Temperature:        0,
		MaxTokens:          maxTokens(req),
		ChatTemplateKwargs: map[string]any{"enable_thinking": l.Think},
	})
	if err != nil {
		return Answer{}, err
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, l.url("/v1/chat/completions"), bytes.NewReader(body))
	if err != nil {
		return Answer{}, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	l.auth(hreq)
	resp, err := l.client().Do(hreq)
	if err != nil {
		return Answer{}, fmt.Errorf("llama-server: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Answer{}, fmt.Errorf("llama-server: reading answer: %w", err)
	}
	var out chatResponse
	jsonErr := json.Unmarshal(raw, &out)
	if resp.StatusCode != http.StatusOK {
		if jsonErr == nil && out.Error != nil && out.Error.Message != "" {
			return Answer{}, fmt.Errorf("llama-server: HTTP %d: %s", resp.StatusCode, upstreamMessage(out.Error.Message))
		}
		return Answer{}, fmt.Errorf("llama-server: HTTP %d", resp.StatusCode)
	}
	if jsonErr != nil {
		return Answer{}, fmt.Errorf("llama-server: unexpected answer: %w", jsonErr)
	}
	if len(out.Choices) == 0 {
		return Answer{}, errors.New("llama-server: answer has no choices")
	}
	choice := out.Choices[0]
	if choice.FinishReason == "length" {
		// A cut answer would replace the end of the text with nothing.
		return Answer{}, errors.New("llama-server: the answer was cut off; the text is too long for the model's context (-ctx)")
	}
	input := req.Text
	if req.Mode == ModeExplain {
		input = "" // the answer is not the text, and does not keep its spaces
	}
	answer := cleanAnswer(input, choice.Message.Content)
	if strings.TrimSpace(answer) == "" {
		return Answer{}, errors.New("llama-server: empty answer")
	}
	a := Answer{Text: answer, Reasoning: strings.TrimSpace(choice.Message.ReasoningContent)}
	if a.Reasoning == "" && !strings.Contains(req.Text, "<think>") {
		// Without llama-server's reasoning parser, the thinking comes
		// inline; cleanAnswer has removed it from the answer.
		if m := thinkRE.FindString(choice.Message.Content); m != "" {
			a.Reasoning = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(m, "<think>"), "</think>"))
		}
	}
	if t := out.Timings; t != nil {
		a.Tokens, a.TokensPerSec = t.PredictedN, t.PredictedPerSecond
	}
	return a, nil
}

// maxTokens bounds the answer length: a correction is about as long as the
// input, and English averages about 4 characters per token. An explanation
// is a line or two for each change.
func maxTokens(req Request) int {
	if req.Mode == ModeExplain {
		return 80*len(req.Changes) + 128
	}
	return len(req.Text)/2 + 128
}

// thinkRE matches a reasoning block, also one cut off before its end.
var thinkRE = regexp.MustCompile(`(?s)<think>.*?(</think>|$)`)

// cleanAnswer removes what models add around the text even when told not
// to: reasoning blocks, surrounding quotes and whitespace. The input's
// leading and trailing whitespace and its line endings are kept, so a
// replaced selection keeps its line breaks. An empty answer stays empty.
func cleanAnswer(input, answer string) string {
	// A text that itself contains <think> (a Markdown example, say) keeps
	// it: only blocks the model added are removed.
	if !strings.Contains(input, "<think>") {
		answer = thinkRE.ReplaceAllString(answer, "")
	}
	answer = strings.TrimSpace(answer)
	// The prompt wraps the text in <text> tags; a model may copy them.
	if !strings.Contains(input, "<text>") {
		answer = strings.TrimPrefix(answer, "<text>")
		answer = strings.TrimSpace(strings.TrimSuffix(answer, "</text>"))
	}
	in := strings.TrimSpace(input)
	if len(answer) >= 2 && answer[0] == '"' && answer[len(answer)-1] == '"' &&
		!(len(in) >= 2 && in[0] == '"' && in[len(in)-1] == '"') {
		answer = answer[1 : len(answer)-1]
	}
	if answer == "" {
		return ""
	}
	if strings.Contains(input, "\r\n") {
		answer = strings.ReplaceAll(strings.ReplaceAll(answer, "\r\n", "\n"), "\n", "\r\n")
	}
	lead := input[:len(input)-len(strings.TrimLeftFunc(input, unicode.IsSpace))]
	trail := input[len(strings.TrimRightFunc(input, unicode.IsSpace)):]
	return lead + answer + trail
}
