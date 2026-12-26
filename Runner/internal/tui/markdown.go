package tui

import (
	"bytes"
	"strconv"
	"strings"
	"sync"

	"charm.land/lipgloss/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var parseMarkdown = sync.OnceValue(func() func(source []byte) ast.Node {
	parser := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()
	return func(source []byte) ast.Node { return parser.Parse(text.NewReader(source)) }
})

// markdown draws Markdown as rows.
type markdown struct {
	source []byte
	// keepsLines keeps each line break, as a person typing a prompt means it. An agent's Markdown
	// breaks lines anywhere in a paragraph.
	keepsLines bool
	// from draws what isn't text, and is nil where nothing can be chosen.
	from *elements
	// pictures are the images in the paragraph being drawn.
	pictures []*picture
}

func (e *elements) markdown(s string, width int, keepsLines bool) []row {
	m := markdown{source: []byte(withoutControlEntities(s)), keepsLines: keepsLines, from: e}
	return m.blocks(parseMarkdown()(m.source), max(width, 10), plain, false)
}

// blocks draws a node's blocks, with a gap between them unless they're a tight list's.
func (m *markdown) blocks(parent ast.Node, width int, style lipgloss.Style, tight bool) []row {
	var out []row
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		rows := m.block(n, width, style)
		if len(rows) == 0 {
			continue
		}
		if len(out) > 0 && !tight {
			out = append(out, row{})
		}
		out = append(out, rows...)
	}
	return out
}

func (m *markdown) block(n ast.Node, width int, style lipgloss.Style) []row {
	switch n := n.(type) {
	case *ast.Heading:
		style = style.Bold(true)
		switch {
		case n.Level == 1:
			style = style.Underline(true)
		case n.Level > 2:
			style = style.Foreground(roleDim.color())
		}
		return m.paragraph(n, width, style)
	case *ast.Paragraph, *ast.TextBlock:
		return m.paragraph(n, width, style)
	case *ast.Blockquote:
		bar := hairline.Render("┃") + " "
		return prefixed(m.blocks(n, width-2, style.Foreground(roleDim.color()), false), bar, bar)
	case *ast.List:
		return m.list(n, width, style)
	case *ast.FencedCodeBlock:
		return codeBlock(m.lines(n), string(clean(string(n.Language(m.source)))), width)
	case *ast.CodeBlock:
		return codeBlock(m.lines(n), "", width)
	case *ast.HTMLBlock:
		// Tags are never acted on, and a reply that has some shows them.
		source := m.lines(n)
		if n.HasClosure() {
			source += string(n.ClosureLine.Value(m.source))
		}
		return words(style, strings.TrimRight(string(clean(source)), "\n"), width)
	case *ast.ThematicBreak:
		return []row{decoration(hairline.Render(strings.Repeat("─", width)))}
	case *east.Table:
		return m.table(n, width, style)
	}
	return m.blocks(n, width, style, false)
}

// paragraph is its text, with the images in it underneath.
func (m *markdown) paragraph(n ast.Node, width int, style lipgloss.Style) []row {
	before := m.pictures
	m.pictures = nil
	spans := m.spans(n, style)
	pictures := m.pictures
	m.pictures = before
	var out []row
	if strings.TrimSpace(textOf(spans)) != "" {
		out = flow(spans, width, atWords)
	}
	for _, p := range pictures {
		out = append(out, m.from.picture(p, width)...)
	}
	return out
}

func textOf(spans []span) string {
	var out strings.Builder
	for _, s := range spans {
		out.WriteString(s.text)
	}
	return out.String()
}

// spans are what's in a paragraph, a heading, or a table's cell.
func (m *markdown) spans(parent ast.Node, style lipgloss.Style) []span {
	spans := m.inline(parent, style, nil)
	if m.from == nil {
		return spans
	}
	return m.withTargets(spans)
}

func (m *markdown) lines(n ast.Node) string {
	var out bytes.Buffer
	for i := range n.Lines().Len() {
		segment := n.Lines().At(i)
		out.Write(segment.Value(m.source))
	}
	return out.String()
}

func (m *markdown) list(n *ast.List, width int, style lipgloss.Style) []row {
	last := strconv.Itoa(n.Start + n.ChildCount() - 1)
	var out []row
	number := n.Start
	for item := n.FirstChild(); item != nil; item = item.NextSibling() {
		mark := "• "
		if n.IsOrdered() {
			mark = strconv.Itoa(number) + string(n.Marker) + " "
			mark = strings.Repeat(" ", max(len(last)+2-len(mark), 0)) + mark
			number++
		}
		rest := strings.Repeat(" ", lipgloss.Width(mark))
		rows := m.blocks(item, width-len(rest), style, n.IsTight)
		if len(rows) == 0 {
			rows = []row{{}}
		}
		if len(out) > 0 && !n.IsTight {
			out = append(out, row{})
		}
		out = append(out, indented(rows, dim.Render(mark), rest)...)
	}
	return out
}

