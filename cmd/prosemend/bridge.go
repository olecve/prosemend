package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/olecve/prosemend/internal/client"
	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/llama"
	"github.com/olecve/prosemend/internal/tui"
)

// bridge owns the engine switch and the llama-server child process, and
// implements tui.Backend.
type bridge struct {
	addr      string
	modelsDir string
	llamaBin  string // the -llama-server flag
	ctxSize   int
	think     bool // engine.Llama.Think
	state     *tui.State
	sw        *engine.Switch

	// starting is held for a whole Start, and by Close, so a Start that is
	// still running when prosemend quits finishes before the final Stop
	// and its llama-server is stopped too.
	starting sync.Mutex
	mu       sync.Mutex
	closed   bool // set by Close; Start refuses after it
	proc     *llama.Process
	cancel   context.CancelFunc // stops the current watch goroutine
	watched  sync.WaitGroup
}

func (b *bridge) Addr() string      { return b.addr }
func (b *bridge) ModelsDir() string { return b.modelsDir }

func (b *bridge) LlamaServer() (string, error) { return llama.Find(b.llamaBin) }

// Models lists the .gguf files in the models folder, sorted by name.
func (b *bridge) Models() []tui.ModelFile {
	entries, err := os.ReadDir(b.modelsDir)
	if err != nil {
		return nil
	}
	var out []tui.ModelFile
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".gguf") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, tui.ModelFile{Path: filepath.Join(b.modelsDir, e.Name()), Size: info.Size()})
	}
	slices.SortFunc(out, func(a, b tui.ModelFile) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// Start stops the running engine and starts the chosen one. It checks the
// choice first, so a model that cannot start leaves the running engine
// alone.
func (b *bridge) Start(c tui.Choice) error {
	b.starting.Lock()
	defer b.starting.Unlock()
	b.mu.Lock()
	closed := b.closed
	b.mu.Unlock()
	if closed {
		return errors.New("prosemend is quitting")
	}
	if c.Fake {
		b.Stop()
		b.sw.Set(engine.Fake{Delay: 150 * time.Millisecond})
		b.state.SetStatus(tui.Status{Engine: "fake", Ready: true})
		b.state.Logf("started the fake engine")
		return nil
	}

	bin, err := llama.Find(b.llamaBin)
	if err != nil {
		return err
	}
	if _, err := os.Stat(c.Model); err != nil {
		return fmt.Errorf("model not found: %s", c.Model)
	}
	b.Stop()
	port, err := llama.FreePort()
	if err != nil {
		return fmt.Errorf("finding a free port for llama-server: %w", err)
	}
	// A fresh key per llama-server: if another program ever takes its port,
	// requests fail instead of handing that program the user's text.
	key, err := llama.NewAPIKey()
	if err != nil {
		return err
	}
	proc := &llama.Process{Bin: bin, Model: c.Model, Port: port, ContextSize: b.ctxSize, APIKey: key}
	if err := proc.Start(); err != nil {
		return err
	}
	eng := &engine.Llama{BaseURL: proc.URL(), Model: filepath.Base(c.Model), APIKey: key, Think: b.think}
	b.sw.Set(eng)
	b.state.SetStatus(tui.Status{Engine: eng.Name()})
	b.state.Logf("started llama-server on port %d with %s", port, filepath.Base(c.Model))

	ctx, cancel := context.WithCancel(context.Background())
	b.mu.Lock()
	b.proc, b.cancel = proc, cancel
	b.mu.Unlock()
	b.watched.Add(1)
	go func() {
		defer b.watched.Done()
		b.watch(ctx, proc, eng)
	}()
	return nil
}

// watch keeps the status in step with llama-server until ctx ends.
func (b *bridge) watch(ctx context.Context, proc *llama.Process, eng *engine.Llama) {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	ready := false
	var mem uint64
	offloadLogged := false
	for tick := 0; ; tick++ {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if exited, err := proc.Exited(); exited {
			// Nothing listens on its port now, or something else might:
			// stop sending texts there.
			if b.sw.Get() == engine.Engine(eng) {
				b.sw.Set(nil)
			}
			b.state.SetStatus(tui.Status{Engine: eng.Name(), Err: err.Error(), Detail: lastLines(proc.Tail(), 8)})
			b.state.Errorf("%v", err)
			return
		}
		// Memory changes slowly; ps every 2 seconds is enough.
		if tick%4 == 0 {
			if m, err := proc.Memory(); err == nil {
				mem = m
			}
		}
		st := tui.Status{Engine: eng.Name(), Memory: mem}
		if gpu, total, ok := proc.Offload(); ok {
			st.GPULayers, st.TotalLayers = gpu, total
			if !offloadLogged {
				offloadLogged = true
				switch {
				case gpu == 0:
					b.state.Errorf("the model runs on the CPU only, which is slow: llama-server found no usable GPU (update the GPU driver)")
				case gpu < total:
					b.state.Logf("%d of %d model layers run on the GPU; the rest on the CPU", gpu, total)
				default:
					b.state.Logf("the model runs on the GPU (%d/%d layers)", gpu, total)
				}
			}
		}
		hctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err := eng.Health(hctx)
		cancel()
		switch {
		case ctx.Err() != nil:
			return
		case err == nil:
			if !ready {
				b.state.Logf("llama-server is ready")
			}
			ready = true
			st.Ready = true
			b.state.SetStatus(st)
		case errors.Is(err, engine.ErrNotReady):
			b.state.SetStatus(st)
		default:
			ready = false
			st.Err = err.Error()
			b.state.SetStatus(st)
		}
	}
}

func lastLines(lines []string, n int) []string {
	if len(lines) > n {
		return lines[len(lines)-n:]
	}
	return lines
}

// Close stops the engine for good: a Start still running finishes first,
// and later Starts fail. prosemend calls it on every exit.
func (b *bridge) Close() {
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	b.starting.Lock()
	defer b.starting.Unlock()
	b.Stop()
}

// Stop removes the engine and stops llama-server, if it runs.
func (b *bridge) Stop() {
	b.mu.Lock()
	proc, cancel := b.proc, b.cancel
	b.proc, b.cancel = nil, nil
	b.mu.Unlock()
	b.sw.Set(nil)
	if cancel != nil {
		cancel()
	}
	b.watched.Wait()
	if proc != nil {
		proc.Stop(5 * time.Second)
		b.state.Logf("stopped llama-server")
	}
	b.state.SetStatus(tui.Status{Engine: "none"})
}

// Try sends text through the API in the background. The server records the
// result as an event, including engine errors; only errors from before the
// server (it cannot be reached) are logged here. Server errors start with
// "prosemend: ".
func (b *bridge) Try(mode engine.Mode, text string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if _, err := client.Correct(ctx, b.addr, mode, text); err != nil && !strings.Contains(err.Error(), "prosemend: ") {
			b.state.Errorf("try %s: %v", mode, err)
		}
	}()
}
