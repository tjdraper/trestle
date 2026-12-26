package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	east "github.com/yuin/goldmark/extension/ast"
)

// columnGap is between a table's columns.
const columnGap = 3

// narrowestColumn is how far a column shrinks before the table is drawn as a list instead.
const narrowestColumn = 8

type table struct {
	head  [][]span
	rows  [][][]span
	align []east.Alignment
}

func (m *markdown) table(n *east.Table, width int, style lipgloss.Style) []row {
	t := table{align: n.Alignments}
	for r := n.FirstChild(); r != nil; r = r.NextSibling() {
		_, isHead := r.(*east.TableHeader)
		cellStyle := style
		if isHead {
			cellStyle = style.Bold(true)
		}
		cells := make([][]span, len(t.align))
		i := 0
		for c := r.FirstChild(); c != nil && i < len(cells); c = c.NextSibling() {
			cells[i] = m.spans(c, cellStyle)
			i++
		}
		if isHead {
			t.head = cells
		} else {
			t.rows = append(t.rows, cells)
		}
	}
	if len(t.align) == 0 {
		return nil
	}
	if widths, ok := t.widths(width - columnGap*(len(t.align)-1)); ok {
		return t.draw(widths)
	}
	return t.asList(width)
}

func widthOf(spans []span) int {
	n := 0
	for _, s := range spans {
		n += ansi.StringWidth(s.text)
	}
	return n
}

// widths fits each column to its content, and shares out what's left among those too wide for it.
// It reports false when they'd be too narrow to read.
func (t table) widths(room int) ([]int, bool) {
	n := len(t.align)
	wanted := make([]int, n)
	for i := range wanted {
		wanted[i] = max(widthOf(t.head[i]), 1)
		for _, r := range t.rows {
			wanted[i] = max(wanted[i], widthOf(r[i]))
		}
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return wanted[a] - wanted[b] })
	widths := make([]int, n)
	for at, i := range order {
		share := room / (n - at)
		widths[i] = min(wanted[i], share)
		if widths[i] < min(wanted[i], narrowestColumn) {
			return nil, false
		}
		room -= widths[i]
	}
	return widths, true
}

func (t table) draw(widths []int) []row {
	total := columnGap * (len(widths) - 1)
	for _, w := range widths {
		total += w
	}
	rule := decoration(hairline.Render(strings.Repeat("─", total)))
	out, _ := t.drawRow(t.head, widths)
	out = append(out, rule)
	wraps := false
	var drawn [][]row
	for _, r := range t.rows {
		rows, isTall := t.drawRow(r, widths)
		drawn, wraps = append(drawn, rows), wraps || isTall
	}
	for i, rows := range drawn {
		// Rows of several lines run together without something between them.
		if i > 0 && wraps {
			out = append(out, rule)
		}
		out = append(out, rows...)
	}
	return out
}

func (t table) drawRow(cells [][]span, widths []int) (rows []row, isTall bool) {
	columns := make([][]row, len(widths))
	height := 1
	for i, c := range cells {
		columns[i] = flow(c, widths[i], atWords)
		height = max(height, len(columns[i]))
	}
	for y := range height {
		var line strings.Builder
		var targets []placedTarget
		for i, w := range widths {
			if i > 0 {
				line.WriteString(strings.Repeat(" ", columnGap))
			}
			var c row
			if y < len(columns[i]) {
				c = columns[i][y]
			}
			before, after := 0, w-c.to
			switch t.align[i] {
			case east.AlignRight:
				before, after = after, 0
			case east.AlignCenter:
				before, after = after/2, after-after/2
			}
			if i == len(widths)-1 {
				after = 0
			}
			targets = append(targets, c.shifted(ansi.StringWidth(line.String())+before).targets...)
			line.WriteString(strings.Repeat(" ", before) + c.text + strings.Repeat(" ", after))
		}
		r := textRow(line.String())
		r.targets = targets
		rows = append(rows, r)
	}
	return rows, height > 1
}

// asList draws each row as its cells one under another, with their headings.
func (t table) asList(width int) []row {
	var out []row
	for i, r := range t.rows {
		if i > 0 {
			out = append(out, decoration(hairline.Render(strings.Repeat("─", width))))
		}
		for c := range r {
			named := slices.Clone(t.head[c])
			if len(named) > 0 {
				named = append(named, span{text: ": ", style: bold})
			}
			out = append(out, flow(append(named, r[c]...), width, atWords)...)
		}
	}
	return out
}
