package tui

import (
	"strings"

	"rsc.io/qr"
)

// quietZone is how many modules of empty space are around a code. The standard asks for four, but
// scanners read it with two, and a terminal has few rows to spare.
const quietZone = 2

// qrCode draws text as a QR code, two modules to a cell, in black on white whatever the theme, since
// some scanners don't read a light code on a dark background. It returns nothing for text too long
// for one.
func qrCode(text string) (rows []row, width int) {
	// A screen isn't torn or stained, so the least error correction does, and keeps it small.
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return nil, 0
	}
	style := plain.Background(fillPaper.color())
	for y := -quietZone; y < code.Size+quietZone; y += 2 {
		var cells strings.Builder
		for x := -quietZone; x < code.Size+quietZone; x++ {
			switch above, below := code.Black(x, y), code.Black(x, y+1); {
			case above && below:
				cells.WriteString("█")
			case above:
				cells.WriteString("▀")
			case below:
				cells.WriteString("▄")
			default:
				cells.WriteString(" ")
			}
		}
		rows = append(rows, decoration(style.Render(cells.String())))
	}
	return rows, code.Size + 2*quietZone
}
