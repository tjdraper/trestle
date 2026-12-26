package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestMarkdownFitsItsWidth(t *testing.T) {
	t.Parallel()

	source := "# A heading that is long enough to wrap\n\n1. One with `some code` and **bold** words\n   - [x] nested, 日本語のテキスト as well\n\n> quoted\n> > twice\n\n" +
		"| Name | What it does when it is described at length |\n| --- | --- |\n| `a` | " + strings.Repeat("words ", 20) + "|\n\n```\n" + strings.Repeat("x", 90) + "\n```\n\nhttps://example.com/" + strings.Repeat("a", 90)
	for width := 10; width < 120; width++ {
		// Act
		rows := drawMarkdown(source, width, false)

		// Assert
		for _, r := range rows {
			if got := ansi.StringWidth(r.text); got > width || r.to > got {
				t.Fatalf("at %d columns, a row takes %d, with text up to %d: %q", width, got, r.to, ansi.Strip(r.text))
			}
		}
	}
}

func TestTableIsSizedToItsContentAndAListWhenNarrow(t *testing.T) {
	t.Parallel()

	source := "| Case | Before | After |\n| --- | :-: | ---: |\n| Opening it | end | 98% |\n| A piece arrives | jumps | 1 |"

	// Act
	wide, narrow := drawnMarkdown(source, 80), drawnMarkdown(source, 24)

	// Assert
	want := "Case              Before   After\n────────────────────────────────\nOpening it         end       98%\nA piece arrives   jumps        1"
	if wide != want {
		t.Errorf("wide, it's\n%s\nwant\n%s", wide, want)
	}
	want = "Case: Opening it\nBefore: end\nAfter: 98%\n────────────────────────\nCase: A piece arrives\nBefore: jumps\nAfter: 1"
	if narrow != want {
		t.Errorf("narrow, it's\n%s\nwant\n%s", narrow, want)
	}
}

func TestLinksShowWhereTheyGoAndOnlyWebOnesOpen(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		source, shows string
		opens         bool
	}{
		{"[the spec](https://example.com/a)", "the spec (https://example.com/a)", true},
		{"[example.com](https://example.com/)", "example.com", true},
		{"https://example.com/b", "https://example.com/b", true},
		{"[bank.com](https://evil.example/)", "bank.com (https://evil.example/)", true},
		{"[run it](file:///Applications/X.app)", "run it (file:///Applications/X.app)", false},
		{"[x](javascript:alert)", "x (javascript:alert)", false},
	} {
		// Act
		rows := drawMarkdown(c.source, 80, false)

		// Assert
		if got := plainText(rows[0].text); got != c.shows {
			t.Errorf("%s shows as %q", c.source, got)
		}
		if opens := strings.Contains(rows[0].text, "\x1b]8;"); opens != c.opens {
			t.Errorf("%s opens: %v", c.source, opens)
		}
	}
}

func TestMarkdownDecodesEscapesAndReferences(t *testing.T) {
	t.Parallel()

	if got := drawnMarkdown(`\*a\* &amp; &copy; \&lt;`, 80); got != "*a* & © &lt;" {
		t.Errorf("drew %q", got)
	}
}
