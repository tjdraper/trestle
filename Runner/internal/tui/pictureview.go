package tui

import (
	"image"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// fittedPicture is a picture scaled to its box, cut into strips for a terminal that draws Sixel.
//
// Bubble Tea encodes a Sixel image again each time a different part of it shows, which takes too long
// to scroll by. A strip that's always drawn whole is encoded once.
type fittedPicture struct{ strips []*strip }

type strip struct {
	picture  *image.RGBA
	at, rows int
	// runsOver is whether it goes on under the strip below it.
	runsOver bool
	// sent is whether it has been drawn, and so encoded.
	sent bool
}

// sixelBand is the height Sixel is drawn in, in pixels. Bubble Tea leaves out what's past the last
// whole one.
const sixelBand = 6

func inStrips(whole *image.RGBA, b box, protocol tea.ImageProtocol) *fittedPicture {
	if protocol != tea.ImageProtocolSixel {
		return &fittedPicture{[]*strip{{picture: whole, rows: b.rows}}}
	}
	step, rows, runsOver := 1, 1, false
	switch {
	case b.cellHeight%sixelBand == 0:
	case b.cellHeight*2%sixelBand == 0:
		step, rows = 2, 2
	default:
		// Each covers what the one above it left out.
		rows, runsOver = 2, true
	}
	out := &fittedPicture{}
	for at := 0; at < b.rows; at += step {
		n := min(rows, b.rows-at)
		part := image.Rect(0, at*b.cellHeight, whole.Rect.Dx(), (at+n)*b.cellHeight)
		out.strips = append(out.strips, &strip{picture: whole.SubImage(part).(*image.RGBA), at: at, rows: n, runsOver: runsOver})
	}
	return out
}

// placedPicture is a picture on the screen, or partly off it.
type placedPicture struct {
	pictureRow
	x, y int
	clip image.Rectangle
}

// strippedAtOnce is how many strips are encoded for one frame, so a large picture appears over a few
// frames rather than holding up the keyboard for one long one.
const strippedAtOnce = 3

// images are the pictures on screen, as Bubble Tea draws them. It reports whether some are left for
// the next frame.
func images(placed []placedPicture) (out []tea.Image, more bool) {
	fresh := 0
	for _, p := range placed {
		fitted := p.picture.fitted[p.box]
		if fitted == nil {
			continue
		}
		for _, s := range fitted.strips {
			y := p.y + s.at
			isShown := y+s.rows > p.clip.Min.Y && y < p.clip.Max.Y && (!s.runsOver || y >= p.clip.Min.Y)
			if !s.sent && len(fitted.strips) > 1 {
				if !isShown {
					continue
				}
				if fresh++; fresh > strippedAtOnce {
					more = true
					continue
				}
			}
			s.sent = true
			if !isShown {
				// Off the screen, it still keeps its encoding for when it's back.
				y = -s.rows - 1
			}
			clip := p.clip
			out = append(out, tea.Image{Image: s.picture, X: p.x, Y: y, Width: p.box.cols, Height: s.rows, Clip: &clip})
		}
	}
	return out, more
}

// moreStrips has the screen drawn again, for the rest of a picture.
type moreStrips struct{}

const nextStripsIn = 25 * time.Millisecond

// unlikeEachOther makes each row's characters differ, without changing how it looks.
//
// Bubble Tea scrolls rows it recognizes by moving them within the terminal, and foot then leaves what
// it had drawn of a Sixel image over the rows above. It recognizes a row by its characters alone, so
// each gets variation selectors that nothing draws. The last two are left out, since they can turn a
// character into an emoji two cells wide.
func unlikeEachOther(screen string) string {
	const selectors = 14
	rows := strings.Split(screen, "\n")
	for y, r := range rows {
		mark := string(rune(0xFE00+y%selectors)) + string(rune(0xFE00+y/selectors%selectors))
		at := firstBlank(r)
		if at < 0 {
			rows[y] = r + " " + mark
			continue
		}
		rows[y] = r[:at+1] + mark + r[at+1:]
	}
	return strings.Join(rows, "\n")
}

// firstBlank is where a row's first space is, outside its styles, or -1. Only a space is marked: a
// terminal draws borders and bars itself, without gaps, only when nothing else is in their cell.
func firstBlank(r string) int {
	for at := 0; at < len(r); {
		if r[at] == ' ' {
			return at
		}
		if end := sequenceEnd(r[at:]); end > 0 {
			at += end
			continue
		}
		_, size := utf8.DecodeRuneInString(r[at:])
		at += size
	}
	return -1
}

// sequenceEnd is how long the escape sequence at the start of s is: a style or a link, the only ones
// a row has.
func sequenceEnd(s string) int {
	if strings.HasPrefix(s, "\x1b[") {
		return strings.IndexByte(s, 'm') + 1
	}
	if strings.HasPrefix(s, "\x1b]") {
		if i := strings.IndexByte(s, '\a'); i >= 0 {
			return i + 1
		}
	}
	return 0
}

// picturesNear are the pictures on screen, or within a screen of it.
func (v *transcriptView) picturesNear() []pictureRow {
	items := v.shown()
	if len(items) == 0 {
		return nil
	}
	i, row := v.top(items)
	from := row - v.height
	for from < 0 && i > 0 {
		i--
		from += len(v.rows(items, i))
	}
	from = max(from, 0)
	var out []pictureRow
	for left := 3 * v.height; i < len(items) && left > 0; i++ {
		rows := v.rows(items, i)
		for ; from < len(rows) && left > 0; from++ {
			if p := rows[from].picture; p != nil && (len(out) == 0 || out[len(out)-1].picture != p.picture) {
				out = append(out, *p)
			}
			left--
		}
		from = 0
	}
	return out
}
