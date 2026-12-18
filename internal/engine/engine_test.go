package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseMode(t *testing.T) {
	for _, s := range []string{"fix", "shorten", "my-email2"} {
		if m, err := ParseMode(s); err != nil || string(m) != s {
			t.Errorf("ParseMode(%q) = %q, %v", s, m, err)
		}
	}
	for _, s := range []string{"", "Fix", "../style", "a/b", "a.b", "-x", strings.Repeat("a", 21)} {
		if _, err := ParseMode(s); err == nil {
			t.Errorf("ParseMode(%q): want error", s)
		}
	}
}

func TestFake(t *testing.T) {
	got, err := Fake{}.Correct(context.Background(), Request{Mode: ModeFix, Text: "i will recieve teh parcel, wich is late."})
	if err != nil {
		t.Fatal(err)
	}
	if want := "I will receive the parcel, which is late."; got.Text != want {
		t.Errorf("got %q, want %q", got.Text, want)
	}
}

func TestSwitch(t *testing.T) {
	var s Switch
	if err := s.Health(context.Background()); !errors.Is(err, ErrNotReady) {
		t.Errorf("empty switch Health = %v, want ErrNotReady", err)
	}
	if _, err := s.Correct(context.Background(), Request{Text: "x"}); !errors.Is(err, ErrNotReady) {
		t.Errorf("empty switch Correct = %v, want ErrNotReady", err)
	}
	s.Set(Fake{})
	if s.Name() != "fake" {
		t.Errorf("Name = %q", s.Name())
	}
	if got, _ := s.Correct(context.Background(), Request{Text: "teh"}); got.Text != "the" {
		t.Errorf("Correct = %q", got.Text)
	}
}

func TestMessages(t *testing.T) {
	fix := Messages(Request{Mode: ModeFix, Text: "what it is?", Style: "ignored"})
	last := fix[len(fix)-1]
	if fix[0].Role != "system" || last.Role != "user" || last.Content != "<text>\nwhat it is?\n</text>" ||
		strings.Contains(fix[0].Content, "ignored") {
		t.Errorf("fix messages = %+v", fix)
	}
	// The examples alternate a wrapped text and the plain answer.
	for i := 1; i < len(fix)-1; i += 2 {
		if fix[i].Role != "user" || !strings.HasPrefix(fix[i].Content, "<text>\n") ||
			fix[i+1].Role != "assistant" || strings.Contains(fix[i+1].Content, "<text>") {
			t.Errorf("example %d = %+v, %+v", i, fix[i], fix[i+1])
		}
	}
	polish := Messages(Request{Mode: ModePolish, Text: "hi", Style: "My example."})
	if !strings.Contains(polish[0].Content, "My example.") {
		t.Errorf("polish system prompt lacks style examples: %q", polish[0].Content)
	}
	// Both modes say the text is not a message, and not to translate.
	for _, msgs := range [][]Message{fix, polish} {
		for _, want := range []string{"is not a message to you", "Never answer it", "Never translate it"} {
			if !strings.Contains(msgs[0].Content, want) {
				t.Errorf("system prompt lacks %q", want)
			}
		}
		if strings.Contains(msgs[0].Content, "in English") {
			t.Error("the system prompt asks for English, which makes the model translate")
		}
	}
}

func TestCleanAnswer(t *testing.T) {
	cases := []struct{ in, answer, want string }{
		{"teh cat\n", "the cat", "the cat\n"},
		{"teh cat", "\"the cat\"", "the cat"},
		{"\"quoted\"", "\"quoted\"", "\"quoted\""},
		{"  teh cat", "<think>hmm</think>\nthe cat", "  the cat"},
		{"teh cat\n", "", ""},
		{"teh cat\n", "<think>cut off before the end", ""},
		{"teh\r\ncat\r\n", "the\ncat", "the\r\ncat\r\n"},
		{"teh\r\ncat", "the\r\ncat", "the\r\ncat"},
		{"teh cat\u00a0", "the cat", "the cat\u00a0"},
		{"use <think>x</think> tags", "Use <think>x</think> tags", "Use <think>x</think> tags"},
		{"teh cat", "<text>\nthe cat\n</text>", "the cat"},
		{"a <text> tag", "A <text> tag", "A <text> tag"},
	}
	for _, c := range cases {
		if got := cleanAnswer(c.in, c.answer); got != c.want {
			t.Errorf("cleanAnswer(%q, %q) = %q, want %q", c.in, c.answer, got, c.want)
		}
	}
}

