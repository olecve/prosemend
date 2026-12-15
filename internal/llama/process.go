// Package llama starts and stops llama.cpp's llama-server as a child
// process. The engine package talks to it over HTTP.
package llama

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Find returns the llama-server binary to use: explicit if set, else the
// first that exists of the local build (third_party/, from
// scripts/build-llamacpp-macos.sh), the release package's llamacpp/ folder
// next to this program, a file next to this program, the local build seen
// from dist/, and PATH.
func Find(explicit string) (string, error) {
	if explicit != "" {
		if _, err := os.Stat(explicit); err != nil {
			return "", fmt.Errorf("llama-server not found at %s", explicit)
		}
		return explicit, nil
	}
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = besideProgram(filepath.Dir(exe))
	}
	candidates = append([]string{localBuild(".")}, candidates...)
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	if p, err := exec.LookPath("llama-server"); err == nil {
		return p, nil
	}
	return "", errors.New("llama-server not found: run make llamacpp-macos, or pass -llama-server, or put it on PATH")
}

// localBuild is where scripts/build-llamacpp-macos.sh puts llama-server in
// the repository at root.
func localBuild(root string) string {
	return filepath.Join(root, "third_party", "llama.cpp", "build", "bin", binaryName())
}

// besideProgram lists where llama-server can be, for a prosemend in dir. The
// last one is for dist/prosemend started from inside dist/.
func besideProgram(dir string) []string {
	return []string{
		filepath.Join(dir, "llamacpp", binaryName()),
		filepath.Join(dir, binaryName()),
		localBuild(filepath.Dir(dir)),
	}
}

// binaryName is llama-server's file name on this OS.
func binaryName() string {
	if runtime.GOOS == "windows" {
		return "llama-server.exe"
	}
	return "llama-server"
}

// FreePort returns a TCP port on 127.0.0.1 that is free right now.
func FreePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// Process is one llama-server child process.
type Process struct {
	Bin   string
	Model string
	Port  int
	// ContextSize is llama-server's -c. 0 means 4096.
	ContextSize int
	// GPULayers is llama-server's -ngl. 0 means all layers (99).
	GPULayers int
	// APIKey, if set, is llama-server's --api-key: requests without it are
	// refused. Make one with NewAPIKey.
	APIKey string

	mu      sync.Mutex
	cmd     *exec.Cmd
	release func() // closes the Windows job object; a no-op elsewhere
	done    chan struct{}
	waitErr error
	tail    tail
}

// URL is the address llama-server listens on.
func (p *Process) URL() string { return "http://127.0.0.1:" + strconv.Itoa(p.Port) }

// Args are llama-server's command line arguments. It listens on 127.0.0.1
// only: the text people correct never leaves the machine.
func (p *Process) Args() []string {
	ctx, ngl := p.ContextSize, p.GPULayers
	if ctx == 0 {
		ctx = 4096
	}
	if ngl == 0 {
		ngl = 99
	}
	args := []string{
		"-m", p.Model,
		"--host", "127.0.0.1",
		"--port", strconv.Itoa(p.Port),
		"-c", strconv.Itoa(ctx),
		"-ngl", strconv.Itoa(ngl),
		// The model's own chat template (Jinja), which reads
		// chat_template_kwargs such as enable_thinking.
		"--jinja",
	}
	if p.APIKey != "" {
		args = append(args, "--api-key", p.APIKey)
	}
	return args
}

// NewAPIKey returns a random key for one llama-server.
func NewAPIKey() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("making an API key for llama-server: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// Start runs llama-server. It returns once the process started, not once
// the model is loaded; poll the engine's Health for that.
func (p *Process) Start() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd != nil {
		return errors.New("llama-server already started")
	}
	cmd := exec.Command(p.Bin, p.Args()...)
	cmd.Env = childEnv(os.Environ())
	cmd.Stdout = &p.tail
	cmd.Stderr = &p.tail
	// If something llama-server started keeps its output open after it
	// exits, stop waiting for that output after a while, so Stop returns.
	cmd.WaitDelay = 3 * time.Second
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting llama-server: %w", err)
	}
	// On Windows, tie llama-server's life to prosemend's, so it ends even
	// when prosemend crashes or its console window is closed.
	release, err := ownChild(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fmt.Errorf("starting llama-server: %w", err)
	}
	p.cmd, p.release = cmd, release
	p.done = make(chan struct{})
	go func() {
		err := cmd.Wait()
		release()
		p.mu.Lock()
		p.waitErr = err
		p.mu.Unlock()
		close(p.done)
	}()
	return nil
}

