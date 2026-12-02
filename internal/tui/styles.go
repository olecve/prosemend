package tui

import (
	"fmt"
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
	delStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Strikethrough(true)
	insStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Underline(true)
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

// renderDiff shows deletions struck through in red and insertions
// underlined in green.
func renderDiff(chunks []textdiff.Chunk) string {
	var b strings.Builder
	for _, c := range chunks {
		switch c.Op {
		case textdiff.Equal:
			b.WriteString(c.Text)
		case textdiff.Delete:
			b.WriteString(styleRuns(delStyle, c.Text))
		case textdiff.Insert:
			b.WriteString(styleRuns(insStyle, c.Text))
		}
	}
	return b.String()
}

// styleRuns styles each line of s separately, so a style never spans a
// line break.
func styleRuns(st lipgloss.Style, s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = st.Render(l)
		}
	}
	return strings.Join(lines, "\n")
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
