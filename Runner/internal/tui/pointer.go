package tui

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// clickAgainWithin is how soon a click has to follow another to count with it.
const clickAgainWithin = 400 * time.Millisecond

// edgeEvery is how often a drag held past a pane's edge scrolls it.
const edgeEvery = 50 * time.Millisecond

type dragging int

const (
	notDragging dragging = iota
	onBar
	onText
	onPrompt
)

// pointer is the mouse, from a button's press to its release.
type pointer struct {
	x, y int
	// from is where the button went down.
	fromX, fromY int
	moved        bool
	dragging     dragging
	pane         string
	// grabbed is how far down a scroll bar's thumb it was taken.
	grabbed int
	// start is what the press selected: one place, a word, or a line.
	start    extent
	clicks   int
	clickAt  time.Time
	edgeRuns bool
}

type extent struct{ from, to spot }

// selection is text selected in a pane.
type selection struct {
	pane string
	extent
}

type edgeTick struct{}

func (a *app) paneAt(x, y int) *pane {
	for i := len(a.panes) - 1; i >= 0; i-- {
		if p := a.panes[i]; y >= p.y && y < p.y+p.height && x >= p.x && x <= max(p.x+p.width-1, p.barX) {
			return p
		}
	}
	return nil
}

func (a *app) pane(name string) *pane {
	for _, p := range a.panes {
		if p.name == name {
			return p
		}
	}
	return nil
}

// shapePointer shows what the mouse is over: a hand on something to click, and a text cursor on text
// to select.
func (a *app) shapePointer(x, y int) tea.Cmd {
	if a.pointer.dragging != notDragging {
		return nil
	}
	shape := ""
	p := a.paneAt(x, y)
	switch {
	case a.pressAt(x, y) != nil || p != nil && p.scrolls() && x == p.barX:
		shape = "pointer"
	case p != nil && x < p.x+p.width:
		if p.box != nil {
			shape = "text"
		} else if a.targetAt(x, y) != nil {
			shape = "pointer"
		} else if s, ok := p.spotAt(x, y); ok {
			if r, _ := p.content.row(s); !r.skipped && s.col >= r.from && s.col < r.to {
				shape = "text"
			}
		}
	}
	return a.setPointer(shape)
}

// setPointer changes the mouse pointer's shape, or goes back to the terminal's own. A terminal that
// can't leaves it alone.
func (a *app) setPointer(shape string) tea.Cmd {
	if shape == a.shape {
		return nil
	}
	a.shape = shape
	if shape == "" {
		shape = "default"
	}
	return tea.Raw(ansi.SetPointerShape(shape))
}

func (a *app) pressAt(x, y int) *press {
	if a.help {
		return nil
	}
	for i := len(a.presses) - 1; i >= 0; i-- {
		if p := &a.presses[i]; x >= p.x && x < p.x+p.width && y >= p.y && y < p.y+p.height {
			return p
		}
	}
	return nil
}

// targetAt is what in the transcript a click there chooses, or nil.
func (a *app) targetAt(x, y int) *target {
	p := a.paneAt(x, y)
	if p == nil || a.showing == nil || p.content == nil || x >= p.x+p.width {
		return nil
	}
	s, ok := p.spotAt(x, y)
	if !ok {
		return nil
	}
	r, _ := p.content.row(s)
	return r.targetAt(s.col)
}

func (a *app) deselect() {
	a.selection = nil
	for _, s := range a.open {
		s.prompt.area.ClearSelection()
	}
}

func (a *app) pressed(msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	a.deselect()
	m := &a.pointer
	clicks := 1
	if m.fromX == msg.X && m.fromY == msg.Y && time.Since(m.clickAt) < clickAgainWithin {
		clicks = m.clicks%3 + 1
	}
	*m = pointer{x: msg.X, y: msg.Y, fromX: msg.X, fromY: msg.Y, clicks: clicks, clickAt: time.Now(), edgeRuns: m.edgeRuns}
	p := a.paneAt(msg.X, msg.Y)
	if p == nil {
		return nil
	}
	m.pane = p.name
	if msg.X == p.barX && p.scrolls() {
		at, size := p.thumb()
		switch y := msg.Y - p.y; {
		case y < at:
			return p.move(-max(p.height-1, 1))
		case y >= at+size:
			return p.move(max(p.height-1, 1))
		default:
			m.dragging, m.grabbed = onBar, y-at
		}
		return nil
	}
	if p.box != nil {
		m.dragging = onPrompt
		return nil
	}
	s, ok := p.spotAt(msg.X, msg.Y)
	if !ok {
		return nil
	}
	m.dragging, m.start = onText, p.extentAt(s, clicks)
	if clicks > 1 && m.start.from != m.start.to {
		a.selection = &selection{p.name, m.start}
	}
	return nil
}

