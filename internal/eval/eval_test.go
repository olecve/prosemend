//go:build eval

package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/olecve/prosemend/internal/client"
	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/textdiff"
)

// TestEval sends every sample through every mode of a running prosemend and
// prints what passed. It never fails: it measures. Settings:
//
//	PROSEMEND_URL        the server (default http://127.0.0.1:8090)
//	PROSEMEND_EVAL_MODES modes to run, comma-separated (default all built-in)
//	PROSEMEND_EVAL_OUT   a JSON file for the answers, to compare two runs
func TestEval(t *testing.T) {
	samples, clean := readSamples(t, "testdata/samples.txt"), readSamples(t, "testdata/clean.txt")
	url := os.Getenv("PROSEMEND_URL")
	if url == "" {
		url = client.DefaultURL
	}
	modes := engine.BuiltinModes
	if s := os.Getenv("PROSEMEND_EVAL_MODES"); s != "" {
		modes = nil
		for _, m := range strings.Split(s, ",") {
			modes = append(modes, engine.Mode(strings.TrimSpace(m)))
		}
	}

	type answer struct {
		Mode     engine.Mode `json:"mode"`
		Text     string      `json:"text"`
		Answer   string      `json:"answer"`
		Problems []string    `json:"problems,omitempty"`
		Want     *bool       `json:"want,omitempty"`
	}
	var answers []answer
	// ask sends a sample through mode, keeps the answer and returns its problems.
	ask := func(mode engine.Mode, s Sample) (answer, bool) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		resp, err := client.Correct(ctx, url, mode, s.Text)
		cancel()
		if err != nil {
			t.Fatalf("%s %q: %v", mode, s.Text, err)
		}
		a := answer{Mode: mode, Text: s.Text, Answer: resp.Text, Problems: Problems(mode, s.Text, resp.Text)}
		if s.Want != nil {
			ok := s.Want.MatchString(resp.Text)
			a.Want = &ok
		}
		if len(a.Problems) > 0 {
			t.Logf("%-8s %q\n           → %q\n           %s", mode, s.Text, resp.Text, strings.Join(a.Problems, "; "))
		}
		answers = append(answers, a)
		return a, resp.Rejected
	}
	var summary []string
	for _, mode := range modes {
		passed, wanted, hits, refused := 0, 0, 0, 0
		var ratio, length float64
		for _, s := range samples {
			a, rejected := ask(mode, s)
			if rejected {
				refused++
			}
			if a.Want != nil {
				wanted++
				if *a.Want {
					hits++
				}
			}
			if len(a.Problems) == 0 {
				passed++
			}
			ratio += textdiff.ChangeRatio(s.Text, a.Answer)
			length += WordRatio(s.Text, a.Answer)
		}
		// A correct text shows whether a mode does its job beyond fixing
		// mistakes: the s, g and t keys send results, which are correct.
		cleanPassed, changed, shorter := 0, 0, 0
		for _, s := range clean {
			a, _ := ask(mode, s)
			if len(a.Problems) == 0 {
				cleanPassed++
			}
			if quotes.Replace(a.Answer) != quotes.Replace(s.Text) {
				changed++
			}
			if textdiff.WordCount(a.Answer) < textdiff.WordCount(s.Text) {
				shorter++
			}
		}
		n := float64(len(samples))
		summary = append(summary, fmt.Sprintf("%-8s passed %2d/%d  wording fixed %2d/%d  refused %2d  changed %.2f  length %.2f  |  correct texts: passed %2d/%d  changed %2d  shorter %2d",
			mode, passed, len(samples), hits, wanted, refused, ratio/n, length/n, cleanPassed, len(clean), changed, shorter))
	}
	t.Log("\n" + strings.Join(summary, "\n"))
	if path := os.Getenv("PROSEMEND_EVAL_OUT"); path != "" {
		b, _ := json.MarshalIndent(answers, "", "  ")
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Error(err)
		}
	}
}

func readSamples(t *testing.T, path string) []Sample {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	samples, err := ParseSamples(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	return samples
}

// quotes makes curly quotes straight: models change them on their own.
var quotes = strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`)
