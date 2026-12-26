package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// highlightLimit is the longest code worth highlighting, in bytes.
const highlightLimit = 100_000

// codeBlock draws code on a fill, with its language above it.
func codeBlock(code, language string, width int) []row {
	code = strings.TrimRight(string(clean(code)), "\n")
	return onCode(flow(highlighted(code, language), width-2, anywhere), cleanText(language).line(), width)
}

// onCode puts rows no wider than width less 2 on code's fill.
func onCode(rows []row, title string, width int) []row {
	out := make([]row, 0, len(rows)+1)
	if title != "" {
		r := decoration(" " + dim.Render(cut(title, width-2)))
		out = append(out, r.filled(fillCode, width))
	}
	for _, r := range prefixed(rows, " ", " ") {
		out = append(out, r.filled(fillCode, width))
	}
	return out
}

func highlighted(code, language string) []span {
	lexer := lexers.Get(language)
	if language == "" || lexer == nil || len(code) > highlightLimit {
		return []span{{text: code, style: plain}}
	}
	tokens, err := chroma.Coalesce(lexer).Tokenise(nil, code)
	if err != nil {
		return []span{{text: code, style: plain}}
	}
	var out []span
	left := len(code)
	for _, t := range tokens.Tokens() {
		// Some lexers end the code with a line break it didn't have.
		t.Value = t.Value[:min(len(t.Value), left)]
		left -= len(t.Value)
		out = append(out, span{text: t.Value, style: codeStyle(t.Type)})
	}
	return out
}

func codeStyle(t chroma.TokenType) lipgloss.Style {
	switch {
	case t.InCategory(chroma.Comment):
		return dim
	case t.InCategory(chroma.Keyword), t.InSubCategory(chroma.OperatorWord):
		return textIn(roleKeyword)
	case t.InSubCategory(chroma.LiteralString):
		return textIn(roleString)
	case t.InSubCategory(chroma.LiteralNumber):
		return textIn(roleNumber)
	}
	switch t {
	case chroma.NameFunction, chroma.NameClass, chroma.NameTag, chroma.NameBuiltin, chroma.NameDecorator, chroma.NameAttribute:
		return textIn(roleName)
	case chroma.GenericInserted:
		return green
	case chroma.GenericDeleted:
		return red
	case chroma.GenericHeading, chroma.GenericSubheading:
		return bold
	}
	return plain
}
