package tui

import (
	"fmt"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/olecve/proofbridge/internal/textdiff"
)

// ANSI 16-color palette numbers, so the UI follows the terminal's theme.
var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("4"))
	boldStyle   = lipgloss.NewStyle().Bold(true)
	dimStyle    = lipgloss.NewStyle().Faint(true)
	cursorStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("4"))
	okStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	warnStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	addrStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	keyStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("7"))
	// Removed words in the original and added words in the new text.
	delStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("1"))
	insStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("2"))
)

// keyBar renders "key label" pairs on one line, cut to width.
func keyBar(width int, pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, keyStyle.Render(" "+pairs[i]+" ")+" "+pairs[i+1])
	}
	return cut(strings.Join(parts, "  "), width)
}

// cut shortens a styled line to width cells.
func cut(s string, width int) string {
	if width <= 0 {
		return s
	}
	return ansi.Truncate(s, width, "…")
}

// renderSide shows one side of a diff: with textdiff.Delete, the original
// text with its removed words highlighted; with textdiff.Insert, the new text
// with its added words highlighted.
func renderSide(chunks []textdiff.Chunk, side textdiff.Op) string {
	st := insStyle
	if side == textdiff.Delete {
		st = delStyle
	}
	var b strings.Builder
	for _, c := range chunks {
		switch c.Op {
		case textdiff.Equal:
			b.WriteString(c.Text)
		case side:
			b.WriteString(highlight(st, c.Text))
		}
	}
	return b.String()
}

var nonSpace = regexp.MustCompile(`\S+`)

// highlight styles each run of non-space characters in s, so the highlight
// never covers a line break or the spaces around a word. A change that is
// only spaces shows as a highlighted "·".
func highlight(st lipgloss.Style, s string) string {
	if strings.TrimSpace(s) == "" {
		return st.Render("·")
	}
	return nonSpace.ReplaceAllStringFunc(s, func(w string) string { return st.Render(w) })
}

// wrap breaks styled text into lines of at most width cells.
func wrap(s string, width int) []string {
	if width <= 0 {
		return strings.Split(s, "\n")
	}
	return strings.Split(ansi.Wrap(s, width, ""), "\n")
}

// bar draws done of total as a bar width cells wide.
func bar(done, total int64, width int) string {
	if total <= 0 {
		return strings.Repeat("░", width)
	}
	filled := int(min(int64(width)*done/total, int64(width)))
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

// humanSize shows two decimals for GB, so download progress past 1 GB
// moves visibly.
func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", n>>10)
}
