package tui

import (
	"image/color"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
)

func themed(profile colorprofile.Profile, text, back color.Color) *theme {
	t := &theme{}
	t.take(tea.ColorProfileMsg{Profile: profile})
	t.take(tea.ForegroundColorMsg{Color: text})
	t.take(tea.BackgroundColorMsg{Color: back})
	t.take(uv.UnknownOscEvent("\x1b]4;1;rgb:ffff/0000/0000\x07"))
	t.take(uv.UnknownOscEvent("\x1b]4;3;rgb:ffff/ffff/0000\x1b\\"))
	t.take(uv.UnknownOscEvent("\x1b]4;4;rgb:0000/0000/8080\x07"))
	return t
}

func TestMixedTextStandsOutInAnyTheme(t *testing.T) {
	t.Parallel()

	black, white := color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255}
	for name, colors := range map[string][2]color.RGBA{"dark": {white, black}, "light": {black, white}} {
		// Act
		th := themed(colorprofile.TrueColor, colors[0], colors[1])

		// Assert
		back := rgbOf(colors[1])
		for _, i := range []int{1, 3, 4} {
			if c := contrast(legible(rgbOf(th.palette[i]), back, rgbOf(colors[0]), 3.5), back); c < 3.5 {
				t.Errorf("%s: color %d has a contrast of %.1f", name, i, c)
			}
		}
		for r := roleDim; r <= lastRole; r++ {
			if th.mixed[r] == "" {
				t.Errorf("%s: role %d has no color", name, r)
			}
		}
	}
}

func TestTerminalThatDoesNotAnswerGetsOnlyItsOwn16Colors(t *testing.T) {
	t.Parallel()

	screen := button("Button") + chosenButton("Chosen") + dim.Render("dim") + codeBlock("x := 1", "go", 20)[1].text
	silent, basic := &theme{profile: colorprofile.TrueColor}, themed(colorprofile.ANSI, color.White, color.Black)
	for _, th := range []*theme{silent, basic} {
		// Act
		painted := th.paint(screen)

		// Assert
		if regexp.MustCompile(`[;\[][34]8;`).MatchString(painted) {
			t.Errorf("it mixed a color: %q", painted)
		}
		if text := plainText(painted); !strings.Contains(text, "[Button]") {
			t.Errorf("the button doesn't look like one: %q", text)
		}
	}
}

func TestPaintLeavesNoRoles(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 100, 40, message(1, "agent", "a", "# Hi\n\n`code`\n\n```go\nfunc x() {} // 1\n```"))
	s.app.theme = *themed(colorprofile.TrueColor, color.White, color.Black)

	// Act
	painted := s.app.View().Content

	// Assert
	if regexp.MustCompile(`8;5;`).MatchString(painted) {
		t.Error("a role reached the terminal")
	}
}

func TestOnlyATerminalThatAnswersIsAskedForTrueColor(t *testing.T) {
	t.Parallel()

	// Arrange
	a := newApp(t.Context(), Env{Keys: &testKeys{}})
	a.theme.profile = colorprofile.ANSI256

	// Act
	_, cmd := a.Update(tea.TerminalVersionMsg{Name: "foot(1.25)"})
	a.theme.profile = colorprofile.TrueColor
	_, again := a.Update(tea.TerminalVersionMsg{Name: "foot(1.25)"})

	// Assert
	// Both also ask how it draws images, and whether it shows notifications.
	if first, second := asks(cmd), asks(again); first != 4 || second != 2 {
		t.Errorf("asked %d questions, and %d with every color already", first, second)
	}
}

// asks is how many messages a command comes to.
func asks(cmd tea.Cmd) int {
	if cmd == nil {
		return 0
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		return 1
	}
	n := 0
	for _, each := range batch {
		n += asks(each)
	}
	return n
}
