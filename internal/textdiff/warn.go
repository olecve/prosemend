package textdiff

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Warnings lists what to check in b, a rewrite of a: numbers, currency
// signs, AM or PM, negations or the language are not the same. A rewrite may
// reorder and drop words, so this is looser than MeaningChange, and can be
// wrong both ways. The warnings never quote the text, so they can be logged.
func Warnings(a, b string) []string {
	var out []string
	if !sameNumbers(a, b) {
		out = append(out, "a number changed")
	}
	if !maps.Equal(set(currencyRE.FindAllString(a, -1)), set(currencyRE.FindAllString(b, -1))) {
		out = append(out, "a currency sign changed")
	}
	if !maps.Equal(dayHalves(a), dayHalves(b)) {
		out = append(out, "AM or PM changed")
	}
	if ea, eb, ok := englishShares(a, b); ok && (ea < 0.05 && eb >= 0.15 || eb < 0.05 && ea >= 0.15) {
		out = append(out, "the language may have changed")
	} else if negated(a) != negated(b) { // the negations are English only
		out = append(out, `a "not" was added or removed`)
	}
	return out
}

func set(items []string) map[string]bool {
	m := map[string]bool{}
	for _, s := range items {
		m[s] = true
	}
	return m
}

// numberWords are the numbers that a rewrite may spell out, or the reverse.
var numberWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}

// sameNumbers reports whether each number in digits in one text is in the
// other one, in digits or as a word.
func sameNumbers(a, b string) bool {
	return hasNumbers(a, b) && hasNumbers(b, a)
}

func hasNumbers(from, in string) bool {
	digits := set(numbers(in))
	words := set(wordRE.FindAllString(strings.ToLower(in), -1))
	for _, n := range numbers(from) {
		v, err := strconv.Atoi(n)
		spelled := err == nil && v < len(numberWords) && words[numberWords[v]]
		if !digits[n] && !spelled {
			return false
		}
	}
	return true
}

var (
	currencyRE = regexp.MustCompile(`\p{Sc}`)
	dayHalfRE  = regexp.MustCompile(`(?i)\d\s*([ap])\.?m\b`)
)

// dayHalves is which of AM and PM come after a number in s.
func dayHalves(s string) map[string]bool {
	m := map[string]bool{}
	for _, g := range dayHalfRE.FindAllStringSubmatch(s, -1) {
		m[strings.ToLower(g[1])] = true
	}
	return m
}

// negatedWords are what rewrites use for "not able", "not free" and "not
// enough".
var negatedWords = set([]string{"unable", "unavailable", "insufficient"})

// negated reports whether s has a negation.
func negated(s string) bool {
	return negations(s) > 0 || slices.ContainsFunc(wordRE.FindAllString(strings.ToLower(s), -1), func(w string) bool { return negatedWords[w] })
}

// englishWords are common in English and rare as words of other languages.
var englishWords = set(strings.Fields(`the to you of and it my this with are be your we that can could would will cannot
	should please when has have not but from our they there if as or was were what how`))

// englishShares is the share of common English words in each text. Not ok
// when a text is too short to tell.
func englishShares(a, b string) (ea, eb float64, ok bool) {
	share := func(s string) float64 {
		words := wordRE.FindAllString(strings.ToLower(s), -1)
		if len(words) < 8 {
			return -1
		}
		n := 0
		for _, w := range words {
			if englishWords[w] {
				n++
			}
		}
		return float64(n) / float64(len(words))
	}
	ea, eb = share(a), share(b)
	return ea, eb, ea >= 0 && eb >= 0
}
