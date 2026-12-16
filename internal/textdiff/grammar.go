package textdiff

import (
	"slices"
	"strings"
)

var articles = map[string]bool{"a": true, "an": true, "the": true}

// wordForms are English words that a grammar fix swaps for each other.
// Present and past stay apart, and so do "from" and "to": those swaps change
// what the text says.
var wordForms = [][]string{
	{"am", "is", "are"}, {"was", "were"}, {"has", "have"}, {"do", "does"},
	{"isnt", "arent"}, {"wasnt", "werent"}, {"hasnt", "havent"}, {"dont", "doesnt"},
	{"a", "an", "the"}, {"in", "on", "at"}, {"this", "these"}, {"that", "those"},
	{"its", "it"}, {"your", "youre"}, {"there", "their", "theyre"},
}

var endings = []string{"s", "es", "d", "ed", "ing"}

// sameWordForm reports whether a and b are forms of one word: a pair from
// wordForms, the same letters with another apostrophe ("its" and "it's"), or
// a word and its regular ending ("go" and "going").
func sameWordForm(a, b string) bool {
	a, b = plain(a), plain(b)
	if a == b {
		return true
	}
	for _, forms := range wordForms {
		if slices.Contains(forms, a) && slices.Contains(forms, b) {
			return true
		}
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	// A short word with an ending is mostly another word: "a" and "as", "be"
	// and "bed".
	return (len(a) >= 3 || a == "go") && slices.ContainsFunc(endings, func(end string) bool {
		return b == a+end || (end == "ing" && b == strings.TrimSuffix(a, "e")+end)
	})
}

func plain(w string) string {
	return strings.ToLower(strings.NewReplacer("'", "", "’", "").Replace(w))
}