func (a *app) dragged(msg tea.MouseMotionMsg) tea.Cmd {
	m := &a.pointer
	if m.dragging == notDragging || msg.Button != tea.MouseLeft {
		return nil
	}
	m.x, m.y = msg.X, msg.Y
	m.moved = m.moved || m.x != m.fromX || m.y != m.fromY
	p := a.pane(m.pane)
	if p == nil || !m.moved {
		return nil
	}
	if m.dragging == onBar {
		return p.scrollTo(p.topFor(m.y - p.y - m.grabbed))
	}
	a.extend(p)
	if !m.edgeRuns && p.scrolls() && (m.y < p.y || m.y >= p.y+p.height) {
		m.edgeRuns = true
		return everyEdgeTick()
	}
	return nil
}

func everyEdgeTick() tea.Cmd {
	return tea.Tick(edgeEvery, func(time.Time) tea.Msg { return edgeTick{} })
}

// pastEdge goes on scrolling while a drag is held past a pane's edge, faster further from it.
func (a *app) pastEdge() tea.Cmd {
	m := &a.pointer
	p := a.pane(m.pane)
	if p == nil || m.dragging != onText && m.dragging != onPrompt {
		m.edgeRuns = false
		return nil
	}
	by := 0
	switch {
	case m.y < p.y:
		by = -min(p.y-m.y, 4)
	case m.y >= p.y+p.height:
		by = min(m.y-p.y-p.height+1, 4)
	}
	if by == 0 {
		m.edgeRuns = false
		return nil
	}
	return tea.Batch(a.scrollPane(p, by), everyEdgeTick())
}

// scrollPane scrolls, and takes a selection being dragged along.
func (a *app) scrollPane(p *pane, by int) tea.Cmd {
	cmd := p.move(by)
	if m := &a.pointer; m.moved && m.pane == p.name && (m.dragging == onText || m.dragging == onPrompt) {
		a.draw()
		if p := a.pane(m.pane); p != nil {
			a.extend(p)
		}
	}
	return cmd
}

func (a *app) extend(p *pane) {
	m := &a.pointer
	if m.dragging == onPrompt {
		area := &p.box.area
		// The box selects between letters, and a drag takes in those at both of its ends.
		start, end := 0, 1
		if m.y < m.fromY || m.y == m.fromY && m.x < m.fromX {
			start, end = 1, 0
		}
		if !area.HasSelection() {
			area.BeginSelection(m.fromX-p.x+start, m.fromY-p.y)
		}
		area.ExtendSelection(m.x-p.x+end, m.y-p.y)
		return
	}
	s, ok := p.spotAt(m.x, min(max(m.y, p.y), p.y+p.height-1))
	if !ok {
		return
	}
	end := p.extentAt(s, m.clicks)
	chosen := m.start
	switch order := p.order(s, m.start.from); {
	case order < 0:
		chosen.from = end.from
		if m.clicks == 1 {
			// The place the drag started at is part of it.
			chosen.to.col++
		}
	case m.clicks == 1:
		chosen.to = spot{s.item, s.row, s.col + 1}
	case p.order(end.to, m.start.to) > 0:
		chosen.to = end.to
	}
	a.selection = &selection{p.name, chosen}
}

func (a *app) released(msg tea.MouseReleaseMsg) tea.Cmd {
	m := &a.pointer
	was := m.dragging
	m.dragging = notDragging
	if m.moved || a.selection != nil {
		return a.copy(a.selected(was))
	}
	if msg.X != m.fromX || msg.Y != m.fromY || m.clicks > 1 {
		return nil
	}
	if p := a.pressAt(msg.X, msg.Y); p != nil {
		return p.do()
	}
	if t := a.targetAt(msg.X, msg.Y); t != nil && a.showing.panel == nil {
		return a.showing.choose(t)
	}
	return nil
}

// selectedText is what's selected now, wherever it is.
func (a *app) selectedText() string {
	if a.selection != nil {
		if p := a.pane(a.selection.pane); p != nil {
			return p.textOf(a.selection.extent)
		}
	}
	if a.showing != nil {
		return a.showing.prompt.area.SelectedText()
	}
	return ""
}

func (a *app) selected(was dragging) string {
	p := a.pane(a.pointer.pane)
	switch {
	case p == nil:
	case was == onPrompt:
		p.box.area.EndSelection()
		return p.box.area.SelectedText()
	case a.selection != nil:
		return p.textOf(a.selection.extent)
	}
	return ""
}

func (p *pane) order(a, b spot) int {
	if o := p.content.order(a, b); o != 0 {
		return o
	}
	return a.col - b.col
}

func (p *pane) spotAt(x, y int) (spot, bool) {
	s, ok := p.content.at(y - p.y)
	s.col = min(max(x-p.x, 0), p.width)
	return s, ok
}

