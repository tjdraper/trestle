package tui

import (
	"regexp"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ink is how a letter of the prompt is drawn.
type ink struct {
	bold, italic, struck, underlined, code bool
	color                                  role
}

func (k ink) style() lipgloss.Style {
	style := plain.Bold(k.bold).Italic(k.italic).Strikethrough(k.struck).Underline(k.underlined)
	if k.color != 0 {
		style = style.Foreground(k.color.color())
	}
	if k.code {
		style = style.Background(fillCode.color())
	}
	return style
}

// fence is a fenced code block's first and last lines. last is -1 until its closing line is typed.
type fence struct{ first, last int }

var fenceStart = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")

func fencesIn(lines []string) []fence {
	var fences []fence
	marker := ""
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case marker == "":
			if m := fenceStart.FindStringSubmatch(line); m != nil {
				marker = m[1]
				fences = append(fences, fence{i, -1})
			}
		// CommonMark closes a fence with at least as many of the same character, and nothing after.
		case len(trimmed) >= len(marker) && strings.Trim(trimmed, marker[:1]) == "":
			fences[len(fences)-1].last, marker = i, ""
		}
	}
	return fences
}

// isInFence is whether the cursor is in a code block, where Return adds a line. The line that opens
// one counts as inside it, and the line that closes it doesn't.
func (c *composer) isInFence() bool {
	at := c.area.Line()
	for _, f := range fencesIn(strings.Split(c.area.Value(), "\n")) {
		if at >= f.first && (f.last < 0 || at < f.last) {
			return true
		}
	}
	return false
}

var (
	headingMark = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]|$)`)
	quoteMark   = regexp.MustCompile(`^ {0,3}(>(?: ?>)*)`)
	listMark    = regexp.MustCompile(`^\s*([-*+]|\d{1,9}[.)])[ \t]`)
)

// promptInk styles a line of the prompt outside a code block, by the same rules as the apps' prompt
// boxes. Its marks stay, only dimmer.
func promptInk(line string, isFirst bool, mentions map[string]bool) []ink {
	text := []rune(line)
	inks := make([]ink, len(text))
	paint := func(from, to int, change func(*ink)) {
		for i := from; i < to; i++ {
			change(&inks[i])
		}
	}
	mark := func(from, to int) { paint(from, to, func(k *ink) { k.color = roleDim }) }
	from := 0
	// What these match is ASCII, or space before it, so its bytes and characters are the same.
	if m := headingMark.FindStringSubmatchIndex(line); m != nil {
		paint(0, len(text), func(k *ink) { k.bold = true })
		mark(m[2], m[3])
		from = m[1]
	} else if quoteMark.MatchString(line) {
		mark(0, len(text))
	} else if m := listMark.FindStringSubmatchIndex(line); m != nil {
		start := len([]rune(line[:m[2]]))
		mark(start, start+m[3]-m[2])
	}

	// Code first, since nothing inside it is Markdown.
	for i := from; i < len(text); {
		n := runOf(text, i, '`')
		if n == 0 {
			i++
			continue
		}
		end := i + n
		for end < len(text) && runOf(text, end, '`') != n {
			end += max(runOf(text, end, '`'), 1)
		}
		if end >= len(text) {
			i += n
			continue
		}
		mark(i, i+n)
		paint(i+n, end, func(k *ink) { k.code, k.color = true, 0 })
		mark(end, end+n)
		// The marks aren't code, but nothing else can start or end in them.
		i = end + n
	}
	isCode := make([]bool, len(text))
	for i := range text {
		isCode[i] = inks[i].code || text[i] == '`'
	}
	hasCode := func(from, to int) bool {
		for i := from; i < to; i++ {
			if isCode[i] {
				return true
			}
		}
		return false
	}
	for i := from; i < len(text); i++ {
		if end, label := linkAt(text, i); end > 0 && !hasCode(i, i+1) && !hasCode(label, end) {
			paint(i+1, label, func(k *ink) { k.underlined = true })
			mark(i, i+1)
			mark(label, end)
			i = end - 1
		}
	}
	for _, w := range []struct {
		mark  string
		style func(*ink)
	}{
		{"**", func(k *ink) { k.bold = true }}, {"__", func(k *ink) { k.bold = true }},
		{"*", func(k *ink) { k.italic = true }}, {"_", func(k *ink) { k.italic = true }},
		{"~~", func(k *ink) { k.struck = true }},
	} {
		n := len(w.mark)
		for i := from; i < len(text); {
			end := wrappedAt(text, i, []rune(w.mark))
			if end < 0 || isCode[i] || isCode[end] {
				i++
				continue
			}
			paint(i+n, end, w.style)
			mark(i, i+n)
			mark(end, end+n)
			i = end + n
		}
	}

	if isFirst && len(text) > 1 && text[0] == '/' && !unicode.IsSpace(text[1]) {
		for i := 0; i < len(text) && !unicode.IsSpace(text[i]); i++ {
			inks[i] = ink{color: roleAccent}
		}
	}
	for i := range text {
		if _, length := mentionAt(text, i, mentions); length > 0 && !isCode[i] {
			paint(i, i+length, func(k *ink) { *k = ink{color: roleAccent} })
		}
	}
	return inks
}

