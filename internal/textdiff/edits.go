package textdiff

import (
	"strconv"
	"strings"
)

// maxEditText bounds one change in Edits, so a rewritten paragraph does
// not fill the list.
const maxEditText = 80

// maxGapWords is the most kept words between two changes that Edits shows as
// one change, when neither is a simple one.
const maxGapWords = 2

// edit is one change: the text it removed and the text it added, and the kept
// text before the next change.
type edit struct{ del, ins, gap string }

// Edits describes each change from a to b on one line: `"teh" → "the"`,
// `added "a"`, `removed "about"`. Changes of spaces and line breaks only
// are left out, and line breaks show as spaces.
//
// A rewrite matches unrelated words in a word diff: "there is some numbers"
// to "some of the numbers" gives "there" → "some" and "is" → "of". So
// changes close together that are not a fix of one word, or one added or
// removed word, show as one change of the whole phrase.
func Edits(a, b string) []string {
	var edits []edit
	for _, c := range Words(a, b) {
		n := len(edits)
		switch {
		case c.Op == Equal && n > 0:
			edits[n-1].gap += c.Text
		case c.Op == Equal:
		case n > 0 && edits[n-1].gap == "" && c.Op == Insert:
			edits[n-1].ins += c.Text
		case c.Op == Delete:
			edits = append(edits, edit{del: c.Text})
		default:
			edits = append(edits, edit{ins: c.Text})
		}
	}
	for i := 0; i+1 < len(edits); {
		e, next := edits[i], edits[i+1]
		if countWords(e.gap) > maxGapWords || e.simple() || next.simple() {
			i++
			continue
		}
		edits[i] = edit{del: e.del + e.gap + next.del, ins: e.ins + e.gap + next.ins, gap: next.gap}
		edits = append(edits[:i+1], edits[i+2:]...)
	}
	var out []string
	for _, e := range edits {
		del, ins := strings.TrimSpace(e.del), strings.TrimSpace(e.ins)
		switch {
		case del == "" && ins == "":
		case del == "":
			out = append(out, "added "+quote(ins))
		case ins == "":
			out = append(out, "removed "+quote(del))
		default:
			out = append(out, quote(del)+" → "+quote(ins))
		}
	}
	return out
}

// simple reports whether e fixes one word, or adds or removes one word or a
// punctuation mark: a change that makes sense alone.
func (e edit) simple() bool {
	dw, iw := wordRE.FindAllString(e.del, -1), wordRE.FindAllString(e.ins, -1)
	switch {
	case len(dw) == 1 && len(iw) == 1:
		return similar(dw[0], iw[0]) || sameWordForm(dw[0], iw[0])
	default:
		return len(dw)+len(iw) <= 1
	}
}

// quote shows s in quotes, on one line.
func quote(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxEditText {
		s = string(r[:maxEditText]) + "…"
	}
	return strconv.Quote(s)
}