// extentAt is what clicking a number of times selects: a word for two, and a line for three, as it
// was before it was broken to fit.
func (p *pane) extentAt(s spot, clicks int) extent {
	r, ok := p.content.row(s)
	if clicks == 1 || !ok {
		return extent{s, s}
	}
	from, to := s, s
	from.col, to.col = r.from, r.to
	if clicks == 2 {
		letters := cellsOf([]span{{text: plainCells(ansi.Cut(r.text, r.from, r.to))}})
		at, i := r.from, 0
		for ; i < len(letters) && at+letters[i].width <= s.col; i++ {
			at += letters[i].width
		}
		if i >= len(letters) || s.col < r.from || !inWord(letters[i].text) {
			return extent{s, s}
		}
		from.col, to.col = at, at+letters[i].width
		for j := i - 1; j >= 0 && inWord(letters[j].text); j-- {
			from.col -= letters[j].width
		}
		for j := i + 1; j < len(letters) && inWord(letters[j].text); j++ {
			to.col += letters[j].width
		}
	}
	for r, ok := p.content.row(from); ok && r.joined && from.col <= r.from && (clicks == 3 || r.gap == ""); r, ok = p.content.row(from) {
		above, isRow := p.content.next(from, -1)
		if !isRow {
			break
		}
		before, _ := p.content.row(above)
		above.col = before.from
		if clicks == 2 {
			if above.col = wordStart(before); above.col == before.to {
				break
			}
		}
		from = above
	}
	for {
		r, _ := p.content.row(to)
		below, isRow := p.content.next(to, 1)
		after, _ := p.content.row(below)
		if !isRow || to.col < r.to || !after.joined || clicks == 2 && after.gap != "" {
			break
		}
		below.col = after.to
		if clicks == 2 {
			if below.col = wordEnd(after); below.col == after.from {
				break
			}
		}
		to = below
	}
	return extent{from, to}
}

// plainCells is a row's text with the ends of its fills as spaces, so its columns stay as drawn.
func plainCells(s string) string {
	return ansi.Strip(fillEnds.ReplaceAllString(s, "$1 "))
}

func wordStart(r row) int {
	col := r.to
	letters := cellsOf([]span{{text: plainCells(ansi.Cut(r.text, r.from, r.to))}})
	for i := len(letters) - 1; i >= 0 && inWord(letters[i].text); i-- {
		col -= letters[i].width
	}
	return col
}

func wordEnd(r row) int {
	col := r.from
	for _, c := range cellsOf([]span{{text: plainCells(ansi.Cut(r.text, r.from, r.to))}}) {
		if !inWord(c.text) {
			break
		}
		col += c.width
	}
	return col
}

// inWord takes in what paths, addresses, and flags are written with, as terminals do.
func inWord(letter string) bool {
	r, _ := utf8.DecodeRuneInString(letter)
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || strings.ContainsRune("_-./~:@%+#=?&$", r)
}

// textOf is the text alone, without borders or the line breaks wrapping added.
func (p *pane) textOf(e extent) string {
	rows := p.content.between(e.from, e.to)
	var out strings.Builder
	started := false
	for i, r := range rows {
		if r.skipped {
			continue
		}
		from, to := r.from, r.to
		if i == 0 {
			from = e.from.col
		}
		if i == len(rows)-1 {
			to = e.to.col
		}
		text := r.between(from, to)
		if started {
			if r.joined {
				out.WriteString(r.gap)
			} else {
				out.WriteString("\n")
			}
		}
		started = true
		if to >= r.to && (i == len(rows)-1 || !rows[i+1].joined) {
			text = strings.TrimRight(text, " ")
		}
		out.WriteString(text)
	}
	return strings.Trim(out.String(), "\n")
}

// highlight draws the selection over the rows of a screen.
func (a *app) highlight(rows []string) {
	if a.selection == nil {
		return
	}
	p := a.pane(a.selection.pane)
	if p == nil {
		return
	}
	e := a.selection.extent
	for y := range p.height {
		s, ok := p.content.at(y)
		r, isRow := p.content.row(s)
		if !ok || !isRow || r.skipped || p.y+y >= len(rows) || p.content.order(s, e.from) < 0 || p.content.order(s, e.to) > 0 {
			continue
		}
		from, to := r.from, r.to
		if p.content.order(s, e.from) == 0 {
			from = max(from, e.from.col)
		}
		if p.content.order(s, e.to) == 0 {
			to = min(to, e.to.col)
		}
		if from >= to {
			continue
		}
		from, to = from+p.x, to+p.x
		text := rows[p.y+y]
		rows[p.y+y] = ansi.Cut(text, 0, from) + styleReset +
			plain.Background(fillSelected.color()).Render(plainCells(ansi.Cut(text, from, to))) +
			ansi.Cut(text, to, ansi.StringWidth(text))
	}
}