func runOf(text []rune, at int, r rune) int {
	n := 0
	for at+n < len(text) && text[at+n] == r {
		n++
	}
	return n
}

// linkAt is the end of a link that starts at a place, and of the text in its brackets.
func linkAt(text []rune, at int) (end, label int) {
	if text[at] != '[' {
		return 0, 0
	}
	label = at + 1
	for label < len(text) && text[label] != ']' {
		label++
	}
	if label == at+1 || label+1 >= len(text) || text[label+1] != '(' {
		return 0, 0
	}
	for end = label + 2; end < len(text) && text[end] != ')'; end++ {
		if unicode.IsSpace(text[end]) {
			return 0, 0
		}
	}
	if end >= len(text) || end == label+2 {
		return 0, 0
	}
	return end + 1, label
}

// wrappedAt is where the mark that closes the one at a place starts, or -1. A single * or _ in the
// middle of a word is part of it, as in a file's name.
func wrappedAt(text []rune, at int, mark []rune) int {
	n := len(mark)
	is := func(i int) bool { return i >= 0 && i+n <= len(text) && string(text[i:i+n]) == string(mark) }
	joins := func(i int) bool {
		return i >= 0 && i < len(text) && (text[i] == mark[0] || text[i] == '_' || unicode.IsLetter(text[i]) || unicode.IsDigit(text[i]))
	}
	touches := func(i int) bool {
		return i >= 0 && i < len(text) && !unicode.IsSpace(text[i]) && (n > 1 || text[i] != mark[0])
	}
	if !is(at) || !touches(at+n) || n == 1 && joins(at-1) {
		return -1
	}
	for end := at + n + 1; end < len(text); end++ {
		if is(end) && touches(end-1) && (n > 1 || !joins(end+1)) {
			return end
		}
	}
	return -1
}

// drawPrompt draws the rows of the prompt that show, which the text box itself draws in one style.
func (c *composer) drawPrompt(focused bool) []string {
	area := &c.area
	value := area.Value()
	if value == "" {
		return strings.Split(area.View(), "\n")
	}
	lines := strings.Split(value, "\n")
	fences := fencesIn(lines)
	inCode := func(line int) (isCode, isEdge bool) {
		for _, f := range fences {
			// One without its closing line yet stays plain until it's complete.
			if line >= f.first && line <= f.last {
				return true, line == f.first || line == f.last
			}
		}
		return false, false
	}
	selectedFrom, selectedTo, hasSelection := area.Selection()
	isSelected := func(line, col int) bool {
		return hasSelection && (line > selectedFrom.Row || line == selectedFrom.Row && col >= selectedFrom.Col) &&
			(line < selectedTo.Row || line == selectedTo.Row && col < selectedTo.Col)
	}

	var out []string
	inks, inksOf := []ink(nil), -1
	at := area.PositionAt(0, 0)
	for y := range area.Height() {
		next := area.PositionAt(0, y+1)
		text := []rune(lines[at.Row])
		end := len(text)
		isLast := next.Row != at.Row || area.ScrollYOffset()+y+1 >= c.whole.Height()
		if !isLast {
			end = next.Col
		}
		isCode, isEdge := inCode(at.Row)
		if inksOf != at.Row {
			inksOf = at.Row
			if isCode {
				inks = make([]ink, len(text))
				for i := range inks {
					inks[i].code = true
					if isEdge {
						inks[i].color = roleDim
					}
				}
			} else {
				inks = promptInk(lines[at.Row], at.Row == 0, c.mentions)
			}
		}
		cursor := -1
		if col := area.Column(); focused && !hasSelection && area.Line() == at.Row && col >= at.Col && (col < end || isLast) {
			cursor = min(col, len(text))
		}
		out = append(out, drawPromptRow(text, inks, at.Col, end, cursor, area.Width(), isCode, func(col int) bool { return isSelected(at.Row, col) }))
		at = next
	}
	return out
}

func drawPromptRow(text []rune, inks []ink, from, end, cursor, width int, isCode bool, isSelected func(col int) bool) string {
	var spans []span
	add := func(s string, style lipgloss.Style) { spans = append(spans, span{text: s, style: style}) }
	used := 0
	for i := from; i < end; {
		cluster, w := ansi.FirstGraphemeCluster(string(text[i:min(end, i+32)]), ansi.GraphemeWidth)
		n := max(len([]rune(cluster)), 1)
		if used+w > width {
			break
		}
		j := i + n
		style := inks[i].style()
		switch {
		case cursor >= i && cursor < j:
			style = style.Reverse(true)
		case isSelected(i):
			style = style.Background(fillSelected.color())
		default:
			// A run in one style is one span.
			for j < end && inks[j] == inks[i] && text[j] < 0x80 && text[j-1] < 0x80 && j != cursor && !isSelected(j) && used+w < width {
				j++
				w++
			}
		}
		add(string(text[i:j]), style)
		used += w
		i = j
	}
	if cursor >= end && used < width {
		add(" ", plain.Reverse(true))
		used++
	}
	if isCode && used < width {
		add(strings.Repeat(" ", width-used), ink{code: true}.style())
	}
	var out strings.Builder
	for _, s := range spans {
		out.WriteString(s.style.Render(s.text))
	}
	return out.String()
}
