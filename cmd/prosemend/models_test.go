package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/olecve/prosemend/internal/download"
	"github.com/olecve/prosemend/internal/tui"
)

func TestModelsListsTheCatalogThenOtherFiles(t *testing.T) {
	dir := t.TempDir()
	first, second := tui.Catalog[0], tui.Catalog[1]
	for name, body := range map[string]string{
		first.File:                 "GGUF downloaded",
		second.File + ".part":      "GGUF half",
		second.File + ".part.json": "{}",
		"mine.gguf":                "GGUF my own",
		"notes.txt":                "not a model",
		lastFile:                   "mine.gguf\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	if code := runModels([]string{"-models-dir", dir}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	var got modelList
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Last != "mine.gguf" || len(got.Models) != len(tui.Catalog)+1 {
		t.Fatalf("last %q, %d models", got.Last, len(got.Models))
	}
	m0, m1, mine := got.Models[0], got.Models[1], got.Models[len(got.Models)-1]
	if m0.File != first.File || m0.Path != filepath.Join(dir, first.File) || m0.Size != 15 || !m0.Catalog || m0.Partial {
		t.Errorf("downloaded catalog model: %+v", m0)
	}
	if m1.Path != "" || !m1.Partial || m1.Size != second.Size {
		t.Errorf("stopped download: %+v", m1)
	}
	if mine.Name != "mine" || mine.Catalog || mine.Path != filepath.Join(dir, "mine.gguf") {
		t.Errorf("own model: %+v", mine)
	}
}

func TestModelsWithoutAFolderListsTheCatalog(t *testing.T) {
	var out bytes.Buffer
	runModels([]string{"-models-dir", filepath.Join(t.TempDir(), "none")}, &out, &bytes.Buffer{})
	var got modelList
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Last != "" || len(got.Models) != len(tui.Catalog) || got.Models[0].Path != "" {
		t.Fatalf("%+v", got)
	}
}

func TestDownloadPrintsProgressThenThePath(t *testing.T) {
	dir := t.TempDir()
	model := tui.Catalog[0]
	fetch := func(ctx context.Context, req download.Request, progress download.Progress) (string, error) {
		if req.URL != model.URL || req.Dir != dir || req.FileName != model.File {
			t.Errorf("request %+v", req)
		}
		progress(0, 10)
		download.ReportStatus(ctx, "resuming")
		progress(6, 10) // too soon after the last one: not printed
		progress(10, 10)
		download.ReportStatus(ctx, "") // the resume worked
		return filepath.Join(dir, model.File), nil
	}
	var out, errOut bytes.Buffer
	if code := runDownload(context.Background(), []string{"-models-dir", dir, model.File}, &out, &errOut, fetch); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	path, _ := json.Marshal(filepath.Join(dir, model.File)) // Windows paths have \ to escape
	want := `{"done":0,"total":10}
{"status":"resuming"}
{"done":10,"total":10}
{"status":""}
{"path":` + string(path) + `}
`
	if out.String() != want {
		t.Fatalf("got\n%s\nwant\n%s", out.String(), want)
	}
}

func TestDownloadOnlyFetchesCatalogModels(t *testing.T) {
	fetch := func(context.Context, download.Request, download.Progress) (string, error) {
		t.Fatal("fetched")
		return "", nil
	}
	var errOut bytes.Buffer
	if code := runDownload(context.Background(), []string{"../../etc/x.gguf"}, &bytes.Buffer{}, &errOut, fetch); code != 2 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(errOut.String(), "not in the catalog") {
		t.Fatal(errOut.String())
	}
}

func TestDownloadStoppedOrFailed(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	stopped := func(ctx context.Context, _ download.Request, _ download.Progress) (string, error) {
		cancel()
		return "", ctx.Err()
	}
	var errOut bytes.Buffer
	if code := runDownload(ctx, []string{tui.Catalog[0].File}, &bytes.Buffer{}, &errOut, stopped); code != exitStopped ||
		!strings.Contains(errOut.String(), "resumes") {
		t.Fatalf("stopped: code %d, %s", code, errOut.String())
	}
	failed := func(context.Context, download.Request, download.Progress) (string, error) {
		return "", errors.New("HTTP 404")
	}
	errOut.Reset()
	if code := runDownload(context.Background(), []string{tui.Catalog[0].File}, &bytes.Buffer{}, &errOut, failed); code != 1 ||
		!strings.Contains(errOut.String(), "download failed: HTTP 404") {
		t.Fatalf("failed: code %d, %s", code, errOut.String())
	}
}