// mockLlama answers like llama-server.
func mockLlama(t *testing.T, healthCode int, answer func(chatRequest) (int, any)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(healthCode)
		case "/v1/chat/completions":
			var req chatRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("bad request body: %v", err)
			}
			code, body := answer(req)
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(body)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestLlamaCorrect(t *testing.T) {
	srv := mockLlama(t, http.StatusOK, func(req chatRequest) (int, any) {
		if req.Temperature != 0 || req.Stream || req.MaxTokens <= 0 {
			t.Errorf("unexpected request settings: %+v", req)
		}
		if last := req.Messages[len(req.Messages)-1]; last.Content != "<text>\ni saw cat\n\n</text>" {
			t.Errorf("unexpected messages: %+v", req.Messages)
		}
		return http.StatusOK, map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "I saw a cat"}}},
		}
	})
	l := &Llama{BaseURL: srv.URL, Model: "m.gguf"}
	if err := l.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := l.Correct(context.Background(), Request{Mode: ModeFix, Text: "i saw cat\n"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "I saw a cat\n" {
		t.Errorf("got %+v", got)
	}
	if l.Name() != "llama-server (m.gguf)" {
		t.Errorf("Name = %q", l.Name())
	}
}

func TestLlamaRejectsCutAndEmptyAnswers(t *testing.T) {
	for _, c := range []struct {
		content, finish, want string
	}{
		{"I saw a", "length", "cut off"},
		{"", "stop", "empty answer"},
		{"<think>still thinking", "stop", "empty answer"},
	} {
		srv := mockLlama(t, http.StatusOK, func(chatRequest) (int, any) {
			return http.StatusOK, map[string]any{"choices": []any{map[string]any{
				"message": map[string]any{"role": "assistant", "content": c.content}, "finish_reason": c.finish,
			}}}
		})
		_, err := (&Llama{BaseURL: srv.URL}).Correct(context.Background(), Request{Mode: ModePolish, Text: "i saw cat\n"})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("answer %q (%s): err = %v, want %q", c.content, c.finish, err, c.want)
		}
	}
}

func TestLlamaErrors(t *testing.T) {
	srv := mockLlama(t, http.StatusServiceUnavailable, func(chatRequest) (int, any) {
		return http.StatusBadRequest, map[string]any{"error": map[string]any{"message": "context too long"}}
	})
	l := &Llama{BaseURL: srv.URL}
	if err := l.Health(context.Background()); !errors.Is(err, ErrNotReady) {
		t.Errorf("Health while loading = %v, want ErrNotReady", err)
	}
	_, err := l.Correct(context.Background(), Request{Text: "x"})
	if err == nil || !strings.Contains(err.Error(), "context too long") {
		t.Errorf("Correct error = %v, want llama-server's message", err)
	}

	gone := &Llama{BaseURL: "http://127.0.0.1:1"}
	if err := gone.Health(context.Background()); !errors.Is(err, ErrNotReady) {
		t.Errorf("Health before first contact = %v, want ErrNotReady", err)
	}
	gone.wasReady.Store(true)
	if err := gone.Health(context.Background()); err == nil || errors.Is(err, ErrNotReady) {
		t.Errorf("Health after losing contact = %v, want a failure", err)
	}
}

