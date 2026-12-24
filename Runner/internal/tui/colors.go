package tui

import (
	"charm.land/lipgloss/v2"
)

// The TUI uses only the terminal's own 16 colors and its default text and background, so it follows
// whatever theme the terminal has, light or dark. Softer text is faint rather than bright black,
// which some themes set to nearly their background.
var (
	plain  = lipgloss.NewStyle()
	bold   = plain.Bold(true)
	faint  = plain.Faint(true)
	red    = plain.Foreground(lipgloss.Red)
	green  = plain.Foreground(lipgloss.Green)
	yellow = plain.Foreground(lipgloss.Yellow)
	blue   = plain.Foreground(lipgloss.Blue)
	cyan   = plain.Foreground(lipgloss.Cyan)

	// button is a choice that can be made, and chosenButton the one Return makes. Both are filled,
	// so neither reads as plain text.
	button       = plain.Reverse(true).Faint(true).Padding(0, 1)
	chosenButton = plain.Foreground(lipgloss.Blue).Reverse(true).Bold(true).Padding(0, 1)
)
