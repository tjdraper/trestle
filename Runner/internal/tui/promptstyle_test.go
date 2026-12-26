package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// inked writes a letter for how each of a line's letters is drawn.
func inked(line string) string {
	var out strings.Builder
	for _, k := range promptInk(line, true, map[string]bool{"a.go": true}) {
		switch {
		case k.code:
			out.WriteByte('c')
		case k.color == roleAccent:
			out.WriteByte('@')
		case k.color == roleDim:
			out.WriteByte('.')
		case k.underlined:
			out.WriteByte('u')
		case k.bold && k.italic:
			out.WriteByte('x')
		case k.bold:
			out.WriteByte('b')
		case k.italic:
			out.WriteByte('i')
		case k.struck:
			out.WriteByte('s')
		default:
			out.WriteByte(' ')
		}
	}
	return out.String()
}

func TestPromptIsStyledAsTheAppsDo(t *testing.T) {
	t.Parallel()

	for line, want := range map[string]string{
		"a **b** c":       "  ..b..  ",
		"_i_ and *i*":     ".i.     .i.",
		"**_x_**":         "...x...",
		"`**c**` d":       ".ccccc.  ",
		"``a`b`` c":       "..ccc..  ",
		"`open":           "     ",
		"[go](x.y) on":    ".uu......   ",
		"~~no~~":          "..ss..",
		"## Title":        "..bbbbbb",
		"> said":          "......",
		"- item":          ".     ",
		"12. item":        "...     ",
		"snake_case_name": "               ",
		"2 * 3 * 4":       "         ",
		"/review this":    "@@@@@@@     ",
		"see @a.go @b.go": "    @@@@@      ",
		"é **é**":         "  ..b..",
	} {
		// Act
		got := inked(line)

		// Assert
		if got != want {
			t.Errorf("%q is drawn\n%q, want\n%q", line, got, want)
		}
	}
}

func TestReturnInACodeBlockAddsALine(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 80, 30)
	open := s.app.showing
	open.prompt.insert("```go")

	// Act
	s.send(pressed("enter"))
	open.prompt.insert("x := 1")
	s.send(pressed("enter"))
	open.prompt.insert("```")

	// Assert
	if got := open.prompt.area.Value(); got != "```go\nx := 1\n```" {
		t.Fatalf("the box holds %q", got)
	}

	// Act
	s.send(pressed("enter"))

	// Assert
	if got := open.prompt.area.Value(); got != "```go\nx := 1\n```" || !strings.HasPrefix(open.notice, "Not connected") {
		t.Errorf("after the block, Return left %q and said %q", got, open.notice)
	}
}

func TestStyledPromptIsLaidOutAsTheBoxDoes(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"short", "exactly ten", "a much longer line that wraps **over** several rows of the box", "one\n\n- two\n", "日本語のテキストは幅が広い文字です",
		"averyveryverylongwordwithnospacesinitatall", "tail  ", "👩‍👩‍👧 family `code here` and more", "```\ncode\n```",
	} {
		// Arrange
		c := newComposer()
		c.insert(text)
		c.box(12, true)

		// Act
		got := c.drawPrompt(true)
		want := strings.Split(c.area.View(), "\n")

		// Assert
		if len(got) != c.area.Height() {
			t.Errorf("%q takes %d rows, want %d", text, len(got), c.area.Height())
		}
		cursors := 0
		for i := range got {
			if a, b := strings.TrimRight(ansi.Strip(got[i]), " "), strings.TrimRight(ansi.Strip(want[i]), " "); a != b {
				t.Errorf("%q, row %d is %q, want %q", text, i, a, b)
			}
			if w := ansi.StringWidth(got[i]); w > c.area.Width() {
				t.Errorf("%q, row %d is %d wide", text, i, w)
			}
			cursors += strings.Count(got[i], "\x1b[7m")
		}
		if cursors != 1 {
			t.Errorf("%q shows %d cursors: %q", text, cursors, got)
		}
	}
}