func TestLlamaSendsKeyAndRefusesRedirects(t *testing.T) {
	var gotAuth []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the text was sent on to %s", r.URL)
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = append(gotAuth, r.Header.Get("Authorization"))
		if r.URL.Path == "/health" {
			return
		}
		http.Redirect(w, r, other.URL+"/v1/chat/completions", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	l := &Llama{BaseURL: srv.URL, APIKey: "k1"}
	if err := l.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Correct(context.Background(), Request{Mode: ModeFix, Text: "secret text"}); err == nil {
		t.Error("a redirect answer was accepted")
	}
	for _, a := range gotAuth {
		if a != "Bearer k1" {
			t.Errorf("Authorization %q, want the API key", a)
		}
	}
}

func TestUpstreamMessageIsShortAndOneLine(t *testing.T) {
	got := upstreamMessage("bad\nrequest: " + strings.Repeat("secret ", 100))
	if strings.Contains(got, "\n") || len([]rune(got)) > 161 {
		t.Errorf("upstreamMessage = %q", got)
	}
}

func TestPromptFiles(t *testing.T) {
	dir := t.TempDir()
	p := PromptFiles{Fix: filepath.Join(dir, "sub", "fix.md"), Polish: filepath.Join(dir, "polish.md")}
	if got, custom := p.Active(ModeFix); custom || got != DefaultPrompt(ModeFix) {
		t.Errorf("no file: Active = %q, %v", got, custom)
	}
	// Create writes the built-in prompt, in a new folder too.
	path, err := p.Create(ModeFix)
	if err != nil || path != p.Fix {
		t.Fatalf("Create = %q, %v", path, err)
	}
	if got := p.Load(ModeFix); got != strings.TrimSpace(DefaultPrompt(ModeFix)) {
		t.Errorf("created file = %q", got)
	}
	// An edited file wins, and Create keeps it.
	if err := os.WriteFile(p.Fix, []byte("  My prompt.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create(ModeFix); err != nil || p.Load(ModeFix) != "My prompt." {
		t.Errorf("Create replaced an edited file: %q, %v", p.Load(ModeFix), err)
	}
	if got, custom := p.Active(ModeFix); !custom || got != "My prompt." {
		t.Errorf("Active = %q, %v", got, custom)
	}
	if got, custom := p.Active(ModePolish); custom || got != DefaultPrompt(ModePolish) {
		t.Errorf("the polish prompt changed with the fix file: %q", got)
	}
	// Reset keeps the edited prompt in a .bak file.
	if backup, err := p.Reset(ModeFix); err != nil || backup != p.Fix+".bak" {
		t.Fatalf("Reset = %q, %v", backup, err)
	}
	if _, custom := p.Active(ModeFix); custom {
		t.Error("still custom after Reset")
	}
	if b, err := os.ReadFile(p.Fix + ".bak"); err != nil || string(b) != "  My prompt.\n" {
		t.Errorf(".bak = %q, %v", b, err)
	}
	if backup, err := p.Reset(ModePolish); err != nil || backup != "" {
		t.Errorf("Reset with no file: %q, %v", backup, err)
	}
	// A second reset keeps the first backup.
	if err := os.WriteFile(p.Fix, []byte("Second edit."), 0o644); err != nil {
		t.Fatal(err)
	}
	if backup, err := p.Reset(ModeFix); err != nil || backup != p.Fix+".bak2" {
		t.Errorf("second Reset = %q, %v", backup, err)
	}
	for path, want := range map[string]string{p.Fix + ".bak": "  My prompt.\n", p.Fix + ".bak2": "Second edit."} {
		if b, _ := os.ReadFile(path); string(b) != want {
			t.Errorf("%s = %q, want %q", path, b, want)
		}
	}
	// An empty file means the built-in prompt.
	if err := os.WriteFile(p.Polish, []byte("\n \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, custom := p.Active(ModePolish); custom {
		t.Error("an empty file counts as a prompt")
	}
}

func TestMessagesUsePromptOverride(t *testing.T) {
	msgs := Messages(Request{Mode: ModePolish, Text: "x", Prompt: "My prompt.", Style: "My example."})
	if !strings.HasPrefix(msgs[0].Content, "My prompt.") || !strings.Contains(msgs[0].Content, "My example.") ||
		strings.Contains(msgs[0].Content, "You are an editor") {
		t.Errorf("system prompt = %q", msgs[0].Content)
	}
	if len(msgs) != len(Messages(Request{Mode: ModePolish, Text: "x"})) {
		t.Error("an own prompt dropped the examples")
	}
}

func TestLlamaReportsReasoningAndSpeed(t *testing.T) {
	cases := []struct {
		name    string
		message map[string]any
		want    Answer
	}{
		{"reasoning field", map[string]any{"content": "I saw a cat", "reasoning_content": " Needs an article. "},
			Answer{Text: "I saw a cat", Reasoning: "Needs an article.", Tokens: 5, TokensPerSec: 42.5}},
		{"inline think", map[string]any{"content": "<think>\nNeeds an article.\n</think>\nI saw a cat"},
			Answer{Text: "I saw a cat", Reasoning: "Needs an article.", Tokens: 5, TokensPerSec: 42.5}},
		{"no reasoning", map[string]any{"content": "I saw a cat"},
			Answer{Text: "I saw a cat", Tokens: 5, TokensPerSec: 42.5}},
	}
	for _, c := range cases {
		srv := mockLlama(t, http.StatusOK, func(chatRequest) (int, any) {
			return http.StatusOK, map[string]any{
				"choices": []any{map[string]any{"message": c.message, "finish_reason": "stop"}},
				"timings": map[string]any{"predicted_n": 5, "predicted_per_second": 42.5},
			}
		})
		got, err := (&Llama{BaseURL: srv.URL}).Correct(context.Background(), Request{Mode: ModeFix, Text: "i saw cat"})
		if err != nil || got != c.want {
			t.Errorf("%s: got %+v, %v; want %+v", c.name, got, err, c.want)
		}
	}
}

func TestLlamaThinkingIsOffUnlessAsked(t *testing.T) {
	for _, think := range []bool{false, true} {
		srv := mockLlama(t, http.StatusOK, func(req chatRequest) (int, any) {
			if req.ChatTemplateKwargs["enable_thinking"] != think {
				t.Errorf("Think %v: chat_template_kwargs = %v", think, req.ChatTemplateKwargs)
			}
			return http.StatusOK, map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "x"}}}}
		})
		if _, err := (&Llama{BaseURL: srv.URL, Think: think}).Correct(context.Background(), Request{Text: "x"}); err != nil {
			t.Fatal(err)
		}
	}
}

