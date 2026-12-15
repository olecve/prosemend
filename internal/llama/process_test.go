package llama

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/olecve/prosemend/internal/engine"
)

// The test binary doubles as a fake llama-server: with FAKE_LLAMA_SERVER
// set, it serves /health on --port, so Process is tested without llama.cpp
// or a model.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_LLAMA_SERVER") == "1" {
		fakeServer()
		return
	}
	os.Exit(m.Run())
}

func fakeServer() {
	fs := flag.NewFlagSet("llama-server", flag.ExitOnError)
	model := fs.String("m", "", "")
	host := fs.String("host", "", "")
	port := fs.Int("port", 0, "")
	apiKey := fs.String("api-key", "", "")
	fs.Int("c", 0, "")
	fs.Int("ngl", 0, "")
	fs.Bool("jinja", false, "")
	_ = fs.Parse(os.Args[1:])
	if strings.Contains(*model, "broken") {
		fmt.Fprintln(os.Stderr, "error: failed to load model")
		os.Exit(1)
	}
	fmt.Println("load_tensors: offloaded 33/35 layers to GPU")
	fmt.Println("main: server is listening")
	// Bind to the host prosemend asked for, so a wrong --host fails the
	// test. Like llama-server, /health is public and the rest needs the key.
	srv := &http.Server{Addr: fmt.Sprintf("%s:%d", *host, *port), Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			fmt.Fprint(w, `{"status":"ok"}`)
			return
		}
		if *apiKey != "" && r.Header.Get("Authorization") != "Bearer "+*apiKey {
			http.Error(w, "invalid api key", http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"fixed"},"finish_reason":"stop"}]}`)
	})}
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt)
		<-sig
		_ = srv.Close()
	}()
	_ = srv.ListenAndServe()
}

func fakeProcess(t *testing.T, model string) *Process {
	t.Helper()
	t.Setenv("FAKE_LLAMA_SERVER", "1")
	port, err := FreePort()
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return &Process{Bin: exe, Model: model, Port: port}
}

func TestArgs(t *testing.T) {
	p := &Process{Model: "m.gguf", Port: 1234}
	want := []string{"-m", "m.gguf", "--host", "127.0.0.1", "--port", "1234", "-c", "4096", "-ngl", "99", "--jinja"}
	if got := p.Args(); !slices.Equal(got, want) {
		t.Errorf("Args = %q, want %q", got, want)
	}
	p.APIKey = "k"
	if got := p.Args(); !slices.Equal(got, append(want, "--api-key", "k")) {
		t.Errorf("Args with a key = %q", got)
	}
	k1, err1 := NewAPIKey()
	k2, err2 := NewAPIKey()
	if err1 != nil || err2 != nil || len(k1) != 32 || k1 == k2 {
		t.Errorf("NewAPIKey = %q, %q", k1, k2)
	}
}

func TestKeyIsNeededForCorrections(t *testing.T) {
	p := fakeProcess(t, "m.gguf")
	p.APIKey = "right"
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	defer p.Stop(time.Second)
	waitHealthy(t, p)
	if _, err := (&engine.Llama{BaseURL: p.URL(), APIKey: "wrong"}).Correct(context.Background(), engine.Request{Text: "x"}); err == nil {
		t.Error("a wrong key was accepted")
	}
	got, err := (&engine.Llama{BaseURL: p.URL(), APIKey: "right"}).Correct(context.Background(), engine.Request{Text: "x"})
	if err != nil || got.Text != "fixed" {
		t.Errorf("with the key: %+v, %v", got, err)
	}
}

func waitHealthy(t *testing.T, p *Process) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for (&engine.Llama{BaseURL: p.URL()}).Health(context.Background()) != nil {
		if time.Now().After(deadline) {
			t.Fatalf("fake llama-server never became healthy; output %q", p.Tail())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestStartHealthStop(t *testing.T) {
	p := fakeProcess(t, "m.gguf")
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	defer p.Stop(time.Second)

	l := &engine.Llama{BaseURL: p.URL()}
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := l.Health(context.Background())
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("fake llama-server never became healthy: %v; output %q", err, p.Tail())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if exited, _ := p.Exited(); exited {
		t.Fatal("exited while running")
	}
	if gpu, total, ok := p.Offload(); !ok || gpu != 33 || total != 35 {
		t.Errorf("Offload = %d/%d, %v", gpu, total, ok)
	}
	if mem, err := p.Memory(); err != nil || mem < 1<<20 {
		t.Errorf("Memory = %d, %v", mem, err)
	}
	p.Stop(2 * time.Second)
	if exited, _ := p.Exited(); !exited {
		t.Error("still running after Stop")
	}
}

func TestCrashKeepsOutput(t *testing.T) {
	p := fakeProcess(t, "broken.gguf")
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		exited, err := p.Exited()
		if exited {
			if err == nil {
				t.Error("exit without error")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("broken model did not exit")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if tail := p.Tail(); !slices.Contains(tail, "error: failed to load model") {
		t.Errorf("Tail = %q", tail)
	}
}

func TestFind(t *testing.T) {
	if _, err := Find(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("explicit missing path: want error")
	}
	bin := filepath.Join(t.TempDir(), "llama-server")
	if err := os.WriteFile(bin, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := Find(bin); err != nil || got != bin {
		t.Errorf("Find(%q) = %q, %v", bin, got, err)
	}
}

func TestBesideProgramFindsTheRepositoryBuildFromDist(t *testing.T) {
	repo := t.TempDir()
	want := filepath.Join(repo, "third_party", "llama.cpp", "build", "bin", binaryName())
	if got := besideProgram(filepath.Join(repo, "dist")); !slices.Contains(got, want) {
		t.Errorf("besideProgram = %q, want %q in it", got, want)
	}
}

func TestTail(t *testing.T) {
	var tl tail
	fmt.Fprint(&tl, "one\ntw")
	fmt.Fprint(&tl, "o\nthree")
	if got := tl.lines(); !slices.Equal(got, []string{"one", "two", "three"}) {
		t.Errorf("lines = %q", got)
	}
	for i := range 100 {
		fmt.Fprintf(&tl, "line %d\n", i)
	}
	if got := tl.lines(); len(got) != tailLines || got[len(got)-1] != "line 99" {
		t.Errorf("after many lines: %d lines, last %q", len(got), got[len(got)-1])
	}
}

func TestOffloadLine(t *testing.T) {
	var tl tail
	if tl.totalLayers != 0 {
		t.Fatal("known before any output")
	}
	fmt.Fprint(&tl, "llama_model_load: loading\nload_tensors: offloaded 0/27 layers to GPU\r\n")
	if tl.gpuLayers != 0 || tl.totalLayers != 27 {
		t.Errorf("CPU only: %d/%d", tl.gpuLayers, tl.totalLayers)
	}
	// The line is remembered after it scrolls out of the tail.
	for i := range tailLines + 5 {
		fmt.Fprintf(&tl, "line %d\n", i)
	}
	if tl.totalLayers != 27 {
		t.Error("forgotten after scrolling")
	}
}

func TestChildEnvDropsLlamaLogSettings(t *testing.T) {
	got := childEnv([]string{"PATH=/bin", "LLAMA_ARG_LOG_FILE=/tmp/x.log", "llama_arg_log_verbosity=5",
		"LLAMA_ARG_SLOT_SAVE_PATH=/tmp", "LLAMA_TRACE=1", "LLAMA_SERVER_SLOTS_DEBUG=1", "HOME=/home/me", "LLAMA_CACHE=/c"})
	want := []string{"PATH=/bin", "HOME=/home/me", "LLAMA_CACHE=/c"}
	if !slices.Equal(got, want) {
		t.Errorf("childEnv = %q, want %q", got, want)
	}
}
