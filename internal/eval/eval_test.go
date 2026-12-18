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
	raw, err := os.ReadFile("testdata/samples.txt")
	if err != nil {
		t.Fatal(err)
	}
	samples, err := ParseSamples(string(raw))
	if err != nil {
		t.Fatal(err)
	}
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
	var summary []string
	for _, mode := range modes {
		passed, wanted, hits, refused := 0, 0, 0, 0
		var ratio, length float64
		for _, s := range samples {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			resp, err := client.Correct(ctx, url, mode, s.Text)
			cancel()
			if err != nil {
				t.Fatalf("%s %q: %v", mode, s.Text, err)
			}
			out := resp.Text
			if resp.Rejected {
				refused++
			}
			a := answer{Mode: mode, Text: s.Text, Answer: out, Problems: Problems(mode, s.Text, out)}
			if s.Want != nil {
				ok := s.Want.MatchString(out)
				a.Want = &ok
				wanted++
				if ok {
					hits++
				}
			}
			if len(a.Problems) == 0 {
				passed++
			} else {
				t.Logf("%-8s %q\n           → %q\n           %s", mode, s.Text, out, strings.Join(a.Problems, "; "))
			}
			ratio += textdiff.ChangeRatio(s.Text, out)
			length += WordRatio(s.Text, out)
			answers = append(answers, a)
		}
		n := float64(len(samples))
		summary = append(summary, fmt.Sprintf("%-8s passed %2d/%d  wording fixed %2d/%d  refused %2d  changed %.2f  length %.2f",
			mode, passed, len(samples), hits, wanted, refused, ratio/n, length/n))
	}
	t.Log("\n" + strings.Join(summary, "\n"))
	if path := os.Getenv("PROSEMEND_EVAL_OUT"); path != "" {
		b, _ := json.MarshalIndent(answers, "", "  ")
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Error(err)
		}
	}
}
