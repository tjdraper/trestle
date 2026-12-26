package tui

import (
	"regexp"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// row is one row of the screen, and which of it is text to select and copy rather than a bar, a
// border, or the space around it.
type row struct {
	text     string
	from, to int
	// joined is set when the row goes on from the one above, which was only broken to fit. gap is
	// what was between them.
	joined bool
	gap    string
	// skipped is a row with no text at all, such as a rule, which copying leaves out.
	skipped bool
	// targets are what can be chosen in it.
	targets []placedTarget
	// picture is set for a row of an image, which starts at from.
	picture *pictureRow
}

// shifted is the row after something is put in front of its text.
func (r row) shifted(by int) row {
	r.from, r.to = r.from+by, r.to+by
	if len(r.targets) > 0 {
		moved := make([]placedTarget, len(r.targets))
		for i, t := range r.targets {
			moved[i] = placedTarget{t.from + by, t.to + by, t.target}
		}
		r.targets = moved
	}
	return r
}

func textRow(s string) row { return row{text: s, to: ansi.StringWidth(s)} }

func decoration(s string) row { return row{text: s, skipped: true} }

// prefixed puts something that isn't text in front of each row, with first in front of the first.
func prefixed(rows []row, first, rest string) []row {
	out := make([]row, len(rows))
	for i, r := range rows {
		prefix := rest
		if i == 0 {
			prefix = first
		}
		r.text = prefix + r.text
		out[i] = r.shifted(ansi.StringWidth(prefix))
	}
	return out
}

// indented is prefixed for a prefix that's part of the text, such as a list's bullets. A row that
// only goes on from the one above still leaves it out.
func indented(rows []row, first, rest string) []row {
	out := prefixed(rows, first, rest)
	for i := range out {
		if !out[i].joined && !out[i].skipped {
			out[i].from = rows[i].from
		}
	}
	return out
}

func marked(mark string, rows []row) []row {
	return prefixed(rows, mark, strings.Repeat(" ", ansi.StringWidth(mark)))
}

const styleReset = "\x1b[m"

// filled puts a fill behind a row, as wide as width. Text with a fill of its own keeps it.
func (r row) filled(fill role, width int) row {
	r.text = onFill(r.text, fill, width)
	return r
}

func onFill(s string, fill role, width int) string {
	open := "\x1b[48;5;" + strconv.Itoa(int(fill)) + "m"
	return open + strings.ReplaceAll(padded(s, width), styleReset, styleReset+open) + styleReset
}

var fillEnds = regexp.MustCompile(`(\x1b\[38;5;(\d+)m)(?:` + edgeStart + `|` + edgeEnd + `)`)

// plainText is a row's text without styling, or the ends of the fills in it.
func plainText(s string) string {
	s = fillEnds.ReplaceAllStringFunc(s, func(found string) string {
		m := fillEnds.FindStringSubmatch(found)
		if n, _ := strconv.Atoi(m[2]); role(n).isFill() { //nolint:gosec // G115: only roles are written as indexed colors.
			return m[1]
		}
		return found
	})
	return ansi.Strip(s)
}

// between is the row's text in some of its columns.
func (r row) between(from, to int) string {
	from, to = max(from, r.from), min(to, r.to)
	if from >= to {
		return ""
	}
	return strings.ReplaceAll(plainText(ansi.Cut(r.text, from, to)), "\u00a0", " ")
}

// span is a run of text in one style.
type span struct {
	text  string
	style lipgloss.Style
	// to is what choosing it goes to, or nil.
	to *target
}

type cell struct {
	text  string
	width int
	span  int
}

// cellsOf splits spans into what the terminal draws in one place.
func cellsOf(spans []span) []cell {
	var out []cell
	for i, s := range spans {
		for rest := s.text; rest != ""; {
			if c := rest[0]; c < 0x80 && (len(rest) == 1 || rest[1] < 0x80) {
				w := 1
				if c < 0x20 {
					w = 0
				}
				out = append(out, cell{rest[:1], w, i})
				rest = rest[1:]
				continue
			}
			cluster, w := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
			if cluster == "" {
				break
			}
			out = append(out, cell{cluster, w, i})
			rest = rest[len(cluster):]
		}
	}
	return out
}

type wrapping int

const (
	atWords wrapping = iota
	// anywhere fills each row, for code, where spaces matter.
	anywhere
)

// flow lays spans out in rows no wider than width.
func flow(spans []span, width int, wrap wrapping) []row {
	width = max(width, 1)
	var out []row
	joined, gap := false, ""
	emit := func(cells []cell) {
		r := row{joined: joined, gap: gap}
		var text strings.Builder
		for i := 0; i < len(cells); {
			j, run, start := i, "", r.to
			for ; j < len(cells) && cells[j].span == cells[i].span; j++ {
				run += cells[j].text
				r.to += cells[j].width
			}
			s := spans[cells[i].span]
			style := s.style
			if s.to != nil {
				if s.to.kind == toWeb {
					style = style.Hyperlink(s.to.where)
				}
				if n := len(r.targets); n > 0 && r.targets[n-1].target == s.to && r.targets[n-1].to == start {
					r.targets[n-1].to = r.to
				} else {
					r.targets = append(r.targets, placedTarget{start, r.to, s.to})
				}
			}
			text.WriteString(style.Render(run))
			i = j
		}
		r.text = text.String()
		out = append(out, r)
	}

	cells := cellsOf(spans)
	start, used, breakAt := 0, 0, -1
	for i := 0; i < len(cells); i++ {
		c := cells[i]
		if c.text == "\n" {
			emit(cells[start:i])
			start, used, breakAt, joined, gap = i+1, 0, -1, false, ""
			continue
		}
		if used+c.width <= width || i == start {
			used += c.width
			if i > start && wrap == atWords && breaksAfter(c) {
				breakAt = i + 1
			}
			continue
		}
		end := i
		if wrap == atWords && c.text != " " && breakAt > start {
			end = breakAt
		}
		next, last := end, end
		if wrap == atWords {
			for next < len(cells) && cells[next].text == " " {
				next++
			}
			for last > start+1 && cells[last-1].text == " " {
				last--
			}
		}
		emit(cells[start:last])
		joined, gap = true, ""
		for _, dropped := range cells[last:next] {
			gap += dropped.text
		}
		start, used, breakAt, i = next, 0, -1, next-1
	}
	// Spaces that only ran over the edge leave nothing to put in a row of its own.
	if start < len(cells) || !joined || len(out) == 0 {
		emit(cells[start:])
	}
	return out
}

func breaksAfter(c cell) bool {
	return c.text == " " || c.text == "-" || c.text == "/" || c.width > 1
}

// words lays out text in one style.
func words(style lipgloss.Style, s string, width int) []row {
	return flow([]span{{text: s, style: style}}, width, atWords)
}

func rowTexts(rows []row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.text
	}
	return out
}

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

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
