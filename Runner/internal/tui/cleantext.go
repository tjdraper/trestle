package tui

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// cleanText is text from a runner that's safe to print. Agent output can carry text from anywhere,
// and a terminal acts on escape sequences in what it prints, such as setting the clipboard or
// drawing over a permission request, so everything shown is decoded into this type.
type cleanText string

// UnmarshalJSON cleans a string, and takes null, or a value that isn't a string, as empty.
func (t *cleanText) UnmarshalJSON(data []byte) error {
	var s string
	if json.Unmarshal(data, &s) != nil {
		s = ""
	}
	*t = clean(s)
	return nil
}

func clean(s string) cleanText {
	s = strings.ReplaceAll(ansi.Strip(s), "\r\n", "\n")
	return cleanText(strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return r
		case isControl(r):
			return -1
		case isBidiControl(r):
			return '\uFFFD'
		}
		return r
	}, strings.ReplaceAll(s, "\t", "    ")))
}

// line is the text on one line.
func (t cleanText) line() string {
	return strings.Join(strings.Fields(string(t)), " ")
}

func isControl(r rune) bool {
	return r < 0x20 || r >= 0x7f && r < 0xa0
}

// isBidiControl is whether r reorders the text around it, which can make a command read as another.
func isBidiControl(r rune) bool {
	return r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
}

var numericEntity = regexp.MustCompile(`&#([0-9]+|[xX][0-9a-fA-F]+);?`)

// withoutControlEntities takes out Markdown's numeric character references to control characters,
// which the renderer would otherwise turn into the characters cleaning took out.
func withoutControlEntities(markdown string) string {
	return numericEntity.ReplaceAllStringFunc(markdown, func(entity string) string {
		digits, base := strings.TrimSuffix(entity[2:], ";"), 10
		if digits[0] == 'x' || digits[0] == 'X' {
			digits, base = digits[1:], 16
		}
		n, err := strconv.ParseInt(digits, base, 32)
		if err != nil || isControl(rune(n)) || isBidiControl(rune(n)) {
			return "\uFFFD"
		}
		return entity
	})
}
