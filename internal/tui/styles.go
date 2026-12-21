package tui

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/olecve/prosemend/internal/textdiff"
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
	// Reverse swaps the theme's own text and background colors, which are
	// readable together in every theme. A fixed pair like 0 on 7 is not.
	keyStyle = lipgloss.NewStyle().Bold(true).Reverse(true)
	// A chosen style: the accent color, reversed for the same reason.
	chosenStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("4")).Reverse(true)
	// A text just copied: green, reversed for the same reason.
	copiedStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("2")).Reverse(true)
	// Removed words in the original and added words in the new text. Struck
	// through and underlined too, for those who cannot tell red from green.
	// No background: light themes have a dark red and green, and black text
	// on them cannot be read.
	delStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("1")).Strikethrough(true)
	insStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("2")).Underline(true)
	// A box over the dashboard, like the model picker.
	overlayStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("4")).Padding(0, 1)
)

// keyBar renders "key label" pairs on one line. When they do not fit in
// width, it leaves out whole pairs from the end, but keeps the last one
// (quit or back) and the "?" help, so no pair is cut in half and the way out
// stays visible.
func keyBar(width int, pairs ...string) string {
	return styledKeyBar(width, func(k string) string { return keyStyle.Render(" "+k+" ") + " " }, func(s string) string { return s }, pairs...)
}

// quietKeyBar is a keyBar for keys that are always there: bold, not as
// chips, so the keys for the result stand out.
func quietKeyBar(width int, pairs ...string) string {
	return styledKeyBar(width, func(k string) string { return " " + boldStyle.Render(k) + "  " }, func(s string) string { return dimStyle.Render(s) }, pairs...)
}

func styledKeyBar(width int, key, label func(string) string, pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, key(pairs[i])+label(pairs[i+1]))
	}
	line := strings.Join(parts, "  ")
	for width > 0 && len(parts) > 1 && ansi.StringWidth(line) > width {
		drop := len(parts) - 2
		if pairs[2*drop] == "?" && drop > 0 {
			drop--
		}
		parts = slices.Delete(parts, drop, drop+1)
		pairs = slices.Delete(pairs, 2*drop, 2*drop+2)
		line = strings.Join(parts, "  ")
	}
	return cut(line, width)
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

// seconds shows how long something took: "562 ms" or "14.8 s".
func seconds(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1f s", d.Seconds())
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
