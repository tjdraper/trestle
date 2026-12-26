package tui

import (
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// barWidth is a scroll bar's column and the gap beside it. They're always kept free, so nothing
// moves when a bar appears.
const barWidth = 2

// spot is a place in what a pane holds, which stays with its text as the pane scrolls. item is the
// transcript's, and empty anywhere else.
type spot struct {
	item     string
	row, col int
}

// content is what a pane shows part of.
type content interface {
	// at is the row drawn at a row of the pane.
	at(y int) (spot, bool)
	row(s spot) (row, bool)
	// next is the row above or below.
	next(s spot, by int) (spot, bool)
	order(a, b spot) int
	between(a, b spot) []row
}

// pane is a part of the screen that scrolls, or whose text can be selected, where it was last drawn.
type pane struct {
	name                string
	x, y, width, height int
	content             content

	// barX is the scroll bar's column. top is how many of the total rows are above the pane.
	barX, top, total int
	scrollTo         func(top int) tea.Cmd
	// scroll is for a pane whose rows above are only an estimate.
	scroll func(by int) tea.Cmd
	// box is the prompt box, which keeps its own selection.
	box *composer
}

func (p *pane) scrolls() bool { return p.total > p.height }

func (p *pane) move(by int) tea.Cmd {
	switch {
	case p.scroll != nil:
		return p.scroll(by)
	case p.scrollTo != nil:
		return p.scrollTo(min(max(p.top+by, 0), max(p.total-p.height, 0)))
	}
	return nil
}

// press is a part of the screen that does something when clicked.
type press struct {
	x, y, width, height int
	do                  func() tea.Cmd
}

// block is a part of the screen as drawn, with what the mouse can act on in it.
type block struct {
	rows    []string
	panes   []*pane
	presses []press
	// pictures are drawn over the rows.
	pictures []placedPicture
}

func blockOf(rows ...string) block { return block{rows: rows} }

func (b *block) add(rows ...string) { b.rows = append(b.rows, rows...) }

// stack puts another block underneath.
func (b *block) stack(other block) {
	b.take(other, 0, len(b.rows))
	b.rows = append(b.rows, other.rows...)
}

// take keeps what the mouse can act on in a block drawn at x and y in this one.
func (b *block) take(other block, x, y int) {
	for _, p := range other.panes {
		p.x, p.y, p.barX = p.x+x, p.y+y, p.barX+x
		b.panes = append(b.panes, p)
	}
	for _, p := range other.presses {
		p.x, p.y = p.x+x, p.y+y
		b.presses = append(b.presses, p)
	}
	for _, p := range other.pictures {
		p.x, p.y, p.clip = p.x+x, p.y+y, p.clip.Add(image.Pt(x, y))
		b.pictures = append(b.pictures, p)
	}
}

func (b block) movedRight(by int) block {
	if by == 0 {
		return b
	}
	var out block
	out.take(b, by, 0)
	for _, r := range b.rows {
		out.rows = append(out.rows, strings.Repeat(" ", by)+r)
	}
	return out
}

// boxed puts a border around a block, as wide as width with it.
func (b block) boxed(width int, border role) block {
	edge := textIn(border)
	inside := width - boxWidth
	out := blockOf(edge.Render("╭" + strings.Repeat("─", max(width-2, 0)) + "╮"))
	out.take(b, 2, 1)
	for _, r := range b.rows {
		out.add(edge.Render("│") + " " + padded(r, inside) + " " + edge.Render("│"))
	}
	out.add(edge.Render("╰" + strings.Repeat("─", max(width-2, 0)) + "╯"))
	return out
}

// boxWidth is what a border and the space inside it take.
const boxWidth = 4

// buttons are drawn in a row, each doing something when clicked.
type buttons struct {
	block
	text string
}

func (b *buttons) add(drawn string, do func() tea.Cmd) {
	if b.text != "" {
		b.text += " "
	}
	b.presses = append(b.presses, press{x: ansi.StringWidth(b.text), width: ansi.StringWidth(drawn), height: 1, do: do})
	b.text += drawn
}

func (b *buttons) done() block {
	b.rows = []string{b.text}
	return b.block
}

// scroller is how far a list is scrolled.
type scroller struct {
	top int
	// from and to are rows to bring into view when it's next drawn.
	from, to int
	reveals  bool
}

func (s *scroller) reveal(from, to int) { s.from, s.to, s.reveals = from, to, true }

func (s *scroller) settle(height, total int) {
	if s.reveals {
		s.top = min(max(s.top, s.to-height), s.from)
		s.reveals = false
	}
	s.top = min(max(s.top, 0), max(total-height, 0))
}

// listContent is rows that are all drawn at once.
type listContent struct {
	rows        []row
	top, height int
}

func (l listContent) at(y int) (spot, bool) {
	s := spot{row: l.top + y}
	_, ok := l.row(s)
	return s, ok && y >= 0 && y < l.height
}

func (l listContent) row(s spot) (row, bool) {
	if s.row < 0 || s.row >= len(l.rows) {
		return row{}, false
	}
	return l.rows[s.row], true
}

func (l listContent) next(s spot, by int) (spot, bool) {
	s.row += by
	_, ok := l.row(s)
	return s, ok
}

func (l listContent) order(a, b spot) int { return a.row - b.row }

func (l listContent) between(a, b spot) []row {
	return l.rows[max(a.row, 0):min(b.row+1, len(l.rows))]
}

// scrolling draws the rows that fit in a pane, with a scroll bar in its last column when there are
// more. The rows are no wider than width less barWidth.
func (s *scroller) scrolling(name string, rows []row, width, height int) block {
	s.settle(height, len(rows))
	p := &pane{name: name, width: width - barWidth, height: height, barX: width - 1, top: s.top, total: len(rows)}
	p.content = listContent{rows, s.top, height}
	p.scrollTo = func(top int) tea.Cmd {
		s.top, s.reveals = top, false
		return nil
	}
	out := block{panes: []*pane{p}}
	bar := p.bar()
	for y := range height {
		text := ""
		if y+s.top < len(rows) {
			text = rows[y+s.top].text
		}
		out.add(withBar(text, bar, y, width))
	}
	return out
}

// fitting is scrolling in no more rows than there are.
func (s *scroller) fitting(name string, rows []row, width, height int) block {
	return s.scrolling(name, rows, width, min(max(height, 1), len(rows)))
}

func withBar(text string, bar []string, y, width int) string {
	return padded(text, width-barWidth) + " " + bar[y]
}

// thumb is where a bar's thumb is and how long. It's at an end only when the pane is.
func (p *pane) thumb() (at, size int) {
	size = max(p.height*p.height/max(p.total, 1), 1)
	room := p.height - size
	hidden := p.total - p.height
	if room <= 0 || hidden <= 0 {
		return 0, size
	}
	at = (p.top*room + hidden/2) / hidden
	if p.top < hidden {
		at = min(at, room-1)
	}
	if p.top > 0 {
		at = max(at, 1)
	}
	return min(at, room), size
}

func (p *pane) bar() []string {
	out := make([]string, p.height)
	at, size := p.thumb()
	for y := range out {
		switch {
		case !p.scrolls():
			out[y] = " "
		case y >= at && y < at+size:
			out[y] = dim.Render("┃")
		default:
			out[y] = hairline.Render("│")
		}
	}
	return out
}

// topFor is how far to scroll for the thumb to be at a row of the bar.
func (p *pane) topFor(at int) int {
	_, size := p.thumb()
	room, hidden := p.height-size, p.total-p.height
	if room <= 0 {
		return 0
	}
	return min(max((at*hidden+room/2)/room, 0), hidden)
}
