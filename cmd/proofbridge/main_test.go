package main

import (
	"bytes"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/olecve/proofbridge/internal/engine"
	"github.com/olecve/proofbridge/internal/server"
	"github.com/olecve/proofbridge/internal/tui"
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
