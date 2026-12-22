// Command prosemend fixes typos, grammar and missing articles with a
// local model. Run it with no command to start the server and the terminal
// UI; run "prosemend fix", "prosemend polish" or another mode to correct stdin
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
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/olecve/prosemend/internal/client"
	"github.com/olecve/prosemend/internal/download"
	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/server"
	"github.com/olecve/prosemend/internal/tui"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch arg := os.Args[1]; {
		case arg == "version" || arg == "-version" || arg == "--version":
			fmt.Println("prosemend", version)
			return
		case arg == "help":
			os.Args[1] = "-h"
		case arg == "models":
			os.Exit(runModels(os.Args[2:], os.Stdout, os.Stderr))
		case arg == "download":
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
			d := &download.Downloader{Tokens: download.TokensFromEnv(), Magic: []byte("GGUF")}
			code := runDownload(ctx, os.Args[2:], os.Stdout, os.Stderr, d.Fetch)
			stop()
			os.Exit(code)
		case !strings.HasPrefix(arg, "-"):
			// A mode. The running server knows the user's own ones.
			os.Exit(runClient(arg, os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
		}
	}
	if err := runServer(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "prosemend:", err)
		os.Exit(1)
	}
}

// runClient corrects stdin through a running server and writes the result
// to stdout. On any failure it writes the input back unchanged, byte for
// byte, and exits non-zero, so a Quick Action that replaces the selection
// never loses text.
func runClient(mode string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// Read all of stdin first, before the flags and past the server's
	// limit: every failure below must be able to give the whole text back.
	in, readErr := io.ReadAll(stdin)
	keep := func(code int, format string, a ...any) int {
		fmt.Fprintf(stderr, "prosemend: "+format+"\n", a...)
		if _, err := stdout.Write(in); err != nil {
			fmt.Fprintln(stderr, "prosemend: writing the text back:", err)
			return 1
		}
		return code
	}

	fs := flag.NewFlagSet(mode, flag.ContinueOnError)
	fs.SetOutput(stderr)
	url := fs.String("url", client.DefaultURL, "prosemend server address")
	timeout := fs.Duration("timeout", 60*time.Second, "how long to wait for the answer")
	if err := fs.Parse(args); err != nil {
		return keep(2, "bad arguments; kept the text unchanged")
	}
	switch {
	case readErr != nil:
		return keep(1, "reading stdin: %v", readErr)
	case len(in) > server.MaxText:
		return keep(1, "text is larger than %d KB; kept it unchanged", server.MaxText>>10)
	case !utf8.Valid(in):
		// JSON would replace the bad bytes, so the answer could not match.
		return keep(1, "the text is not valid UTF-8; kept it unchanged")
	}
	m, err := engine.ParseMode(mode)
	if err != nil {
		return keep(2, "%v; kept the text unchanged", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	resp, err := client.Correct(ctx, *url, m, string(in))
	if err != nil {
		return keep(1, "%s", strings.TrimPrefix(err.Error(), "prosemend: "))
	}
	if _, err := io.WriteString(stdout, resp.Text); err != nil {
		fmt.Fprintln(stderr, "prosemend: writing the answer:", err)
		return 1
	}
	if resp.Rejected {
		fmt.Fprintf(stderr, "prosemend: the answer %s, which fix mode does not allow; kept the original\n", resp.Reason)
	}
	if resp.Warning != "" {
		fmt.Fprintf(stderr, "prosemend: check the result: %s\n", resp.Warning)
	}
	return 0
}

func runServer(args []string) error {
	fs := flag.NewFlagSet("prosemend", flag.ContinueOnError)
	port := fs.Int("port", 8090, "API port on 127.0.0.1")
	engineName := fs.String("engine", "", "start this engine without the picker: fake, llama, or last (the model that loaded last time)")
	modelPath := fs.String("model", "", "model file for -engine llama")
	modelsDir := fs.String("models-dir", "models", "folder with .gguf model files")
	llamaBin := fs.String("llama-server", "", "llama-server binary (default: third_party build, next to this program, or PATH)")
	ctxSize := fs.Int("ctx", 4096, "llama-server context size in tokens")
	stylePath := fs.String("style", "style.md", "examples of your writing for polish mode")
	promptFix := fs.String("prompt-fix", "prompt-fix.md", "your system prompt for fix mode; no file means the built-in one")
	promptPolish := fs.String("prompt-polish", "prompt-polish.md", "your system prompt for polish mode; no file means the built-in one")
	maxChange := fs.Float64("max-fix-change", server.DefaultMaxFixChange, "largest share of words a fix may change before the original is kept")
	think := fs.Bool("think", false, "let models that can think before answering (Qwen3.5) do so: slower, and the dashboard shows the reasoning")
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
	case "last":
		// The macOS app starts the server this way, with no picker to show.
		c, ok := lastChoice(*modelsDir)
		if !ok {
			return fmt.Errorf("-engine last: no model has loaded yet from %s; choose one in the dashboard first", *modelsDir)
		}
		start = &c
	default:
		return fmt.Errorf("unknown -engine %q (want fake, llama or last)", *engineName)
	}
	if *plain && start == nil {
		return errors.New("-plain needs -engine")
	}

	prompts := &engine.PromptFiles{Fix: *promptFix, Polish: *promptPolish}
	state := tui.NewState()
	sw := &engine.Switch{}
	addr := "127.0.0.1:" + strconv.Itoa(*port)
	b := &bridge{
		addr:      "http://" + addr,
		modelsDir: *modelsDir,
		llamaBin:  *llamaBin,
		ctxSize:   *ctxSize,
		think:     *think,
		state:     state,
		sw:        sw,
	}
	defer b.Close()

	srv := &server.Server{
		Engine:       sw,
		Style:        func() string { return readStyle(*stylePath) },
		Prompt:       prompts.Load,
		MaxFixChange: *maxChange,
		OnEvent:      state.AddEvent,
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("cannot listen on %s (is prosemend already running?): %w", addr, err)
	}
	httpSrv := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = httpSrv.Serve(ln) }()
	defer httpSrv.Close()
	state.Logf("API listening on http://%s", addr)

	if *plain {
		return runPlain(b, state, *start)
	}
	downloader := &download.Downloader{Tokens: download.TokensFromEnv(), Magic: []byte("GGUF")}
	fetch := func(ctx context.Context, rawURL, fileName string, progress func(done, total int64)) (string, error) {
		return downloader.Fetch(ctx, download.Request{URL: rawURL, Dir: *modelsDir, FileName: fileName}, progress)
	}
	// Bubble Tea ends on SIGINT and SIGTERM, but a closed terminal sends
	// SIGHUP, which would end prosemend before b.Close stops llama-server.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGHUP)
	defer stop()
	return tui.Run(tui.Options{Context: ctx, Backend: b, State: state, Version: version, Start: start, Download: fetch, Prompts: prompts})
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
