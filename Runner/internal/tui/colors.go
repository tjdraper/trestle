package tui

import (
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// role is what a color is for. Styles are made of roles, and the theme turns each into a color
// mixed from the terminal's own as a screen is printed, so nothing drawn has to be drawn again when
// the terminal's theme changes.
type role uint8

// Roles travel through the styles as indexed colors, which nothing else here uses.
const (
	roleDim role = iota + 200
	roleLine
	roleAccent
	roleNeedsYou
	roleFailed
	roleAdded
	roleKeyword
	roleString
	roleNumber
	roleName

	// The rest fill what's behind text.
	fillPrompt
	fillCode
	fillButton
	fillChosen
	fillSelected
	lastRole = fillSelected
	// fillPaper is white behind black text, whatever the theme, so it's never mixed.
	fillPaper = lastRole + 1
)

func (r role) isFill() bool { return r >= fillPrompt && r <= lastRole }

func (r role) color() ansi.IndexedColor { return ansi.IndexedColor(r) }

func textIn(r role) lipgloss.Style { return lipgloss.NewStyle().Foreground(r.color()) }

var (
	plain    = lipgloss.NewStyle()
	bold     = plain.Bold(true)
	dim      = textIn(roleDim)
	hairline = textIn(roleLine)
	accent   = textIn(roleAccent)
	// yellow is for what needs the person, red for what failed or was taken out, and green for what
	// was added.
	yellow = textIn(roleNeedsYou)
	red    = textIn(roleFailed)
	green  = textIn(roleAdded)
)

// The two halves of a cell that round off a fill's ends. A theme without fills draws them as
// brackets, or as the backticks around code.
const (
	edgeStart = "▐"
	edgeEnd   = "▌"
)

func chip(style lipgloss.Style, fill role, text string) string {
	edge := textIn(fill)
	return edge.Render(edgeStart) + onFill(style.Render(text), fill, ansi.StringWidth(text)) + edge.Render(edgeEnd)
}

// button is something to press, and chosenButton the one that's chosen, or that Return presses.
func button(text string) string       { return chip(plain, fillButton, text) }
func chosenButton(text string) string { return chip(accent.Bold(true), fillChosen, text) }

// markedButton is a button with a mark in a color of its own.
func markedButton(mark, text string) string { return chip(plain, fillButton, mark+" "+text) }

// tabFor is a tab or a filter, with more room around its text than a button.
func tabFor(text string, chosen bool) string { return buttonFor(" "+text+" ", chosen) }

func buttonFor(text string, chosen bool) string {
	if chosen {
		return chosenButton(text)
	}
	return button(text)
}
