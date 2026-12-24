package tui

import (
	"regexp"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
)

// markdown renders Markdown at a width. A renderer is kept for each width, since making one is slow
// next to rendering a short message.
type markdown struct {
	renderers map[rendererKey]*glamour.TermRenderer
}

type rendererKey struct {
	width int
	// keepsLines keeps each line break, as a person typing a prompt means it. An agent's Markdown
	// breaks lines anywhere in a paragraph.
	keepsLines bool
}

func (m *markdown) render(text string, width int) string {
	return m.renderAs(text, rendererKey{width: max(width, 20)})
}

func (m *markdown) renderAs(text string, key rendererKey) string {
	width := key.width
	r := m.renderers[key]
	if r == nil {
		options := []glamour.TermRendererOption{
			glamour.WithStyles(markdownStyle()),
			glamour.WithChromaFormatter("terminal16"),
			glamour.WithWordWrap(width),
		}
		if key.keepsLines {
			options = append(options, glamour.WithPreservedNewLines())
		}
		var err error
		r, err = glamour.NewTermRenderer(options...)
		if err != nil {
			return wrapped(text, width)
		}
		if m.renderers == nil {
			m.renderers = map[rendererKey]*glamour.TermRenderer{}
		}
		m.renderers[key] = r
	}
	out, err := r.Render(withLiteralTags(withoutControlEntities(text)))
	if err != nil {
		return wrapped(text, width)
	}
	return trimmedLines(out)
}

var openingTag = regexp.MustCompile(`<[a-zA-Z/!?]`)

// autolink is Markdown's <https://…>, which isn't HTML.
var autolink = regexp.MustCompile(`^<[a-zA-Z][a-zA-Z0-9+.-]*:[^\s<>]*>`)

// withLiteralTags escapes HTML tags outside code, since Glamour leaves tags out, and a reply that
// names one should show it. Tags are never acted on either way.
func withLiteralTags(markdown string) string {
	lines := strings.Split(markdown, "\n")
	fence := ""
	for i, line := range lines {
		start := strings.TrimLeft(line, " >")
		switch {
		case fence != "":
			if strings.HasPrefix(start, fence) {
				fence = ""
			}
			continue
		case strings.HasPrefix(start, "```"), strings.HasPrefix(start, "~~~"):
			fence = start[:3]
			continue
		case strings.HasPrefix(line, "    "):
			continue
		}
		parts := strings.Split(line, "`")
		for j := range parts {
			// Every other part is between backticks, unless its closing one is missing.
			if j%2 == 1 && j < len(parts)-1 {
				continue
			}
			part := parts[j]
			parts[j] = ""
			for {
				at := openingTag.FindStringIndex(part)
				if at == nil {
					break
				}
				escape := "\\"
				if autolink.MatchString(part[at[0]:]) || at[0] > 0 && part[at[0]-1] == '\\' {
					escape = ""
				}
				parts[j] += part[:at[0]] + escape + part[at[0]:at[1]]
				part = part[at[1]:]
			}
			parts[j] += part
		}
		lines[i] = strings.Join(parts, "`")
	}
	return strings.Join(lines, "\n")
}

// trimmedLines takes out the spaces Glamour fills each line with, and the blank lines around it all.
func trimmedLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func ptr[T any](v T) *T { return &v }

func colored(color string) ansi.StylePrimitive {
	return ansi.StylePrimitive{Color: ptr(color)}
}

// markdownStyle is Glamour's style in the terminal's own colors.
func markdownStyle() ansi.StyleConfig {
	heading := func(prefix string) ansi.StyleBlock {
		return ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Prefix: prefix, Bold: ptr(true)}}
	}
	return ansi.StyleConfig{
		Heading:    ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{BlockSuffix: "\n", Bold: ptr(true), Color: ptr("4")}},
		H1:         heading("# "),
		H2:         heading("## "),
		H3:         heading("### "),
		H4:         heading("#### "),
		H5:         heading("##### "),
		H6:         heading("###### "),
		BlockQuote: ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Faint: ptr(true)}, Indent: ptr(uint(1)), IndentToken: ptr("│ ")},
		List:       ansi.StyleList{LevelIndent: 2},

		Emph:           ansi.StylePrimitive{Italic: ptr(true)},
		Strong:         ansi.StylePrimitive{Bold: ptr(true)},
		Strikethrough:  ansi.StylePrimitive{CrossedOut: ptr(true)},
		HorizontalRule: ansi.StylePrimitive{Faint: ptr(true), Format: "\n────────\n"},
		Item:           ansi.StylePrimitive{BlockPrefix: "• "},
		Enumeration:    ansi.StylePrimitive{BlockPrefix: ". "},
		Task:           ansi.StyleTask{Ticked: "[✓] ", Unticked: "[ ] "},

		Link:      ansi.StylePrimitive{Color: ptr("6"), Underline: ptr(true)},
		LinkText:  ansi.StylePrimitive{Color: ptr("6")},
		Image:     ansi.StylePrimitive{Color: ptr("6"), Underline: ptr(true)},
		ImageText: ansi.StylePrimitive{Faint: ptr(true), Format: "Image: {{.text}}"},

		Code: ansi.StyleBlock{StylePrimitive: colored("3")},
		CodeBlock: ansi.StyleCodeBlock{
			StyleBlock: ansi.StyleBlock{Margin: ptr(uint(2))},
			// These are the values Chroma's 16-color formatter prints as the terminal's own colors.
			Chroma: &ansi.Chroma{
				Comment:             ansi.StylePrimitive{Color: ptr("#007f7f"), Italic: ptr(true)},
				CommentPreproc:      colored("#007f7f"),
				Keyword:             colored("#7f007f"),
				KeywordReserved:     colored("#7f007f"),
				KeywordNamespace:    colored("#7f007f"),
				KeywordType:         colored("#7f7fe0"),
				NameTag:             colored("#00007f"),
				NameClass:           colored("#7f7fe0"),
				NameFunction:        colored("#00007f"),
				NameDecorator:       colored("#7f7fe0"),
				LiteralNumber:       colored("#7f7fe0"),
				LiteralString:       colored("#007f00"),
				LiteralStringEscape: colored("#007f7f"),
				GenericDeleted:      colored("#7f0000"),
				GenericInserted:     colored("#007f00"),
			},
		},
		Table: ansi.StyleTable{},
	}
}
