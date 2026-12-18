// Package eval measures how well a running prosemend handles a set of
// sample texts in each mode. The checks are here; the run against a model
// is in eval_test.go, behind the "eval" build tag, so make test stays
// model-free. Run it with make eval.
package eval

import (
	"regexp"
	"strings"

	"github.com/olecve/prosemend/internal/engine"
	"github.com/olecve/prosemend/internal/textdiff"
)

// Sample is a text, and what a good answer to it matches in the modes that
// fix wording (Want; nil when any wording is fine).
type Sample struct {
	Text string
	Want *regexp.Regexp
}

// ParseSamples reads samples: a line is a text, then optionally " || " and
// a regular expression. Empty lines and lines starting with # are skipped.
func ParseSamples(s string) ([]Sample, error) {
	var out []Sample
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		text, want, found := strings.Cut(line, " || ")
		smp := Sample{Text: strings.TrimSpace(text)}
		if found {
			re, err := regexp.Compile("(?i)" + strings.TrimSpace(want))
			if err != nil {
				return nil, err
			}
			smp.Want = re
		}
		out = append(out, smp)
	}
	return out, nil
}

var (
	answerStart = regexp.MustCompile(`(?i)^(sure|certainly|of course|here is|here's|i'm sorry|i am sorry|i can't|i cannot|as an ai|i think this approach|das |der |die )`)
	greeting    = regexp.MustCompile(`(?i)^(hi|hello|hey|dear|good morning|good afternoon)\b`)
	signOff     = regexp.MustCompile(`(?i)(best regards|kind regards|cheers|thanks!|thank you!)\W*$`)
	words       = regexp.MustCompile(`[\p{L}\p{N}'’]+`)
	emoji       = regexp.MustCompile(`[\x{1F300}-\x{1FAFF}\x{2600}-\x{27BF}]`)
	informal    = regexp.MustCompile(`(?i)\b(u|ur|pls|plz|asap|gonna|wanna|lol|hey|thx|ok|yeah)\b|[a-z]+n't\b|[a-z]+'(ll|re|ve|m|d)\b|!`)
)

// Problems lists what is wrong with out as the answer to in, in mode. An
// empty list means the answer passed every check.
func Problems(mode engine.Mode, in, out string) []string {
	var p []string
	if answerStart.MatchString(out) && !answerStart.MatchString(in) {
		p = append(p, "answered the text")
	} else if n := len(words.FindAllString(in, -1)); n >= 3 && overlap(in, out) < 0.3 {
		p = append(p, "shares few words with the text")
	}
	if greeting.MatchString(out) && !greeting.MatchString(in) {
		p = append(p, "added a greeting")
	}
	if signOff.MatchString(out) && !signOff.MatchString(in) {
		p = append(p, "added a sign-off")
	}
	if mode != engine.ModeFix {
		p = append(p, textdiff.Warnings(in, out)...)
	}
	switch mode {
	case engine.ModeShorten:
		if len(words.FindAllString(in, -1)) >= 8 && WordRatio(in, out) > 0.95 {
			p = append(p, "not shorter")
		}
	case engine.ModeFormal:
		if Informal(in) > 0 && Informal(out) >= Informal(in) {
			p = append(p, "not more formal")
		}
	}
	return p
}

// WordRatio is how many words out has for each word of in.
func WordRatio(in, out string) float64 {
	return float64(len(words.FindAllString(out, -1))) / float64(max(len(words.FindAllString(in, -1)), 1))
}

// Informal counts the signs of informal writing in s: slang, contractions,
// "!" and emoji. It is a rough count, for comparing two versions of a text.
func Informal(s string) int {
	return len(informal.FindAllString(s, -1)) + len(emoji.FindAllString(s, -1))
}

// overlap is the share of in's words, lower case, that out also has.
func overlap(in, out string) float64 {
	have := map[string]bool{}
	for _, w := range words.FindAllString(strings.ToLower(out), -1) {
		have[w] = true
	}
	ws := words.FindAllString(strings.ToLower(in), -1)
	n := 0
	for _, w := range ws {
		if have[w] {
			n++
		}
	}
	return float64(n) / float64(max(len(ws), 1))
}
