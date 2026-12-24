package tui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func blank(line string) bool { return strings.TrimSpace(ansi.Strip(line)) == "" }

// wrapped wraps text at words, and breaks a word longer than the width.
func wrapped(s string, width int) string { return ansi.Wrap(s, max(width, 1), "") }

// cut shortens a line to a width, with an ellipsis where it was cut.
func cut(s string, width int) string { return ansi.Truncate(s, max(width, 0), "…") }

// padded cuts a line to a width, or fills it to it with spaces.
func padded(s string, width int) string {
	s = cut(s, width)
	return s + strings.Repeat(" ", max(width-ansi.StringWidth(s), 0))
}

// spread puts left and right at the two ends of a line, cutting left short to keep right whole.
func spread(left, right string, width int) string {
	rightWidth := ansi.StringWidth(right)
	if rightWidth == 0 || rightWidth+4 > width {
		return padded(left, width)
	}
	return padded(left, width-rightWidth-1) + " " + right
}

// indented puts a prefix in front of each line.
func indented(s, prefix string) string {
	return prefix + strings.ReplaceAll(s, "\n", "\n"+prefix)
}

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// boxed puts text in a border, in yellow when it needs the person.
func boxed(text string, width int, needsYou bool) string {
	style := plain.Border(lipgloss.RoundedBorder()).Padding(0, 1).Width(width).BorderForeground(lipgloss.Blue)
	if needsYou {
		style = style.BorderForeground(lipgloss.Yellow)
	}
	return style.Render(text)
}
