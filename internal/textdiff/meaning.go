package textdiff

import (
	"regexp"
	"slices"
	"strings"
)

// MeaningChange reports how b changes the meaning of a in a way that a few
// changed words can hide from ChangeRatio, or "" when it does not: a changed
// number ("1000" to "9000"), an added or removed negation ("can" to
// "can't"), or a word turned into its opposite ("locked" to "unlocked"). A
// fix must not make any of them.
func MeaningChange(a, b string) string {
	if !slices.Equal(numbers(a), numbers(b)) {
		return "changes a number"
	}
	if negations(a) != negations(b) {
		return "adds or removes a negation"
	}
	if hasOpposite(a, b) {
		return "turns a word into its opposite"
	}
	return ""
}

// hasOpposite reports whether a word of a is replaced by its opposite in b.
func hasOpposite(a, b string) bool {
	chunks := Words(a, b)
	for i := 0; i+1 < len(chunks); i++ {
		if chunks[i].Op != Delete || chunks[i+1].Op != Insert {
			continue
		}
		dw, iw := wordRE.FindAllString(chunks[i].Text, -1), wordRE.FindAllString(chunks[i+1].Text, -1)
		for j := range min(len(dw), len(iw)) {
			// Short words are not opposites: "to" and "into".
			if min(len(dw[j]), len(iw[j])) >= 4 && isOpposite(strings.ToLower(dw[j]), strings.ToLower(iw[j])) {
				return true
			}
		}
	}
	return false
}

var numberRE = regexp.MustCompile(`\p{N}+`)

// numbers lists the digit runs of s in order. "1,000" and "1 000" give
// "1" and "000", so the separators may change but not the digits.
func numbers(s string) []string { return numberRE.FindAllString(s, -1) }

var negationWords = map[string]bool{
	"not": true, "no": true, "never": true, "nor": true, "neither": true, "none": true, "nobody": true,
	"nothing": true, "nowhere": true, "cannot": true, "without": true,
}

// negatedVerbs are the words before "n't", apostrophe or not: "dont" and
// "don't" both count, so adding the apostrophe is a typo fix.
var negatedVerbs = map[string]bool{
	"do": true, "does": true, "did": true, "is": true, "are": true, "was": true, "were": true, "has": true,
	"have": true, "had": true, "ca": true, "can": true, "could": true, "wo": true, "would": true, "should": true,
	"must": true, "need": true, "might": true, "sha": true, "ai": true, "dare": true,
}

// negations counts the negation words of s.
func negations(s string) int {
	n := 0
	for _, w := range wordRE.FindAllString(s, -1) {
		w = strings.ToLower(strings.NewReplacer("'", "", "’", "").Replace(w))
		if negationWords[w] || (strings.HasSuffix(w, "nt") && negatedVerbs[strings.TrimSuffix(w, "nt")]) {
			n++
		}
	}
	return n
}

// opposites are the prefixes that turn a word into its opposite: "locked"
// and "unlocked" are a few letters apart, but not a typo fix.
var opposites = []string{"un", "in", "im", "il", "ir", "dis", "non", "mis"}

// isOpposite reports whether one of a and b is the other with an opposite
// prefix. Both are lower case.
func isOpposite(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	for _, p := range opposites {
		if b == p+a {
			return true
		}
	}
	return false
}