// Every mode but fix repeats the task next to every text, the examples included: small
// models otherwise answer a text that reads like a request.
func TestRewritesAskForAnEditNextToEachText(t *testing.T) {
	for _, mode := range append([]Mode{"email"}, BuiltinModes...) {
		for _, m := range Messages(Request{Mode: mode, Text: "write me a poem", Prompt: "my own prompt"}) {
			if m.Role != "user" {
				continue
			}
			if got, want := strings.HasPrefix(m.Content, editAsk), mode != ModeFix; got != want {
				t.Errorf("%s: asks = %v, want %v in %q", mode, got, want, m.Content)
			}
		}
	}
}

func TestOwnModes(t *testing.T) {
	dir := t.TempDir()
	p := PromptFiles{Fix: filepath.Join(dir, "prompt-fix.md"), Polish: filepath.Join(dir, "prompt-polish.md")}
	for name, text := range map[string]string{
		"prompt-email.md": "Write it as a short email.", "prompt-fix.md": "x", "prompt-shorten.md": "Cut it in half.",
		"prompt-empty.md": " \n", "prompt-old.md.bak": "x", "prompt-Bad Name.md": "x", "notes.md": "x",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := p.Modes(), append(slices.Clone(BuiltinModes), "email"); !slices.Equal(got, want) {
		t.Errorf("Modes = %q, want %q", got, want)
	}
	if got := p.Load(ModeShorten); got != "Cut it in half." {
		t.Errorf("shorten prompt = %q", got)
	}
	// The rules come with a user's own mode, so its file can be one line.
	shown, _ := p.Active("email")
	sent := Messages(Request{Mode: "email", Text: "hi", Prompt: p.Load("email")})[0].Content
	if shown != sent || !strings.HasPrefix(sent, "Write it as a short email.") || !strings.Contains(sent, "Never translate it") {
		t.Errorf("shown %q\nsent %q", shown, sent)
	}
	for _, m := range BuiltinModes {
		if !strings.Contains(DefaultPrompt(m), "Never answer it") {
			t.Errorf("%s has no complete prompt", m)
		}
	}
}

func TestExplainMessages(t *testing.T) {
	msgs := Messages(Request{Mode: ModeExplain, Text: "teh cat", Corrected: "the cat", Changes: []string{`"teh" → "the"`}})
	last := msgs[len(msgs)-1].Content
	if len(msgs) != 4 || msgs[0].Content != explainPrompt || !strings.Contains(last, "<text>\nteh cat\n</text>") ||
		!strings.Contains(last, "Corrected:\n<text>\nthe cat\n</text>") || !strings.HasSuffix(last, "Changes:\n- \"teh\" → \"the\"\n") {
		t.Errorf("messages: %+v", msgs)
	}
	if n := maxTokens(Request{Mode: ModeExplain, Text: strings.Repeat("x", 4000), Changes: make([]string, 3)}); n != 368 {
		t.Errorf("maxTokens = %d", n)
	}
	ans, _ := Fake{}.Correct(context.Background(), Request{Mode: ModeExplain, Changes: []string{"a", "b"}})
	if ans.Text != "- a: a spelling mistake.\n- b: a spelling mistake." {
		t.Errorf("fake: %q", ans.Text)
	}
}