// inline draws what's in a paragraph as spans. to is what it's all a link to, or nil.
func (m *markdown) inline(parent ast.Node, style lipgloss.Style, to *target) []span {
	var out []span
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch n := n.(type) {
		case *ast.Text:
			out = append(out, span{unescaped(n.Segment.Value(m.source)), style, to})
			switch {
			case n.HardLineBreak(), n.SoftLineBreak() && m.keepsLines:
				out = append(out, span{"\n", style, nil})
			case n.SoftLineBreak():
				out = append(out, span{" ", style, to})
			}
		case *ast.String:
			out = append(out, span{string(clean(string(n.Value))), style, to})
		case *ast.CodeSpan:
			out = append(out, m.code(n, style, to)...)
		case *ast.Emphasis:
			inner := style.Italic(true)
			if n.Level > 1 {
				inner = style.Bold(true)
			}
			out = append(out, m.inline(n, inner, to)...)
		case *east.Strikethrough:
			out = append(out, m.inline(n, style.Strikethrough(true), to)...)
		case *east.TaskCheckBox:
			mark := "☐ "
			if n.IsChecked {
				mark = "☑ "
			}
			out = append(out, span{mark, style, nil})
		case *ast.Link:
			out = append(out, m.link(n, n.Destination, style)...)
		case *ast.AutoLink:
			shown, address := string(clean(string(n.Label(m.source)))), n.URL(m.source)
			leads := targetOf(address)
			if leads != nil && leads.kind == toSession {
				out = append(out, m.card(leads, "")...)
				continue
			}
			if leads != nil {
				leads.isWhole = leads.where == shown
			}
			out = append(out, span{shown, style.Underline(true), leads})
		case *ast.Image:
			if m.from != nil && !m.isInTable(n) {
				if p := m.image(n); p != nil {
					m.pictures = append(m.pictures, p)
					continue
				}
			}
			out = append(out, span{"Image: ", dim, nil})
			out = append(out, m.link(n, n.Destination, style)...)
		case *ast.RawHTML:
			for i := range n.Segments.Len() {
				segment := n.Segments.At(i)
				out = append(out, span{string(clean(string(segment.Value(m.source)))), style, to})
			}
		default:
			out = append(out, m.inline(n, style, to)...)
		}
	}
	return out
}

// isInTable is whether a node is in a table's cell, where a picture has no room.
func (m *markdown) isInTable(n ast.Node) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Kind() == east.KindTableCell {
			return true
		}
	}
	return false
}

// image is the picture a Markdown image names, on the web or on the runner's computer.
func (m *markdown) image(n *ast.Image) *picture {
	where, alt := string(clean(string(n.Destination))), cleanText(textOf(m.inline(n, plain, nil))).line()
	if path := pathInAddress(where); path != "" {
		return m.from.pictureNamed(onRunner, path, alt)
	}
	if webLink(n.Destination) == "" {
		return nil
	}
	return m.from.pictureNamed(onWeb, where, alt)
}

func (m *markdown) code(n *ast.CodeSpan, style lipgloss.Style, to *target) []span {
	var code strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			code.Write(t.Segment.Value(m.source))
		}
	}
	shown := strings.ReplaceAll(string(clean(code.String())), "\n", " ")
	if to == nil && m.from != nil {
		if to = targetInCode(shown); to != nil {
			if to.kind == toSession {
				return m.card(to, "")
			}
			style = style.Underline(true)
		}
	}
	edge := textIn(fillCode)
	return []span{{edgeStart, edge, nil}, {shown, style.Background(fillCode.color()), to}, {edgeEnd, edge, nil}}
}

// link shows where a link goes, unless its text already does.
func (m *markdown) link(n ast.Node, destination []byte, style lipgloss.Style) []span {
	to := targetOf(destination)
	if to != nil && to.kind == toSession {
		return m.card(to, cleanText(textOf(m.inline(n, plain, nil))).line())
	}
	text := m.inline(n, style.Underline(true), to)
	where, shown := string(clean(string(destination))), textOf(text)
	if to != nil {
		to.isWhole = shown == where
	}
	bare := func(address string) string {
		_, rest, ok := strings.Cut(address, "://")
		if !ok {
			rest = address
		}
		return strings.TrimSuffix(strings.TrimSpace(rest), "/")
	}
	if where == "" || bare(where) == bare(shown) {
		return text
	}
	return append(text, span{" (" + where + ")", dim, to})
}

// webLink is an address the terminal can open when the person asks it to, or empty for any other
// kind, since what a reply links to can come from anywhere.
func webLink(destination []byte) string {
	where := string(clean(string(destination)))
	for _, scheme := range []string{"https://", "http://", "mailto:"} {
		if strings.HasPrefix(strings.ToLower(where), scheme) && !strings.ContainsAny(where, " \n") {
			return where
		}
	}
	return ""
}

// unescaped is text as Markdown means it, without backslashes before punctuation and with
// character references as their characters.
func unescaped(source []byte) string {
	var out bytes.Buffer
	from := 0
	upTo := func(i int) {
		out.Write(util.ResolveEntityNames(util.ResolveNumericReferences(source[from:i])))
	}
	for i := 0; i+1 < len(source); i++ {
		if source[i] == '\\' && util.IsPunct(source[i+1]) {
			upTo(i)
			out.WriteByte(source[i+1])
			i++
			from = i + 1
		}
	}
	upTo(len(source))
	return string(clean(out.String()))
}
