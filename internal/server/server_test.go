package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/olecve/prosemend/internal/engine"
)

// rewriter answers with a fixed text, whatever the request.
type rewriter struct {
	answer string
	got    engine.Request
}

func (r *rewriter) Name() string                 { return "rewriter" }
func (r *rewriter) Health(context.Context) error { return nil }
func (r *rewriter) Correct(_ context.Context, req engine.Request) (engine.Answer, error) {
	r.got = req
	return engine.Answer{Text: r.answer}, nil
}

func newTest(t *testing.T, s *Server) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func post(t *testing.T, url, contentType, body string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Post(url, contentType, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestFixJSONAndPlain(t *testing.T) {
	var events []Event
	var mu sync.Mutex
	ts := newTest(t, &Server{Engine: engine.Fake{}, OnEvent: func(e Event) {
		mu.Lock()
		events = append(events, e)
		mu.Unlock()
	}})

	code, out := post(t, ts.URL+"/fix", "application/json", `{"text":"teh cat"}`)
	if code != 200 || out["text"] != "the cat" || out["changed"] != true || out["engine"] != "fake" {
		t.Errorf("JSON fix: %d %v", code, out)
	}
	code, out = post(t, ts.URL+"/fix", "text/plain", "no typos here")
	if code != 200 || out["text"] != "no typos here" || out["changed"] != false {
		t.Errorf("plain fix: %d %v", code, out)
	}
	// Each request reports twice: running, then finished.
	if len(events) != 4 || !events[0].Running || events[1].Running || events[0].ID != "r1" || events[1].ID != "r1" ||
		events[2].ID != "r2" || events[1].Output != "the cat" || events[0].Input != "teh cat" {
		t.Errorf("events = %+v", events)
	}
}

func TestFixRejectsRewrite(t *testing.T) {
	input := "I went to store yesterday and bought new phone for my sister."
	ts := newTest(t, &Server{Engine: &rewriter{answer: "Yesterday my sibling got a brand new mobile device from me."}})
	code, out := post(t, ts.URL+"/fix", "text/plain", input)
	if code != 200 || out["text"] != input || out["rejected"] != true || out["changed"] != false {
		t.Errorf("fix with rewrite answer: %d %v", code, out)
	}
}

func TestPolishAllowsRewriteAndSendsStyle(t *testing.T) {
	answer := "Yesterday I bought my sister a new phone."
	eng := &rewriter{answer: answer}
	ts := newTest(t, &Server{Engine: eng, Style: func() string { return "my examples" }})
	code, out := post(t, ts.URL+"/polish", "text/plain", "I went to store yesterday and bought new phone for my sister.")
	if code != 200 || out["text"] != answer || out["rejected"] != nil {
		t.Errorf("polish: %d %v", code, out)
	}
	if eng.got.Mode != engine.ModePolish || eng.got.Style != "my examples" {
		t.Errorf("engine got %+v", eng.got)
	}
}

func TestBadRequests(t *testing.T) {
	ts := newTest(t, &Server{Engine: engine.Fake{}})
	cases := []struct {
		name, path, ct, body string
		code                 int
	}{
		{"empty", "/fix", "text/plain", "  \n", 400},
		{"bad json", "/fix", "application/json", "{", 400},
		{"too big", "/fix", "text/plain", strings.Repeat("a", MaxText+1), 413},
		{"too big json", "/fix", "application/json", `{"text":"` + strings.Repeat("a", MaxText+1) + `"}`, 413},
		{"unknown mode", "/rewrite", "text/plain", "x", 404},
	}
	for _, c := range cases {
		code, out := post(t, ts.URL+c.path, c.ct, c.body)
		if code != c.code {
			t.Errorf("%s: HTTP %d, want %d (%v)", c.name, code, c.code, out)
		}
		if c.code != 404 && out["error"] == nil {
			t.Errorf("%s: no error message", c.name)
		}
	}
}

// JSON escaping grows a text: "<" becomes "\u003c". A text under the limit
// must still be accepted.
func TestJSONEscapedTextUnderLimit(t *testing.T) {
	ts := newTest(t, &Server{Engine: engine.Fake{}})
	text := strings.Repeat("a<b\n", (MaxText-100)/4)
	body, err := json.Marshal(Request{Text: text})
	if err != nil {
		t.Fatal(err)
	}
	code, out := post(t, ts.URL+"/fix", "application/json", string(body))
	if code != 200 || out["text"] != text {
		t.Errorf("HTTP %d for a %d-byte text in a %d-byte body: %v", code, len(text), len(body), out["error"])
	}
}

func TestNotReady(t *testing.T) {
	ts := newTest(t, &Server{Engine: &engine.Switch{}})
	code, out := post(t, ts.URL+"/fix", "text/plain", "x")
	if code != 503 || !strings.Contains(out["error"].(string), "no engine") {
		t.Errorf("fix without engine: %d %v", code, out)
	}
	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 503 {
		t.Errorf("health without engine: HTTP %d", resp.StatusCode)
	}
}

// blocker holds the correction slot until released.
type blocker struct{ release chan struct{} }

func (b *blocker) Name() string                 { return "blocker" }
func (b *blocker) Health(context.Context) error { return nil }
func (b *blocker) Correct(ctx context.Context, req engine.Request) (engine.Answer, error) {
	select {
	case <-b.release:
		return engine.Answer{Text: req.Text}, nil
	case <-ctx.Done():
		return engine.Answer{}, ctx.Err()
	}
}

func TestWaitingRequestLeavesWhenClientDoes(t *testing.T) {
	b := &blocker{release: make(chan struct{})}
	s := &Server{Engine: b}
	go func() { _, _ = s.run(context.Background(), engine.ModeFix, "first") }()
	time.Sleep(50 * time.Millisecond) // the first request holds the slot
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := s.run(ctx, engine.ModeFix, "second"); err == nil {
		t.Error("the second request ran while the first held the slot")
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("the waiting request took %v to give up", d)
	}
	close(b.release)
}

func TestWaitingRequestShowsAndEnds(t *testing.T) {
	b := &blocker{release: make(chan struct{})}
	var mu sync.Mutex
	var events []Event
	s := &Server{Engine: b, OnEvent: func(e Event) { mu.Lock(); events = append(events, e); mu.Unlock() }}
	go func() { _, _ = s.run(context.Background(), engine.ModeFix, "first") }()
	time.Sleep(50 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, _ = s.run(ctx, engine.ModeFix, "second") // waits for the slot, then gives up
	close(b.release)
	mu.Lock()
	defer mu.Unlock()
	var second []Event
	for _, e := range events {
		if e.Input == "second" {
			second = append(second, e)
		}
	}
	if len(second) != 2 || !second[0].Running || second[1].Running || second[1].Err == nil {
		t.Errorf("the waiting request's events = %+v", second)
	}
}

func TestCorrectionTimeout(t *testing.T) {
	s := &Server{Engine: &blocker{release: make(chan struct{})}, Timeout: 50 * time.Millisecond}
	if _, err := s.run(context.Background(), engine.ModeFix, "x"); err == nil {
		t.Error("a stuck engine did not time out")
	}
}

func TestServerSendsPrompt(t *testing.T) {
	eng := &rewriter{answer: "x"}
	ts := newTest(t, &Server{Engine: eng, Prompt: func(m engine.Mode) string { return "own " + string(m) }})
	post(t, ts.URL+"/fix", "text/plain", "x")
	if eng.got.Prompt != "own fix" {
		t.Errorf("fix prompt = %q", eng.got.Prompt)
	}
	post(t, ts.URL+"/polish", "text/plain", "x")
	if eng.got.Prompt != "own polish" {
		t.Errorf("polish prompt = %q", eng.got.Prompt)
	}
}

func TestFixRejectsMeaningChange(t *testing.T) {
	for input, answer := range map[string]string{
		"Send 1000 units to the warehouse.": "Send 9000 units to the warehouse.",
		"I can come to the meeting today.":  "I can't come to the meeting today.",
	} {
		ts := newTest(t, &Server{Engine: &rewriter{answer: answer}})
		code, out := post(t, ts.URL+"/fix", "text/plain", input)
		if code != 200 || out["text"] != input || out["rejected"] != true || out["reason"] == nil {
			t.Errorf("fix %q -> %q: %d %v", input, answer, code, out)
		}
	}
}

func TestRewriteKeepsTheAnswerAndWarns(t *testing.T) {
	var last Event
	ts := newTest(t, &Server{Engine: &rewriter{answer: "We will not pay $1200."}, OnEvent: func(e Event) { last = e }})
	code, out := post(t, ts.URL+"/formal", "text/plain", "we wont pay 1200")
	if code != 200 || out["text"] != "We will not pay $1200." || out["warning"] != "a currency sign changed" {
		t.Errorf("%d %v", code, out)
	}
	if last.Warning != "a currency sign changed" || last.Rejected {
		t.Errorf("event = %+v", last)
	}
}

func TestOwnModeNeedsAPrompt(t *testing.T) {
	e := &rewriter{answer: "hi"}
	ts := newTest(t, &Server{Engine: e, Prompt: func(m engine.Mode) string {
		if m == "email" {
			return "Write an email."
		}
		return ""
	}})
	if code, _ := post(t, ts.URL+"/email", "text/plain", "x"); code != 200 || e.got.Prompt != "Write an email." {
		t.Errorf("own mode: %d, prompt %q", code, e.got.Prompt)
	}
	if code, out := post(t, ts.URL+"/letter", "text/plain", "x"); code != 404 || !strings.Contains(out["error"].(string), "unknown mode") {
		t.Errorf("unknown mode: %d %v", code, out)
	}
}

func TestExplain(t *testing.T) {
	r := &rewriter{answer: "- why"}
	var events int
	ts := newTest(t, &Server{Engine: r, OnEvent: func(Event) { events++ }})
	code, out := post(t, ts.URL+"/explain", "application/json", `{"text":"i has cat","corrected":"I have a cat."}`)
	if code != 200 || out["text"] != "- why" {
		t.Fatalf("%d %v", code, out)
	}
	want := []string{`"i" → "I"`, `"has" → "have"`, `added "a"`, `added "."`}
	if r.got.Mode != engine.ModeExplain || r.got.Corrected != "I have a cat." || strings.Join(r.got.Changes, "|") != strings.Join(want, "|") {
		t.Errorf("engine got %+v", r.got)
	}
	if events != 0 {
		t.Error("an explanation shows as a request")
	}
	for body, wantCode := range map[string]int{
		`{"text":"same","corrected":"same"}`: 400,
		`not json`:                           400,
	} {
		if code, out := post(t, ts.URL+"/explain", "application/json", body); code != wantCode {
			t.Errorf("%s: %d %v", body, code, out)
		}
	}
	// "explain" is not a mode for a prompt file to add.
	if _, err := engine.ParseMode("explain"); err == nil {
		t.Error("explain parses as a mode")
	}
}
