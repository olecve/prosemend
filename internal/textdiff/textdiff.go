// Package textdiff compares two texts word by word, to show a correction and
// to measure how much of the text it changed.
package textdiff

import (
	"regexp"
	"slices"
	"strings"
)

// Op is what a Chunk does.
type Op int

const (
	Equal Op = iota
	Insert
	Delete
)

// Chunk is a run of text that is kept, inserted or deleted.
type Chunk struct {
	Op   Op
	Text string
}

// tokenRE splits text into words, runs of whitespace, and single other
// characters, so "cat," and "cat" share the word token.
var tokenRE = regexp.MustCompile(`[\p{L}\p{N}'’]+|\s+|.`)

func tokens(s string) []string { return tokenRE.FindAllString(s, -1) }

// maxCells bounds the LCS table. Longer texts get a whole-text replace,
// which is still a correct diff, only a coarse one.
const maxCells = 4_000_000

// Words returns the chunks that turn a into b.
func Words(a, b string) []Chunk {
	ta, tb := tokens(a), tokens(b)
	// Trim the common prefix and suffix; most corrections touch little.
	pre := 0
	for pre < len(ta) && pre < len(tb) && ta[pre] == tb[pre] {
		pre++
	}
	suf := 0
	for suf < len(ta)-pre && suf < len(tb)-pre && ta[len(ta)-1-suf] == tb[len(tb)-1-suf] {
		suf++
	}
	var out []Chunk
	add := func(op Op, s string) {
		if s == "" {
			return
		}
		if n := len(out); n > 0 && out[n-1].Op == op {
			out[n-1].Text += s
			return
		}
		out = append(out, Chunk{op, s})
	}
	add(Equal, strings.Join(ta[:pre], ""))
	ma, mb := ta[pre:len(ta)-suf], tb[pre:len(tb)-suf]
	if (len(ma)+1)*(len(mb)+1) > maxCells {
		add(Delete, strings.Join(ma, ""))
		add(Insert, strings.Join(mb, ""))
	} else {
		for _, c := range lcs(ma, mb) {
			add(c.Op, c.Text)
		}
	}
	add(Equal, strings.Join(ta[len(ta)-suf:], ""))
	return out
}

// lcs diffs two token lists with the classic longest common subsequence
// table. Deletions come before insertions at each change.
func lcs(a, b []string) []Chunk {
	n, m := len(a), len(b)
	table := make([][]int32, n+1)
	for i := range table {
		table[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				table[i][j] = table[i+1][j+1] + 1
			} else {
				table[i][j] = max(table[i+1][j], table[i][j+1])
			}
		}
	}
	var out []Chunk
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			out = append(out, Chunk{Equal, a[i]})
			i++
			j++
		case j == m || (i < n && table[i+1][j] >= table[i][j+1]):
			out = append(out, Chunk{Delete, a[i]})
			i++
		default:
			out = append(out, Chunk{Insert, b[j]})
			j++
		}
	}
	return out
}

// Changes counts the words deleted and inserted by chunks. Whitespace and
// punctuation do not count.
func Changes(chunks []Chunk) (deleted, inserted int) {
	for _, c := range chunks {
		switch c.Op {
		case Delete:
			deleted += countWords(c.Text)
		case Insert:
			inserted += countWords(c.Text)
		}
	}
	return deleted, inserted
}

var wordRE = regexp.MustCompile(`[\p{L}\p{N}'’]+`)

func countWords(s string) int { return len(wordRE.FindAllStringIndex(s, -1)) }

// minWords keeps very short texts from looking rewritten when one article
// is added: "saw cat" to "I saw a cat". It is small, so that a short text
// replaced by another ("Yes please" to "No thanks") still counts as a
// rewrite. Typo fixes do not count at all (see similar).
const minWords = 4

// ChangeRatio is how much of a was rewritten on the way to b: 0 for no
// change, about 1 for a full rewrite. An added word counts as one change; a
// removed or replaced word counts as two, so an answer that drops half of
// the text scores as high as one that rewrites half of it. A word replaced
// by a similar spelling ("teh" to "the", "i" to "I") is a typo fix, not a
// rewrite, and does not count. Nor does an added article, which is what fix
// mode is for. Another form of the same word ("go" to "going", "is" to
// "are") counts as one: correct fixes of short texts are full of them.
func ChangeRatio(a, b string) float64 {
	chunks := Words(a, b)
	changes := 0
	for i := 0; i < len(chunks); i++ {
		c := chunks[i]
		switch {
		case c.Op == Delete && i+1 < len(chunks) && chunks[i+1].Op == Insert:
			changes += pairChanges(c.Text, chunks[i+1].Text)
			i++
		case c.Op == Delete:
			changes += 2 * countWords(c.Text)
		case c.Op == Insert:
			changes += pairChanges("", c.Text)
		}
	}
	return float64(changes) / float64(2*max(countWords(a), minWords))
}

// pairChanges counts the changes of a deletion followed by an insertion,
// matching words by position. Words replaced count two each, other forms of
// the same word one, typo fixes none, extra deleted words two, extra inserted
// words one, and extra inserted articles none.
func pairChanges(del, ins string) int {
	dw, iw := wordRE.FindAllString(del, -1), wordRE.FindAllString(ins, -1)
	for i := 0; len(iw) > len(dw) && i < len(iw); {
		if articles[strings.ToLower(iw[i])] {
			iw = slices.Delete(iw, i, i+1)
		} else {
			i++
		}
	}
	paired := min(len(dw), len(iw))
	changes := 2*(len(dw)-paired) + (len(iw) - paired)
	for i := range paired {
		switch {
		case similar(dw[i], iw[i]):
		case sameWordForm(dw[i], iw[i]):
			changes++
		default:
			changes += 2
		}
	}
	return changes
}

// similar reports whether b is a's spelling fix: the same word ignoring
// case, or a few letters apart. Short words are different words after one
// changed letter ("not" and "now"), so for them only swapped letters
// ("teh") count.
func similar(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	if a == b {
		return true
	}
	// A changed number changes the meaning: 1000 and 9000 are not a typo.
	if strings.ContainsAny(a+b, "0123456789") {
		return false
	}
	if isOpposite(a, b) {
		return false
	}
	ra, rb := []rune(a), []rune(b)
	// Real words are short. A very long token is compared exactly, which
	// also bounds editDistance's table (its size is len(a) x len(b)).
	if len(ra) > maxTypoWord || len(rb) > maxTypoWord {
		return false
	}
	if min(len(ra), len(rb)) < 4 {
		return len(ra) == len(rb) && isSwap(ra, rb)
	}
	return editDistance(ra, rb) <= max(min(len(ra), len(rb))/3, 1)
}

// maxTypoWord is the longest word, in letters, that can count as a typo
// fix.
const maxTypoWord = 40

// isSwap reports whether b is a with two neighbor letters swapped.
func isSwap(a, b []rune) bool {
	diff := []int{}
	for i := range a {
		if a[i] != b[i] {
			diff = append(diff, i)
		}
	}
	return len(diff) == 2 && diff[1] == diff[0]+1 && a[diff[0]] == b[diff[1]] && a[diff[1]] == b[diff[0]]
}

// editDistance is the optimal string alignment distance: insertions,
// deletions, substitutions and swaps of two neighbor letters ("teh") each
// cost one.
func editDistance(a, b []rune) int {
	d := make([][]int, len(a)+1)
	for i := range d {
		d[i] = make([]int, len(b)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(a)][len(b)]
}
