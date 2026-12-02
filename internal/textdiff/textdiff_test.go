package textdiff

import (
	"strings"
	"testing"
)

func render(chunks []Chunk) string {
	var b strings.Builder
	for _, c := range chunks {
		switch c.Op {
		case Equal:
			b.WriteString(c.Text)
		case Delete:
			b.WriteString("[-" + c.Text + "-]")
		case Insert:
			b.WriteString("{+" + c.Text + "+}")
		}
	}
	return b.String()
}

func TestWords(t *testing.T) {
	cases := []struct{ a, b, want string }{
		{"same text", "same text", "same text"},
		{"i saw cat.", "I saw a cat.", "[-i-]{+I+} saw{+ a+} cat."},
		{"teh cat sat", "the cat sat", "[-teh-]{+the+} cat sat"},
		{"", "new", "{+new+}"},
		{"old", "", "[-old-]"},
	}
	for _, c := range cases {
		if got := render(Words(c.a, c.b)); got != c.want {
			t.Errorf("Words(%q, %q) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}

func TestWordsRebuildsBothTexts(t *testing.T) {
	a := "We was going to the the store, and buyed some apple."
	b := "We were going to the store and bought some apples."
	var ra, rb strings.Builder
	for _, c := range Words(a, b) {
		if c.Op != Insert {
			ra.WriteString(c.Text)
		}
		if c.Op != Delete {
			rb.WriteString(c.Text)
		}
	}
	if ra.String() != a || rb.String() != b {
		t.Errorf("chunks rebuild %q / %q", ra.String(), rb.String())
	}
}

func TestChangeRatio(t *testing.T) {
	if r := ChangeRatio("same", "same"); r != 0 {
		t.Errorf("no change: %v", r)
	}
	small := ChangeRatio("I went to store yesterday and bought new phone for my sister.",
		"I went to the store yesterday and bought a new phone for my sister.")
	if small > 0.15 {
		t.Errorf("two added articles: ratio %v, want small", small)
	}
	if r := ChangeRatio("i will recieve teh parcel", "I will receive the parcel"); r != 0 {
		t.Errorf("typo fixes only: ratio %v, want 0", r)
	}
	if r := ChangeRatio("teh cat", "the cat"); r > 0.15 {
		t.Errorf("short text with one typo: ratio %v, want small", r)
	}
	long := strings.Repeat("This is one sentence of a long text. ", 60)
	half := strings.Repeat("This is one sentence of a long text. ", 30)
	if r := ChangeRatio(long, half); r < 0.45 {
		t.Errorf("answer that drops half of the text: ratio %v, want about 0.5", r)
	}
	rewrite := ChangeRatio("I went to store yesterday and bought new phone for my sister.",
		"Yesterday my sibling received a brand new mobile device as a gift from me.")
	if rewrite < 0.6 {
		t.Errorf("rewrite: ratio %v, want large", rewrite)
	}
}

func TestSimilar(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"teh", "the", true}, {"i", "I", true}, {"recieve", "receive", true},
		{"definately", "definitely", true}, {"buyed", "bought", false},
		{"cat", "dog", false}, {"a", "the", false},
		{"not", "now", false}, {"in", "on", false}, {"it", "at", false}, {"ot", "to", true},
	} {
		if got := similar(c.a, c.b); got != c.want {
			t.Errorf("similar(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