// Exited reports whether llama-server has stopped, and why.
func (p *Process) Exited() (bool, error) {
	p.mu.Lock()
	done := p.done
	p.mu.Unlock()
	if done == nil {
		return false, nil
	}
	select {
	case <-done:
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.waitErr != nil {
			return true, fmt.Errorf("llama-server exited: %v", p.waitErr)
		}
		return true, errors.New("llama-server exited")
	default:
		return false, nil
	}
}

// Stop asks llama-server to quit and kills it if it does not within
// timeout. On Windows, asking is not possible, so it is killed at once.
func (p *Process) Stop(timeout time.Duration) {
	p.mu.Lock()
	cmd, done := p.cmd, p.done
	p.mu.Unlock()
	if cmd == nil {
		return
	}
	if err := interrupt(cmd.Process); err != nil {
		_ = cmd.Process.Kill()
	}
	select {
	case <-done:
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		<-done
	}
}

// Tail returns llama-server's last output lines, to explain a failure.
func (p *Process) Tail() []string { return p.tail.lines() }

// Offload returns how many of the model's layers llama-server put on the
// GPU, from the line it prints while loading ("offloaded 35/35 layers to
// GPU"). ok is false until that line appears.
func (p *Process) Offload() (gpu, total int, ok bool) {
	p.tail.mu.Lock()
	defer p.tail.mu.Unlock()
	return p.tail.gpuLayers, p.tail.totalLayers, p.tail.totalLayers > 0
}

// Memory returns how much RAM llama-server uses (its resident set, the
// working set on Windows). With Metal, Apple GPUs share this memory.
func (p *Process) Memory() (uint64, error) {
	p.mu.Lock()
	cmd := p.cmd
	p.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return 0, errors.New("llama-server is not running")
	}
	return processMemory(cmd.Process.Pid)
}

// tail keeps the last tailLines lines written to it.
type tail struct {
	mu      sync.Mutex
	partial bytes.Buffer
	buf     []string
	// From the "offloaded N/M layers to GPU" line, which scrolls out of
	// buf soon after loading.
	gpuLayers, totalLayers int
}

var offloadRE = regexp.MustCompile(`offloaded (\d+)/(\d+) layers to GPU`)

const tailLines = 40

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.partial.Write(b)
	for {
		line, err := t.partial.ReadString('\n')
		if err != nil {
			// No newline yet: keep the rest for the next Write.
			rest := line
			t.partial.Reset()
			t.partial.WriteString(rest)
			break
		}
		line = strings.TrimRight(line, "\r\n")
		if m := offloadRE.FindStringSubmatch(line); m != nil {
			t.gpuLayers, _ = strconv.Atoi(m[1])
			t.totalLayers, _ = strconv.Atoi(m[2])
		}
		t.buf = append(t.buf, line)
		if len(t.buf) > tailLines {
			t.buf = t.buf[len(t.buf)-tailLines:]
		}
	}
	return len(b), nil
}

func (t *tail) lines() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := append([]string(nil), t.buf...)
	if t.partial.Len() > 0 {
		out = append(out, t.partial.String())
	}
	return out
}

// childEnv is prosemend's environment without the variables that change how
// llama-server logs or stores what it handles: every LLAMA_ARG_* (it reads
// one for each flag, like LLAMA_ARG_LOG_FILE, LLAMA_ARG_LOG_VERBOSITY and
// LLAMA_ARG_SLOT_SAVE_PATH, and prosemend passes the flags it needs) and
// llama.cpp's debug switches. With them, a shell set up for other llama.cpp
// work could make llama-server write the corrected texts to disk.
func childEnv(environ []string) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		name = strings.ToUpper(name) // Windows names ignore case
		if strings.HasPrefix(name, "LLAMA_ARG_") || name == "LLAMA_TRACE" || strings.HasPrefix(name, "LLAMA_SERVER_SLOTS_") {
			continue
		}
		out = append(out, kv)
	}
	return out
}
