package tui

import (
	"strings"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// widestText keeps lines short enough to read in a wide terminal.
const widestText = 110

// transcriptView is the part of a transcript on screen. It draws only the items it shows, so a long
// session opens and scrolls as fast as a short one.
type transcriptView struct {
	*transcript
	elements elements
	width    int
	height   int

	drawn    map[*item]drawnItem
	expanded map[string]bool
	// following keeps the end in view. Otherwise the top row is row topRow of the item topID.
	following bool
	topID     string
	topRow    int
	// selected is the item the keyboard is on, or empty while it's in the prompt box.
	selected string
}

type drawnItem struct {
	version  int
	width    int
	expanded bool
	rows     []string
}

func newTranscriptView() *transcriptView {
	return &transcriptView{
		transcript: newTranscript(nil), drawn: map[*item]drawnItem{}, expanded: map[string]bool{}, following: true,
	}
}

func (v *transcriptView) restart(earlier *string) {
	v.transcript, v.drawn, v.following, v.selected = newTranscript(earlier), map[*item]drawnItem{}, true, ""
}

func (v *transcriptView) addEarlier(events []client.Notification, earlier *string) {
	v.transcript, v.drawn = v.withEarlier(events, earlier), map[*item]drawnItem{}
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

// compact is whether an item sits right under the one before it, as a run of tool calls does.
func compact(it *item) bool {
	switch it.kind {
	case itemTool, itemThought, itemNote, itemSubagent:
		return true
	}
	return false
}

// rows are an item's rows, with a blank one above it unless it runs on from the item before.
func (v *transcriptView) rows(items []*item, i int) []string {
	it := items[i]
	d, ok := v.drawn[it]
	if !ok || d.version != it.version || d.width != v.width || d.expanded != v.expanded[it.id] {
		text := v.elements.draw(it, min(v.width-2, widestText), v.expanded[it.id])
		d = drawnItem{it.version, v.width, v.expanded[it.id], strings.Split(text, "\n")}
		v.drawn[it] = d
	}
	gutter := "  "
	if it.id == v.selected {
		gutter = blue.Render("▌") + " "
	}
	rows := make([]string, 0, len(d.rows)+1)
	if i > 0 && (!compact(it) || !compact(items[i-1])) {
		rows = append(rows, "")
	}
	for _, row := range d.rows {
		rows = append(rows, gutter+row)
	}
	return rows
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
	if len(items) > 0 {
		i, row := v.top(items)
		for ; i < len(items) && len(out) < v.height; i++ {
			out = append(out, v.rows(items, i)[row:]...)
			row = 0
		}
	}
	if len(out) > v.height {
		out = out[:v.height]
	}
	for len(out) < v.height {
		out = append(out, "")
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

func (v *transcriptView) toStart() {
	if items := v.shown(); len(items) > 0 {
		v.scroll(0)
		v.following, v.topID, v.topRow = false, items[0].id, 0
		v.scroll(0)
	}
}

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
