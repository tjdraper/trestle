package tui

import (
	"strings"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// gutter is the space beside a transcript's text, where the bar beside the chosen item goes.
const gutter = 2

// transcriptView is the part of a transcript on screen. It draws only the items it shows, so a long
// session opens and scrolls as fast as a short one.
type transcriptView struct {
	*transcript
	elements elements
	// width is the text's, without the gutter.
	width  int
	height int

	drawn    map[*item]drawnItem
	expanded map[string]bool
	// following keeps the end in view. Otherwise the top row is row topRow of the item topID.
	following bool
	topID     string
	topRow    int
	// selected is the item the keyboard is on, or empty while it's in the prompt box.
	selected string
	// onScreen is what view last drew on each row.
	onScreen []spot
	// placed are the pictures view last drew room for, by their first row on the screen.
	placed []placedPicture
}

type drawnItem struct {
	version  int
	width    int
	expanded bool
	rows     []row
	// watching is what else it was drawn from, and stamp what that was.
	watching []func() string
	stamp    string
}

func newTranscriptView() *transcriptView {
	return &transcriptView{
		transcript: newTranscript(nil), drawn: map[*item]drawnItem{}, expanded: map[string]bool{}, following: true,
	}
}

func (v *transcriptView) restart(earlier *string, size *int) {
	v.transcript, v.drawn, v.following, v.selected = newTranscript(earlier), map[*item]drawnItem{}, true, ""
	v.earlierSize = size
}

func (v *transcriptView) addEarlier(events []client.Notification, earlier *string, size *int) {
	v.transcript, v.drawn = v.withEarlier(events, earlier), map[*item]drawnItem{}
	v.earlierSize = size
}

// shown are the items with something to show, in order.
func (v *transcriptView) shown() []*item {
	all := make([]*item, 0, len(v.items))
	for _, it := range v.items {
		if !v.hidden(it) {
			all = append(all, it)
		}
	}
	return all
}

// runsOn is whether an item sits right under the one before it, as a run of tool calls does.
func (v *transcriptView) runsOn(before, it *item) bool {
	inRun := func(it *item) bool {
		switch it.kind {
		case itemMessage, itemPlan, itemUnknown:
			return false
		}
		return !v.expanded[it.id] && it.status != "failed"
	}
	return inRun(before) && inRun(it)
}

// rows are an item's rows, with a blank one above it unless it runs on from the item before.
func (v *transcriptView) rows(items []*item, i int) []row {
	it := items[i]
	d, ok := v.drawn[it]
	if !ok || d.version != it.version || d.width != v.width || d.expanded != v.expanded[it.id] || d.stamp != stampOf(d.watching) {
		v.elements.watching = nil
		rows := v.elements.draw(it, v.width, v.expanded[it.id])
		d = drawnItem{it.version, v.width, v.expanded[it.id], rows, v.elements.watching, stampOf(v.elements.watching)}
		v.drawn[it] = d
	}
	rows := make([]row, 0, len(d.rows)+1)
	if v.spaced(items, i) {
		rows = append(rows, row{})
	}
	edge := " "
	if it.id == v.selected {
		edge = accent.Render("▌")
	}
	if it.kind == itemMessage && it.fromUser {
		for _, r := range prefixed(d.rows, " ", " ") {
			r = r.filled(fillPrompt, v.width+1)
			// The fill's first cell is half as wide, and a bar where there are no fills.
			r.text = edge + textIn(fillPrompt).Render(edgeStart) + strings.Replace(r.text, " ", "", 1)
			rows = append(rows, r.shifted(1))
		}
		return rows
	}
	return append(rows, prefixed(d.rows, edge+" ", edge+" ")...)
}

func (v *transcriptView) spaced(items []*item, i int) bool {
	return i > 0 && !v.runsOn(items[i-1], items[i])
}

// tall is how many rows an item takes, or about how many before it's been drawn.
func (v *transcriptView) tall(items []*item, i int) int {
	space := 0
	if v.spaced(items, i) {
		space = 1
	}
	it := items[i]
	if d, ok := v.drawn[it]; ok && d.width == v.width {
		return len(d.rows) + space
	}
	if it.kind != itemMessage {
		return 1 + space
	}
	n := 0
	for i := range it.parts {
		p := &it.parts[i]
		if p.block != nil {
			n++
			continue
		}
		if p.lines == 0 || p.counted != len(p.text) {
			p.lines, p.counted = 1+strings.Count(string(p.text), "\n"), len(p.text)
		}
		n += max(p.lines, len(p.text)/max(v.width, 1)+1)
	}
	return max(n, 1) + space
}

// extent is about how many rows are above the top of the screen, and in the whole session, those of
// events that haven't loaded included.
func (v *transcriptView) extent(items []*item) (above, unloaded, total int) {
	topItem, topRow := v.top(items)
	loaded := 0
	for i := range items {
		if i == topItem {
			above = loaded + topRow
		}
		loaded += v.tall(items, i)
	}
	unloaded = v.unloadedRows(loaded)
	return unloaded + above, unloaded, unloaded + loaded
}

// unloadedRows guesses that what hasn't loaded is like what has, by its size. A runner too old to
// say its size gets as much again.
func (v *transcriptView) unloadedRows(loaded int) int {
	switch {
	case v.isWhole():
		return 0
	case v.earlierSize == nil || v.size == 0:
		return max(loaded, v.height)
	}
	return max(loaded*(*v.earlierSize+v.waitingSize)/v.size, 1)
}

func indexOf(items []*item, id string) int {
	for i, it := range items {
		if it.id == id {
			return i
		}
	}
	return -1
}

// top is the item and its row at the top of the screen.
func (v *transcriptView) top(items []*item) (index, row int) {
	if !v.following {
		if i := indexOf(items, v.topID); i >= 0 {
			return i, min(v.topRow, len(v.rows(items, i))-1)
		}
	}
	return v.lastTop(items)
}

// lastTop is the top that puts the end at the bottom of the screen.
func (v *transcriptView) lastTop(items []*item) (index, row int) {
	left := v.height
	for i := len(items) - 1; i >= 0; i-- {
		n := len(v.rows(items, i))
		if n >= left {
			return i, n - left
		}
		left -= n
	}
	return 0, 0
}

func (v *transcriptView) view() []string {
	items := v.shown()
	out := make([]string, 0, v.height)
	v.onScreen, v.placed = v.onScreen[:0], nil
	if len(items) > 0 {
		i, from := v.top(items)
		for ; i < len(items) && len(out) < v.height; i++ {
			rows := v.rows(items, i)
			for ; from < len(rows) && len(out) < v.height; from++ {
				if p := rows[from].picture; p != nil && (p.at == 0 || from == 0 || len(out) == 0) {
					v.placed = append(v.placed, placedPicture{pictureRow: *p, x: rows[from].from, y: len(out) - p.at})
				}
				out = append(out, rows[from].text)
				v.onScreen = append(v.onScreen, spot{item: items[i].id, row: from})
			}
			from = 0
		}
	}
	for len(out) < v.height {
		out = append(out, "")
	}
	return out
}

func (v *transcriptView) at(y int) (spot, bool) {
	if y < 0 || y >= len(v.onScreen) {
		return spot{}, false
	}
	return v.onScreen[y], true
}

func (v *transcriptView) row(s spot) (row, bool) {
	items := v.shown()
	if i := indexOf(items, s.item); i >= 0 {
		if rows := v.rows(items, i); s.row >= 0 && s.row < len(rows) {
			return rows[s.row], true
		}
	}
	return row{}, false
}

func (v *transcriptView) next(s spot, by int) (spot, bool) {
	// Only an item's own rows go on from one another.
	s.row += by
	_, ok := v.row(s)
	return s, ok
}

func (v *transcriptView) order(a, b spot) int {
	if a.item == b.item {
		return a.row - b.row
	}
	for _, it := range v.items {
		switch it.id {
		case a.item:
			return -1
		case b.item:
			return 1
		}
	}
	return 0
}

func (v *transcriptView) between(a, b spot) []row {
	items := v.shown()
	first, last := indexOf(items, a.item), indexOf(items, b.item)
	if first < 0 || last < 0 {
		return nil
	}
	var out []row
	for i := first; i <= last; i++ {
		rows := v.rows(items, i)
		from, to := 0, len(rows)
		if i == last {
			to = min(b.row+1, to)
		}
		if i == first {
			from = min(a.row, to)
		}
		out = append(out, rows[from:to]...)
	}
	return out
}

// scroll moves by rows, down when positive. It reports whether the start of what's loaded is in
// view, where earlier events are wanted.
func (v *transcriptView) scroll(by int) (atStart bool) {
	items := v.shown()
	if len(items) == 0 {
		return true
	}
	i, row := v.top(items)
	row += by
	for row < 0 && i > 0 {
		i--
		row += len(v.rows(items, i))
	}
	row = max(row, 0)
	for i < len(items)-1 && row >= len(v.rows(items, i)) {
		row -= len(v.rows(items, i))
		i++
	}
	lastItem, lastRow := v.lastTop(items)
	v.following = i > lastItem || i == lastItem && row >= lastRow
	v.topID, v.topRow = items[i].id, row
	return i == 0 && row < v.height
}

// showRow scrolls to about a row of what's loaded, without drawing what's above it.
func (v *transcriptView) showRow(row int) {
	items := v.shown()
	if len(items) == 0 {
		return
	}
	i := 0
	for ; i < len(items)-1; i++ {
		n := v.tall(items, i)
		if row < n {
			break
		}
		row -= n
	}
	v.following, v.topID, v.topRow = false, items[i].id, max(row, 0)
	v.scroll(0)
}

func (v *transcriptView) toStart() { v.showRow(0) }

func (v *transcriptView) toEnd() { v.following = true }

// showItem puts an item at the top of the screen, and reports whether it's loaded.
func (v *transcriptView) showItem(match func(*item) bool) bool {
	for _, it := range v.shown() {
		if match(it) {
			v.following, v.topID, v.topRow, v.selected = false, it.id, 0, it.id
			v.scroll(0)
			return true
		}
	}
	return false
}

// selectNext moves the selection by items, and scrolls to keep it in view.
func (v *transcriptView) selectNext(by int) (atStart bool) {
	items := v.shown()
	if len(items) == 0 {
		return true
	}
	i := indexOf(items, v.selected)
	if i < 0 {
		i = len(items) - 1
	} else {
		i = min(max(i+by, 0), len(items)-1)
	}
	v.selected = items[i].id

	top, row := v.top(items)
	if i < top || i == top && row > 0 {
		v.following, v.topID, v.topRow = false, v.selected, 0
		return v.scroll(0)
	}
	bottom := -row
	for j := top; j <= i; j++ {
		bottom += len(v.rows(items, j))
	}
	if over := bottom - v.height; over > 0 {
		return v.scroll(min(over, bottom-len(v.rows(items, i))))
	}
	return i == 0
}

func (v *transcriptView) selectedItem() *item { return v.byID[v.selected] }

// expands is whether an item has more to show than it does at first.
func (it *item) expands() bool {
	switch it.kind {
	case itemThought, itemTool, itemCompaction:
		return true
	}
	return false
}
