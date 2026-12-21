package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
	"github.com/olecve/prosemend/internal/tui"
)

func TestRunClient(t *testing.T) {
	ts := httptest.NewServer((&server.Server{Engine: engine.Fake{}}).Handler())
	defer ts.Close()

	var out, errOut bytes.Buffer
	code := runClient("fix", []string{"-url", ts.URL}, strings.NewReader("teh end\n"), &out, &errOut)
	if code != 0 || out.String() != "the end\n" {
		t.Errorf("exit %d, out %q, err %q", code, out.String(), errOut.String())
	}
}

func TestRunClientKeepsTextOnFailure(t *testing.T) {
	var out, errOut bytes.Buffer
	code := runClient("fix", []string{"-url", "http://127.0.0.1:1"}, strings.NewReader("teh end"), &out, &errOut)
	if code != 1 || out.String() != "teh end" || !strings.Contains(errOut.String(), "not running") {
		t.Errorf("exit %d, out %q, err %q", code, out.String(), errOut.String())
	}
}

func TestRunClientKeepsLargeTextWhole(t *testing.T) {
	text := strings.Repeat("teh é ", 20_000) // over MaxText, with multi-byte letters
	var out, errOut bytes.Buffer
	code := runClient("fix", []string{"-url", "http://127.0.0.1:1"}, strings.NewReader(text), &out, &errOut)
	if code != 1 || out.String() != text || !strings.Contains(errOut.String(), "larger than") {
		t.Errorf("exit %d, %d of %d bytes back, err %q", code, out.Len(), len(text), errOut.String())
	}
}

func TestRunClientKeepsTextOnServerError(t *testing.T) {
	ts := httptest.NewServer((&server.Server{Engine: &engine.Switch{}}).Handler()) // no engine: 503
	defer ts.Close()
	var out, errOut bytes.Buffer
	code := runClient("polish", []string{"-url", ts.URL}, strings.NewReader("teh end\n"), &out, &errOut)
	if code != 1 || out.String() != "teh end\n" || !strings.Contains(errOut.String(), "no engine") {
		t.Errorf("exit %d, out %q, err %q", code, out.String(), errOut.String())
	}
}

func TestBridgeFailedStartKeepsEngine(t *testing.T) {
	b := newBridge(t)
	if err := b.Start(tui.Choice{Fake: true}); err != nil {
		t.Fatal(err)
	}
	if err := b.Start(tui.Choice{Model: filepath.Join(b.modelsDir, "missing.gguf")}); err == nil {
		t.Fatal("start with a missing llama-server: want error")
	}
	if b.sw.Name() != "fake" || !b.state.Status().Ready {
		t.Errorf("a failed start stopped the running engine: %s, %+v", b.sw.Name(), b.state.Status())
	}
}

func newBridge(t *testing.T) *bridge {
	t.Helper()
	return &bridge{
		addr:      "http://127.0.0.1:1",
		modelsDir: t.TempDir(),
		llamaBin:  filepath.Join(t.TempDir(), "missing-llama-server"),
		state:     tui.NewState(),
		sw:        &engine.Switch{},
	}
}

// TestMain lets the test binary act as a llama-server that fails to load
// its model, when PROSEMEND_TEST_BAD_LLAMA is set.
func TestMain(m *testing.M) {
	if os.Getenv("PROSEMEND_TEST_BAD_LLAMA") == "1" {
		fmt.Println("llama_model_load: error loading model: failed to load model")
		os.Exit(1)
	}
	if os.Getenv("PROSEMEND_TEST_GOOD_LLAMA") == "1" {
		goodLlama()
	}
	os.Exit(m.Run())
}

