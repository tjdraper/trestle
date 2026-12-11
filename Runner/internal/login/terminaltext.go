package login

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const esc = 0x1b

var urlPattern = regexp.MustCompile(`https?://[^\s<>"'` + "`" + `]+`)

// terminalText is what a terminal would show of raw: escape sequences and control characters
// removed, and line breaks as \n. A hyperlink whose text isn't its link gets the link after it, so
// the link survives as text.
func terminalText(raw []byte) string {
	var out strings.Builder
	link, linkStart := "", 0
	for i := 0; i < len(raw); {
		c := raw[i]
		switch {
		case c == esc && i+1 < len(raw) && raw[i+1] == ']':
			body, next, ok := operatingSystemCommand(raw, i+2)
			if !ok {
				return out.String()
			}
			i = next
			// A hyperlink opens with ESC ] 8 ; params ; URI and closes with an empty URI.
			rest, isHyperlink := strings.CutPrefix(body, "8;")
			if !isHyperlink {
				continue
			}
			_, uri, _ := strings.Cut(rest, ";")
			if uri != "" {
				link, linkStart = uri, out.Len()
				continue
			}
			if link != "" && urlPattern.FindString(link) == link && !strings.Contains(out.String()[linkStart:], link) {
				out.WriteString(" " + link)
			}
			link = ""
		case c == esc && i+1 < len(raw) && raw[i+1] == '[':
			// A control sequence ends with a byte from @ to ~.
			j := i + 2
			for j < len(raw) && (raw[j] < 0x40 || raw[j] > 0x7e) {
				j++
			}
			i = j + 1
		case c == esc:
			i += 2
		case c == '\n':
			out.WriteByte('\n')
			i++
		case c == '\t':
			out.WriteByte(' ')
			i++
		default:
			r, size := utf8.DecodeRune(raw[i:])
			if r != utf8.RuneError && !unicode.IsControl(r) {
				out.WriteRune(r)
			}
			i += size
		}
	}
	return out.String()
}

// operatingSystemCommand reads the body of the sequence starting at start, up to its BEL or ESC \,
// and returns where the next byte after it is. ok is false when it hasn't ended yet.
func operatingSystemCommand(raw []byte, start int) (body string, next int, ok bool) {
	for j := start; j < len(raw); j++ {
		switch {
		case raw[j] == 0x07:
			return string(raw[start:j]), j + 1, true
		case raw[j] == esc && j+1 < len(raw) && raw[j+1] == '\\':
			return string(raw[start:j]), j + 2, true
		}
	}
	return "", len(raw), false
}

// firstURL is the first web link in text.
func firstURL(text string) string {
	return strings.TrimRight(urlPattern.FindString(text), ".,;:!?)")
}
