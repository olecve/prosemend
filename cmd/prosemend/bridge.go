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
	// working is the last choice that got ready, to go back to when the
	// next one fails to start or to load its model; nil before.
	working *tui.Choice
	proc    *llama.Process
	cancel  context.CancelFunc // stops the current watch goroutine
	watched sync.WaitGroup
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
// alone. Both models do not fit in memory at once, so the running one stops
// before the new one loads; if the new one then fails, to start here or to
// load its model in watch, prosemend goes back to the one that worked.
func (b *bridge) Start(c tui.Choice) error {
	b.starting.Lock()
	defer b.starting.Unlock()
	b.mu.Lock()
	closed, working := b.closed, b.working
	b.mu.Unlock()
	if closed {
		return errors.New("prosemend is quitting")
	}
	err := b.start(c)
	if errors.Is(err, errStopped) && working != nil && *working != c {
		b.state.Errorf("%v", err)
		b.goBack(*working)
	}
	return err
}

// errStopped marks a start that failed after the running engine stopped.
var errStopped = errors.New("the previous engine was stopped")

// start is Start without the lock and the way back.
func (b *bridge) start(c tui.Choice) error {
	if c.Fake {
		b.Stop()
		b.sw.Set(engine.Fake{Delay: 150 * time.Millisecond})
		b.state.SetStatus(tui.Status{Engine: "fake", Choice: c, Ready: true})
		b.state.Logf("started the fake engine")
		b.loaded(c)
		return nil
	}

	bin, err := llama.Find(b.llamaBin)
	if err != nil {
		return err
	}
	if _, err := os.Stat(c.Model); err != nil {
		return fmt.Errorf("model not found: %s", c.Model)
	}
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
	b.Stop()
	proc := &llama.Process{Bin: bin, Model: c.Model, Port: port, ContextSize: b.ctxSize, APIKey: key}
	if err := proc.Start(); err != nil {
		return fmt.Errorf("%w (%w)", err, errStopped)
	}
	eng := &engine.Llama{BaseURL: proc.URL(), Model: filepath.Base(c.Model), APIKey: key, Think: b.think}
	b.sw.Set(eng)
	b.state.SetStatus(tui.Status{Engine: eng.Name(), Choice: c})
	b.state.Logf("started llama-server on port %d with %s", port, filepath.Base(c.Model))

	ctx, cancel := context.WithCancel(context.Background())
	b.mu.Lock()
	b.proc, b.cancel = proc, cancel
	b.mu.Unlock()
	b.watched.Add(1)
	go func() {
		defer b.watched.Done()
		b.watch(ctx, proc, eng, c)
	}()
	return nil
}

// lastFile, in the models folder, names the model that loaded last, for the
// picker to start on. Hidden, as the folder is the user's.
const lastFile = ".last-model"

// loaded records c as the choice to go back to when the next one fails, and
// as the one the picker starts on next time.
func (b *bridge) loaded(c tui.Choice) {
	b.mu.Lock()
	b.working = &c
	b.mu.Unlock()
	name := "fake"
	if !c.Fake {
		name = filepath.Base(c.Model)
	}
	// A models folder that does not exist (yet) has no models to pick.
	_ = os.WriteFile(filepath.Join(b.modelsDir, lastFile), []byte(name+"\n"), 0o644)
}

// Last returns the choice that loaded last time, if its model is still there.
func (b *bridge) Last() (tui.Choice, bool) { return lastChoice(b.modelsDir) }

// lastChoice is the choice that loaded last time with the models in dir, if
// its model is still there.
func lastChoice(dir string) (tui.Choice, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, lastFile))
	name := strings.TrimSpace(string(raw))
	switch {
	case err != nil || name == "" || name != filepath.Base(name):
		return tui.Choice{}, false
	case name == "fake":
		return tui.Choice{Fake: true}, true
	}
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); err != nil {
		return tui.Choice{}, false
	}
	return tui.Choice{Model: path}, true
}

// goBack starts the choice that worked before, after another one failed.
func (b *bridge) goBack(c tui.Choice) {
	b.state.Logf("going back to %s", choiceName(c))
	if err := b.start(c); err != nil {
		b.state.Errorf("going back to %s failed: %v", choiceName(c), err)
	}
}

// loadFailed runs when proc exited before its model loaded. Unless prosemend
// quits or the user has started something else meanwhile, it goes back to
// the choice that worked before.
func (b *bridge) loadFailed(proc *llama.Process, failed tui.Choice) {
	b.starting.Lock()
	defer b.starting.Unlock()
	b.mu.Lock()
	current, closed, working := b.proc, b.closed, b.working
	b.mu.Unlock()
	if closed || current != proc || working == nil || *working == failed {
		return
	}
	b.goBack(*working)
}

func choiceName(c tui.Choice) string {
	if c.Fake {
		return "the fake engine"
	}
	return filepath.Base(c.Model)
}

// watch keeps the status in step with llama-server until ctx ends.
func (b *bridge) watch(ctx context.Context, proc *llama.Process, eng *engine.Llama, c tui.Choice) {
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
			detail := 8 // why the model did not load
			if ready {
				detail = 3 // mostly timings of the last request
			}
			b.state.SetStatus(tui.Status{Engine: eng.Name(), Choice: c, Err: err.Error(), Detail: lastLines(proc.Tail(), detail)})
			if ready {
				b.state.Errorf("%v", err)
				return
			}
			// The model did not load. Its output says why, while loading,
			// before any text was sent: the last line goes into the log,
			// as the header will show the engine prosemend goes back to.
			b.state.Errorf("%s did not load: %v%s", choiceName(c), err, lastLineNote(proc.Tail()))
			go b.loadFailed(proc, c) // it stops this watch: not from inside it
			return
		}
		// Memory changes slowly; ps every 2 seconds is enough.
		if tick%4 == 0 {
			if m, err := proc.Memory(); err == nil {
				mem = m
			}
		}
		st := tui.Status{Engine: eng.Name(), Choice: c, Memory: mem}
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
				b.loaded(c)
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

// lastLineNote is ": " and the last non-empty output line, cut short, or "".
func lastLineNote(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			if r := []rune(l); len(r) > 120 {
				l = string(r[:120]) + "…"
			}
			return ": " + l
		}
	}
	return ""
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

// Explain asks the server why each change was made.
func (b *bridge) Explain(text, corrected string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return client.Explain(ctx, b.addr, text, corrected)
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