// goodLlama acts as a llama-server that has loaded its model: it answers
// /health on its --port until it is stopped.
func goodLlama() {
	port := ""
	for i, a := range os.Args {
		if a == "--port" && i+1 < len(os.Args) {
			port = os.Args[i+1]
		}
	}
	http.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"status":"ok"}`) })
	fmt.Println(http.ListenAndServe("127.0.0.1:"+port, nil))
	os.Exit(1)
}

// waitFor polls cond for up to 10 seconds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func logged(b *bridge, part string) bool {
	for _, l := range b.state.Logs() {
		if strings.Contains(l.Text, part) {
			return true
		}
	}
	return false
}

func TestBridgeGoesBackWhenTheModelDoesNotLoad(t *testing.T) {
	b := newBridge(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b.llamaBin = exe
	t.Setenv("PROSEMEND_TEST_BAD_LLAMA", "1")
	model := filepath.Join(b.modelsDir, "broken.gguf")
	if err := os.WriteFile(model, []byte("not a model"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := b.Start(tui.Choice{Fake: true}); err != nil {
		t.Fatal(err)
	}
	if err := b.Start(tui.Choice{Model: model}); err != nil {
		t.Fatalf("llama-server should start, and fail later: %v", err)
	}
	waitFor(t, "going back to the fake engine", func() bool { return logged(b, "going back to the fake engine") })
	waitFor(t, "the fake engine", func() bool { return b.sw.Name() == "fake" && b.state.Status().Ready })
	if !logged(b, "broken.gguf did not load") || !logged(b, "failed to load model") {
		t.Errorf("log = %+v", b.state.Logs())
	}
	b.Close()
}

func TestBridgeGoesBackWhenLlamaServerCannotRun(t *testing.T) {
	b := newBridge(t)
	b.llamaBin = filepath.Join(t.TempDir(), "llama-server")
	if err := os.WriteFile(b.llamaBin, []byte("not a program"), 0o644); err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(b.modelsDir, "m.gguf")
	if err := os.WriteFile(model, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := b.Start(tui.Choice{Fake: true}); err != nil {
		t.Fatal(err)
	}
	if err := b.Start(tui.Choice{Model: model}); err == nil {
		t.Fatal("want an error from a llama-server that cannot run")
	}
	if b.sw.Name() != "fake" || !b.state.Status().Ready || !logged(b, "going back to the fake engine") {
		t.Errorf("engine %s, status %+v, log %+v", b.sw.Name(), b.state.Status(), b.state.Logs())
	}
}

// With nothing that worked before, a failed model stays failed.
func TestBridgeFirstModelFailureStaysVisible(t *testing.T) {
	b := newBridge(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b.llamaBin = exe
	t.Setenv("PROSEMEND_TEST_BAD_LLAMA", "1")
	model := filepath.Join(b.modelsDir, "broken.gguf")
	if err := os.WriteFile(model, []byte("not a model"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := b.Start(tui.Choice{Model: model}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the failure", func() bool { return b.state.Status().Err != "" })
	time.Sleep(200 * time.Millisecond)
	if logged(b, "going back") || len(b.state.Status().Detail) == 0 {
		t.Errorf("status %+v, log %+v", b.state.Status(), b.state.Logs())
	}
	b.Close()
}

func TestBridgeModels(t *testing.T) {
	b := newBridge(t)
	for _, name := range []string{"b.gguf", "a.GGUF", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(b.modelsDir, name), []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := b.Models()
	if len(got) != 2 || filepath.Base(got[0].Path) != "a.GGUF" || filepath.Base(got[1].Path) != "b.gguf" || got[0].Size != 4 {
		t.Errorf("Models = %+v", got)
	}
}

func TestBridgeStartFakeAndStop(t *testing.T) {
	b := newBridge(t)
	if err := b.Start(tui.Choice{Fake: true}); err != nil {
		t.Fatal(err)
	}
	if st := b.state.Status(); !st.Ready || b.sw.Name() != "fake" {
		t.Errorf("after Start(fake): status %+v, engine %s", st, b.sw.Name())
	}
	b.Stop()
	if b.sw.Get() != nil || b.state.Status().Ready {
		t.Error("Stop left the engine running")
	}
}

func TestBridgeStartLlamaWithoutBinary(t *testing.T) {
	b := newBridge(t)
	err := b.Start(tui.Choice{Model: filepath.Join(b.modelsDir, "m.gguf")})
	if err == nil || !strings.Contains(err.Error(), "llama-server not found") {
		t.Errorf("err = %v", err)
	}
}

func TestBridgeTryLogsUnreachableServer(t *testing.T) {
	b := newBridge(t)
	b.Try(engine.ModeFix, "x")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, l := range b.state.Logs() {
			if l.Err && strings.Contains(l.Text, "not running") {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("no error logged: %+v", b.state.Logs())
}

func TestRunClientKeepsTextOnBadFlagsAndBadUTF8(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runClient("fix", []string{"-timeout", "60"}, strings.NewReader("teh end"), &out, &errOut); code == 0 || out.String() != "teh end" {
		t.Errorf("bad flag: exit %d, out %q", code, out.String())
	}
	bad := "caf\xe9 teh"
	out.Reset()
	if code := runClient("fix", []string{"-url", "http://127.0.0.1:1"}, strings.NewReader(bad), &out, &errOut); code != 1 || out.String() != bad {
		t.Errorf("invalid UTF-8: exit %d, out %q", code, out.String())
	}
}

// failWriter fails every write, like a closed stdout.
type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestRunClientReportsWriteFailure(t *testing.T) {
	ts := httptest.NewServer((&server.Server{Engine: engine.Fake{}}).Handler())
	defer ts.Close()
	var errOut bytes.Buffer
	if code := runClient("fix", []string{"-url", ts.URL}, strings.NewReader("teh"), failWriter{}, &errOut); code == 0 {
		t.Error("exit 0 although the answer could not be written")
	}
}

func TestBridgeCloseRefusesLaterStarts(t *testing.T) {
	b := newBridge(t)
	if err := b.Start(tui.Choice{Fake: true}); err != nil {
		t.Fatal(err)
	}
	b.Close()
	if b.sw.Get() != nil {
		t.Error("Close left the engine running")
	}
	if err := b.Start(tui.Choice{Fake: true}); err == nil || b.sw.Get() != nil {
		t.Errorf("Start after Close: err %v, engine %v", err, b.sw.Get())
	}
}

// A model that loaded is the one to go back to when the next one fails, and
// the one the picker starts on next time.
func TestBridgeRemembersTheModelThatLoaded(t *testing.T) {
	b := newBridge(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b.llamaBin = exe
	good, broken := filepath.Join(b.modelsDir, "good.gguf"), filepath.Join(b.modelsDir, "broken.gguf")
	for _, p := range []string{good, broken} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := b.Last(); ok {
		t.Error("Last before any start")
	}
	t.Setenv("PROSEMEND_TEST_GOOD_LLAMA", "1")
	if err := b.Start(tui.Choice{Model: good}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "good.gguf ready", func() bool { return b.state.Status().Ready })
	if last, ok := b.Last(); !ok || last.Model != good {
		t.Errorf("Last = %+v, %v", last, ok)
	}

	t.Setenv("PROSEMEND_TEST_GOOD_LLAMA", "")
	t.Setenv("PROSEMEND_TEST_BAD_LLAMA", "1")
	if err := b.Start(tui.Choice{Model: broken}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "going back to good.gguf", func() bool { return logged(b, "going back to good.gguf") })
	if last, _ := b.Last(); last.Model != good {
		t.Errorf("a model that did not load became the last one: %+v", last)
	}
	b.Close()

	// A file that names something else, or a model that is gone, is no choice.
	for _, name := range []string{"../x.gguf", "gone.gguf"} {
		if err := os.WriteFile(filepath.Join(b.modelsDir, lastFile), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		if c, ok := b.Last(); ok {
			t.Errorf("%q: Last = %+v", name, c)
		}
	}
}

// -engine last needs a model that loaded before, and says where to choose
// one when there is none.
func TestEngineLastNeedsAModelThatLoaded(t *testing.T) {
	dir := t.TempDir()
	err := runServer([]string{"-plain", "-engine", "last", "-models-dir", dir, "-port", "0"})
	if err == nil || !strings.Contains(err.Error(), "choose one in the dashboard first") {
		t.Errorf("err = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, lastFile), []byte("fake\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, ok := lastChoice(dir); !ok || !c.Fake {
		t.Errorf("lastChoice = %+v, %v", c, ok)
	}
}
