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
}

func drawMarkdown(s string, width int, keepsLines bool) []row {
	m := markdown{source: []byte(withoutControlEntities(s)), keepsLines: keepsLines}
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
		return flow(m.inline(n, style, ""), width, atWords)
	case *ast.Paragraph, *ast.TextBlock:
		return flow(m.inline(n, style, ""), width, atWords)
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

// inline draws what's in a paragraph as spans. link is the address it's all a link to.
func (m *markdown) inline(parent ast.Node, style lipgloss.Style, link string) []span {
	var out []span
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch n := n.(type) {
		case *ast.Text:
			out = append(out, span{unescaped(n.Segment.Value(m.source)), style, link})
			switch {
			case n.HardLineBreak(), n.SoftLineBreak() && m.keepsLines:
				out = append(out, span{"\n", style, ""})
			case n.SoftLineBreak():
				out = append(out, span{" ", style, link})
			}
		case *ast.String:
			out = append(out, span{string(clean(string(n.Value))), style, link})
		case *ast.CodeSpan:
			out = append(out, m.code(n, style, link)...)
		case *ast.Emphasis:
			inner := style.Italic(true)
			if n.Level > 1 {
				inner = style.Bold(true)
			}
			out = append(out, m.inline(n, inner, link)...)
		case *east.Strikethrough:
			out = append(out, m.inline(n, style.Strikethrough(true), link)...)
		case *east.TaskCheckBox:
			mark := "☐ "
			if n.IsChecked {
				mark = "☑ "
			}
			out = append(out, span{mark, style, ""})
		case *ast.Link:
			out = append(out, linked(m.inline(n, style.Underline(true), webLink(n.Destination)), n.Destination)...)
		case *ast.AutoLink:
			shown := string(clean(string(n.Label(m.source))))
			out = append(out, span{shown, style.Underline(true), webLink(n.URL(m.source))})
		case *ast.Image:
			out = append(out, span{"Image: ", dim, ""})
			out = append(out, linked(m.inline(n, style.Underline(true), webLink(n.Destination)), n.Destination)...)
		case *ast.RawHTML:
			for i := range n.Segments.Len() {
				segment := n.Segments.At(i)
				out = append(out, span{string(clean(string(segment.Value(m.source)))), style, link})
			}
		default:
			out = append(out, m.inline(n, style, link)...)
		}
	}
	return out
}

func (m *markdown) code(n *ast.CodeSpan, style lipgloss.Style, link string) []span {
	var code strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			code.Write(t.Segment.Value(m.source))
		}
	}
	shown := strings.ReplaceAll(string(clean(code.String())), "\n", " ")
	edge := textIn(fillCode)
	return []span{{edgeStart, edge, ""}, {shown, style.Background(fillCode.color()), link}, {edgeEnd, edge, ""}}
}

// linked shows where a link goes, unless its text already does.
func linked(text []span, destination []byte) []span {
	where := string(clean(string(destination)))
	var shown strings.Builder
	for _, s := range text {
		shown.WriteString(s.text)
	}
	bare := func(address string) string {
		_, rest, ok := strings.Cut(address, "://")
		if !ok {
			rest = address
		}
		return strings.TrimSuffix(strings.TrimSpace(rest), "/")
	}
	if where == "" || bare(where) == bare(shown.String()) {
		return text
	}
	return append(text, span{" (" + where + ")", dim, ""})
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
