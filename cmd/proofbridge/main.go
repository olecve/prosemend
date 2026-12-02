// Command proofbridge fixes typos, grammar and missing articles with a
// local model. Run it with no command to start the server and the terminal
// UI; run "proofbridge fix" or "proofbridge polish" to correct stdin
// through a running server (the macOS Quick Action does this).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/olecve/proofbridge/internal/client"
	"github.com/olecve/proofbridge/internal/download"
	"github.com/olecve/proofbridge/internal/engine"
	"github.com/olecve/proofbridge/internal/server"
	"github.com/olecve/proofbridge/internal/tui"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "fix", "polish":
			os.Exit(runClient(os.Args[1], os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
		case "version", "-version", "--version":
			fmt.Println("proofbridge", version)
			return
		}
	}
	if err := runServer(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "proofbridge:", err)
		os.Exit(1)
	}
}

// runClient corrects stdin through a running server and writes the result
// to stdout. On any failure it writes the input back unchanged and exits 1,
// so a Quick Action that replaces the selection never loses text.
func runClient(mode string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(mode, flag.ContinueOnError)
	fs.SetOutput(stderr)
	url := fs.String("url", client.DefaultURL, "proofbridge server address")
	timeout := fs.Duration("timeout", 60*time.Second, "how long to wait for the answer")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	// Read all of stdin, even past the server's limit: on failure the whole
	// text must go back out unchanged.
	in, err := io.ReadAll(stdin)
	text := string(in)
	if err != nil {
		_, _ = io.WriteString(stdout, text)
		fmt.Fprintln(stderr, "proofbridge: reading stdin:", err)
		return 1
	}
	if len(in) > server.MaxText {
		_, _ = io.WriteString(stdout, text)
		fmt.Fprintf(stderr, "proofbridge: text is larger than %d KB; kept it unchanged\n", server.MaxText>>10)
		return 1
	}
	m, _ := engine.ParseMode(mode)
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	resp, err := client.Correct(ctx, *url, m, text)
	if err != nil {
		_, _ = io.WriteString(stdout, text)
		fmt.Fprintln(stderr, err)
		return 1
	}
	_, _ = io.WriteString(stdout, resp.Text)
	if resp.Rejected {
		fmt.Fprintln(stderr, "proofbridge: the answer changed too much for fix mode; kept the original")
	}
	return 0
}

func runServer(args []string) error {
	fs := flag.NewFlagSet("proofbridge", flag.ContinueOnError)
	port := fs.Int("port", 8090, "API port on 127.0.0.1")
	engineName := fs.String("engine", "", "start this engine without the picker: fake or llama")
	modelPath := fs.String("model", "", "model file for -engine llama")
	modelsDir := fs.String("models-dir", "models", "folder with .gguf model files")
	llamaBin := fs.String("llama-server", "", "llama-server binary (default: third_party build, next to this program, or PATH)")
	ctxSize := fs.Int("ctx", 4096, "llama-server context size in tokens")
	stylePath := fs.String("style", "style.md", "examples of your writing for polish mode")
	maxChange := fs.Float64("max-fix-change", server.DefaultMaxFixChange, "largest share of words a fix may change before the original is kept")
	plain := fs.Bool("plain", false, "no terminal UI: print logs instead")
	if err := fs.Parse(args); err != nil {
		return err
	}

	var start *tui.Choice
	switch *engineName {
	case "":
	case "fake":
		start = &tui.Choice{Fake: true}
	case "llama":
		if *modelPath == "" {
			return errors.New("-engine llama needs -model")
		}
		start = &tui.Choice{Model: *modelPath}
	default:
		return fmt.Errorf("unknown -engine %q (want fake or llama)", *engineName)
	}
	if *plain && start == nil {
		return errors.New("-plain needs -engine")
	}

	state := tui.NewState()
	sw := &engine.Switch{}
	addr := "127.0.0.1:" + strconv.Itoa(*port)
	b := &bridge{
		addr:      "http://" + addr,
		modelsDir: *modelsDir,
		llamaBin:  *llamaBin,
		ctxSize:   *ctxSize,
		state:     state,
		sw:        sw,
	}
	defer b.Stop()

	srv := &server.Server{
		Engine:       sw,
		Style:        func() string { return readStyle(*stylePath) },
		MaxFixChange: *maxChange,
		OnEvent:      state.AddEvent,
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("cannot listen on %s (is proofbridge already running?): %w", addr, err)
	}
	httpSrv := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = httpSrv.Serve(ln) }()
	defer httpSrv.Close()
	state.Logf("API listening on http://%s", addr)

	if *plain {
		return runPlain(b, state, *start)
	}
	downloader := &download.Downloader{Tokens: download.TokensFromEnv()}
	fetch := func(ctx context.Context, rawURL, fileName string, progress func(done, total int64)) (string, error) {
		return downloader.Fetch(ctx, download.Request{URL: rawURL, Dir: *modelsDir, FileName: fileName}, progress)
	}
	return tui.Run(tui.Options{Backend: b, State: state, Version: version, Start: start, Download: fetch})
}

// runPlain starts the engine and prints log lines until interrupted. It
// catches the signals a terminal or a service manager sends, so the deferred
// Stop always stops llama-server.
func runPlain(b *bridge, state *tui.State, c tui.Choice) error {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sig)
	if err := b.Start(c); err != nil {
		return err
	}
	printed := 0
	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()
	for {
		var logs []tui.LogLine
		logs, printed = state.LogsSince(printed)
		for _, l := range logs {
			fmt.Println(l.Time.Format("15:04:05"), l.Text)
		}
		select {
		case <-sig:
			return nil
		case <-t.C:
		}
	}
}

// readStyle returns the style examples file, or "" when there is none. It
// is read on every polish request, so edits apply without a restart.
func readStyle(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}
