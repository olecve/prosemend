package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/olecve/prosemend/internal/download"
	"github.com/olecve/prosemend/internal/tui"
)

// The macOS app has no terminal for the picker. It runs "prosemend models"
// to list what it can start and "prosemend download" to fetch a catalog
// model, and reads their JSON (ADR 0019). These names are not modes.

// modelEntry is a model the app can start, or download first.
type modelEntry struct {
	Name string `json:"name"`
	File string `json:"file"`
	// Path is set when the file is in the models folder.
	Path string `json:"path,omitempty"`
	Size int64  `json:"size"`
	Note string `json:"note,omitempty"`
	Page string `json:"page,omitempty"`
	// Catalog marks a model "prosemend download" can fetch.
	Catalog bool `json:"catalog"`
	// Partial marks a stopped download that resumes where it stopped.
	Partial bool `json:"partial,omitempty"`
}

type modelList struct {
	Dir string `json:"dir"`
	// Last is the file of the model that loaded last, if it is still there.
	Last   string       `json:"last,omitempty"`
	Models []modelEntry `json:"models"`
}

// listModels is the catalog in its order, then the other .gguf files in dir.
func listModels(dir string) modelList {
	out := modelList{Dir: abs(dir), Models: []modelEntry{}}
	if c, ok := lastChoice(dir); ok && !c.Fake {
		out.Last = filepath.Base(c.Model)
	}
	files := (&bridge{modelsDir: dir}).Models()
	local := map[string]tui.ModelFile{}
	for _, f := range files {
		local[filepath.Base(f.Path)] = f
	}
	for _, c := range tui.Catalog {
		e := modelEntry{Name: c.Name, File: c.File, Size: c.Size, Note: c.Note, Page: c.Page, Catalog: true}
		if f, ok := local[c.File]; ok {
			e.Path, e.Size = abs(f.Path), f.Size
			delete(local, c.File)
		} else {
			// The downloader resumes only with the .part file's record.
			_, errPart := os.Stat(filepath.Join(dir, c.File+".part"))
			_, errMeta := os.Stat(filepath.Join(dir, c.File+".part.json"))
			e.Partial = errPart == nil && errMeta == nil
		}
		out.Models = append(out.Models, e)
	}
	for _, f := range files {
		name := filepath.Base(f.Path)
		if _, ok := local[name]; ok {
			out.Models = append(out.Models, modelEntry{
				Name: strings.TrimSuffix(name, filepath.Ext(name)), File: name, Path: abs(f.Path), Size: f.Size,
			})
		}
	}
	return out
}

// abs is path made absolute, for the app, which runs in another folder.
func abs(path string) string {
	if p, err := filepath.Abs(path); err == nil {
		return p
	}
	return path
}

// runModels prints listModels as JSON.
func runModels(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("models", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("models-dir", "models", "folder with .gguf model files")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(listModels(*dir)); err != nil {
		fmt.Fprintln(stderr, "prosemend:", err)
		return 1
	}
	return 0
}

// The lines of "prosemend download", one JSON object each: progress
// (total is -1 when the server does not say), a status such as a resume
// after a drop ("" when it is over), and last the saved file's path.
type (
	progressLine struct {
		Done  int64 `json:"done"`
		Total int64 `json:"total"`
	}
	statusLine struct {
		Status string `json:"status"`
	}
	pathLine struct {
		Path string `json:"path"`
	}
)

// exitStopped is the exit code of a stopped download, which resumes next
// time, as a shell gives a program stopped with Ctrl-C.
const exitStopped = 130

// fetchFunc is download.Downloader's Fetch; tests replace it.
type fetchFunc func(ctx context.Context, req download.Request, progress download.Progress) (string, error)

// progressEvery is how often progress is printed at most.
const progressEvery = 250 * time.Millisecond

// runDownload downloads the catalog model with the file name in args into
// the models folder and prints a downloadLine as JSON per line. Cancelling
// ctx stops it; the next run resumes. Only catalog models: the app offers
// nothing else, and a link from elsewhere is the dashboard's job.
func runDownload(ctx context.Context, args []string, stdout, stderr io.Writer, fetch fetchFunc) int {
	fs := flag.NewFlagSet("download", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("models-dir", "models", "folder with .gguf model files")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "prosemend: usage: prosemend download [-models-dir dir] <file from prosemend models>")
		return 2
	}
	var model *tui.CatalogModel
	for i := range tui.Catalog {
		if tui.Catalog[i].File == fs.Arg(0) {
			model = &tui.Catalog[i]
		}
	}
	if model == nil {
		fmt.Fprintf(stderr, "prosemend: %q is not in the catalog; see prosemend models\n", fs.Arg(0))
		return 2
	}

	var mu sync.Mutex
	enc := json.NewEncoder(stdout)
	write := func(l any) {
		mu.Lock()
		defer mu.Unlock()
		_ = enc.Encode(l)
	}
	var last time.Time
	progress := func(done, total int64) {
		if now := time.Now(); now.Sub(last) >= progressEvery || done == total {
			last = now
			write(progressLine{Done: done, Total: total})
		}
	}
	ctx = download.WithStatus(ctx, func(s string) { write(statusLine{Status: s}) })
	path, err := fetch(ctx, download.Request{URL: model.URL, Dir: *dir, FileName: model.File}, progress)
	switch {
	case errors.Is(err, context.Canceled) || (err != nil && ctx.Err() != nil):
		fmt.Fprintln(stderr, "prosemend: download stopped; it resumes from here next time")
		return exitStopped
	case err != nil:
		fmt.Fprintln(stderr, "prosemend: download failed:", err)
		return 1
	}
	write(pathLine{Path: abs(path)})
	return 0
}
