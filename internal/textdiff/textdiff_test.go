package textdiff

import (
	"strings"
	"testing"
	"time"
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

func TestChangeRatioShortRewritesAndNumbers(t *testing.T) {
	if r := ChangeRatio("Yes please", "No thanks"); r <= 0.3 {
		t.Errorf("short rewrite: ratio %v, want over 0.3", r)
	}
	if r := ChangeRatio("saw cat", "I saw a cat"); r > 0.3 {
		t.Errorf("two added words in a short text: ratio %v, want at most 0.3", r)
	}
	if r := ChangeRatio("Send 1000 units", "Send 9000 units"); r == 0 {
		t.Error("a changed number counted as a typo fix")
	}
}

func TestLongTokenIsComparedQuickly(t *testing.T) {
	a := strings.Repeat("x", 32<<10)
	b := a[:len(a)-1] + "y"
	start := time.Now()
	if similar(a, b) {
		t.Error("a 32 KB token counted as a typo fix")
	}
	if d := time.Since(start); d > 100*time.Millisecond {
		t.Errorf("comparing two long tokens took %v", d)
	}
}

func TestMeaningChange(t *testing.T) {
	cases := []struct {
		a, b, want string
	}{
		{"Send 1000 units", "Send 9000 units", "changes a number"},
		{"Send 1000 units", "Send 1,000 units", "changes a number"},
		{"Send 1000 units", "Send units", "changes a number"},
		{"I can come", "I can't come", "adds or removes a negation"},
		{"I do not know", "I do know", "adds or removes a negation"},
		{"Keep teh door locked", "Keep the door locked", ""},
		{"i dont know", "I don't know.", ""},
		{"we cant go", "We can't go.", ""},
		{"Call me at 5 pm", "Call me at 5 p.m.", ""},
		{"Keep the door locked", "Keep the door unlocked", "turns a word into its opposite"},
		{"I go to the shop", "I go into the shop", ""},
		{"I need to stall the app first", "I need to install the app first.", ""},
		{"It is side the box", "It is inside the box.", ""},
	}
	for _, c := range cases {
		if got := MeaningChange(c.a, c.b); got != c.want {
			t.Errorf("MeaningChange(%q, %q) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}

func TestOppositeIsNotATypo(t *testing.T) {
	for _, c := range [][2]string{{"locked", "unlocked"}, {"possible", "impossible"}, {"agree", "disagree"}} {
		if similar(c[0], c[1]) {
			t.Errorf("%q and %q count as a typo fix", c[0], c[1])
		}
	}
	if r := ChangeRatio("Keep the door locked", "Keep the door unlocked"); r < 0.25 {
		t.Errorf("locked to unlocked scores %.2f", r)
	}
}

// Answers from real models to short texts. The server keeps the original
// when the ratio is over 0.3.
func TestChangeRatioOfShortGrammarFixes(t *testing.T) {
	for _, c := range [][2]string{
		{"this are test number 4, its go well", "This is test number 4, it's going well."},
		{"she dont has time today", "She doesn't have time today."},
		{"i buyed new phone", "I bought a new phone."},
		{"we can to meet at monday", "We can meet on Monday."},
	} {
		if r := ChangeRatio(c[0], c[1]); r > 0.3 {
			t.Errorf("fix %q to %q: ratio %.2f, want at most 0.3", c[0], c[1], r)
		}
	}
	for _, c := range [][2]string{
		{"fly from Rome to Oslo", "fly to Rome from Oslo"},
		{"i think is better wait", "Waiting would be a wiser choice."},
		{"please check it and say me", "Kindly review and let us know."},
	} {
		if r := ChangeRatio(c[0], c[1]); r <= 0.3 {
			t.Errorf("rewrite %q to %q: ratio %.2f, want over 0.3", c[0], c[1], r)
		}
	}
}

func TestSameWordForm(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"is", "are", true}, {"go", "going", true}, {"make", "making", true}, {"Its", "it's", true},
		{"tests", "test", true}, {"dont", "doesn't", true},
		{"is", "was", false}, {"from", "to", false}, {"a", "as", false}, {"be", "bed", false}, {"can", "will", false},
	} {
		if got := sameWordForm(c.a, c.b); got != c.want {
			t.Errorf("sameWordForm(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestEdits(t *testing.T) {
	got := Edits("i has question about  invoice\nthanks", "I have a question about the invoice.\n\nThanks")
	want := []string{`"i" → "I"`, `"has" → "have"`, `added "a"`, `added "the"`, `"thanks" → ". Thanks"`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("Edits = %q\nwant    %q", got, want)
	}
	// A rewritten phrase is one change, and the typo fixes around it stay apart.
	got = Edits("i think there is some numbers which doesnt look right", "I think some of the numbers don't look right.")
	want = []string{`"i" → "I"`, `"there is some numbers which doesnt" → "some of the numbers don't"`, `added "."`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("Edits = %q\nwant    %q", got, want)
	}
	if got := Edits("i buyed new phone", "I bought a new phone."); len(got) != 4 {
		t.Errorf("fixes of single words: %q", got)
	}
	if got := Edits("same", "same"); got != nil {
		t.Errorf("no change: %q", got)
	}
}

func TestTone(t *testing.T) {
	casual := "hey can u send it asap, i can't find it lol"
	formal := "I would like to kindly ask you to send it as soon as possible."
	if a, b := Tone(casual), Tone(formal); a >= ToneSteps/2 || b <= ToneSteps/2 {
		t.Errorf("Tone(casual) = %d, Tone(formal) = %d", a, b)
	}
	if got := Tone("The report is in the shared folder."); got != ToneSteps/2 {
		t.Errorf("neutral text: %d", got)
	}
	if got := Tone(strings.Repeat("lol ", 20)); got != 0 {
		t.Errorf("very casual: %d", got)
	}
	if Informal("great 🎉") != 1 || WordCount("it's two words") != 3 {
		t.Error("Informal or WordCount")
	}
}
