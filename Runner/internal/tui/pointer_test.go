package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// screen is the TUI unlocked on a session with a transcript, with no runner behind it.
type screen struct {
	t      *testing.T
	app    *app
	view   *transcriptView
	copied []string
}

func newScreen(t *testing.T, width, height int, events ...client.Notification) *screen {
	t.Helper()
	s := &screen{t: t}
	s.app = newApp(t.Context(), Env{Keys: &testKeys{}, Copy: func(_ context.Context, text string) error {
		s.copied = append(s.copied, text)
		return nil
	}})
	s.app.lock, s.app.usedAt = nil, time.Now()
	open := newSession(s.app.links[0], summary{SessionID: "claude:a", Title: "Test"})
	open.loaded = true
	for _, n := range events {
		open.view.apply(n)
	}
	s.app.open, s.app.showing, s.view = []*session{open}, open, open.view
	s.send(tea.WindowSizeMsg{Width: width, Height: height})
	return s
}

// send updates the app, runs what comes back at once, and draws.
func (s *screen) send(msg tea.Msg) {
	_, cmd := s.app.Update(msg)
	s.app.View()
	s.run(cmd)
}

func (s *screen) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case msg := <-done:
		switch msg := msg.(type) {
		case nil, edgeTick, tick:
		case tea.BatchMsg:
			for _, each := range msg {
				s.run(each)
			}
		default:
			s.send(msg)
		}
	case <-time.After(20 * time.Millisecond):
		// A timer, which a test sends itself.
	}
}

func (s *screen) rows() []string {
	rows := s.app.draw()
	for i, r := range rows {
		rows[i] = plainCells(r)
	}
	return rows
}

// find is where text is on screen.
func (s *screen) find(text string) (x, y int) {
	s.t.Helper()
	for y, r := range s.rows() {
		if i := strings.Index(r, text); i >= 0 {
			return len([]rune(r[:i])), y
		}
	}
	s.t.Fatalf("%q isn't on screen:\n%s", text, strings.Join(s.rows(), "\n"))
	return 0, 0
}

func (s *screen) press(x, y int) { s.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}) }
func (s *screen) dragTo(x, y int) {
	s.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y})
}
func (s *screen) release(x, y int) { s.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y}) }

func (s *screen) lastCopied() string {
	if len(s.copied) == 0 {
		return ""
	}
	return s.copied[len(s.copied)-1]
}

// drag selects from the start of one text on screen to the end of another.
func (s *screen) drag(from, to string) string {
	s.t.Helper()
	x, y := s.find(from)
	s.press(x, y)
	x, y = s.find(to)
	x += len([]rune(to)) - 1
	s.dragTo(x, y)
	s.release(x, y)
	return s.lastCopied()
}

const longPoint = "A point that goes on for long enough to be broken over two rows in a terminal this narrow, then ends."

func TestDraggingCopiesTheTextAlone(t *testing.T) {
	t.Parallel()

	reply := "Some words to `start` with.\n\n> Quoted text that also goes on until it has to be broken to fit here, and ends.\n\n- " +
		longPoint + "\n  - Under it\n\n```go\nfunc main() {\n\tprintln(1)\n}\n```\n\n| A | B |\n| - | - |\n| one | two |"
	s := newScreen(t, 60, 50, message(1, "user", "u", "Ask\nthis"), message(2, "agent", "a", reply))

	for _, c := range []struct{ from, to, want string }{
		{"Ask", "this", "Ask\nthis"},
		{"words", "with.", "words to start with."},
		{"Quoted", "and ends.", "Quoted text that also goes on until it has to be broken to fit here, and ends."},
		{"• A point", "Under it", "• " + longPoint + "\n  • Under it"},
		{"func", "println(1)", "func main() {\n    println(1)"},
		{"A   ", "one   two", "A     B\none   two"},
	} {
		// Act
		got := s.drag(c.from, c.to)

		// Assert
		if got != c.want {
			t.Errorf("dragging from %q to %q copied %q, want %q", c.from, c.to, got, c.want)
		}
	}
	if s.app.said != "Copied." {
		t.Errorf("it said %q", s.app.said)
	}
}

func TestDraggingBackwardsCopiesTheSame(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 80, 24, message(1, "agent", "a", "One two three"))
	x, y := s.find("three")

	// Act
	s.press(x+4, y)
	s.dragTo(x-4, y)
	s.release(x-4, y)

	// Assert
	if got := s.lastCopied(); got != "two three" {
		t.Errorf("copied %q", got)
	}
}

func TestClickingAgainTakesAWordThenALine(t *testing.T) {
	t.Parallel()

	// Arrange
	path := "/Users/me/Code/a-folder/with/a-long-name/that-is-broken/file.go"
	s := newScreen(t, 60, 24, message(1, "agent", "a", "See "+path+" for the rest of it."))
	x, y := s.find("a-folder")

	// Act
	s.press(x, y)
	s.release(x, y)
	s.press(x, y)
	s.release(x, y)

	// Assert
	if got := s.lastCopied(); got != path {
		t.Errorf("two clicks copied %q", got)
	}

	// Act
	s.press(x, y)
	s.release(x, y)

	// Assert
	if got := s.lastCopied(); got != "See "+path+" for the rest of it." {
		t.Errorf("three clicks copied %q", got)
	}
}

func TestDraggingPastTheEdgeScrolls(t *testing.T) {
	t.Parallel()

	// Arrange
	var events []client.Notification
	for i := range 40 {
		events = append(events, message(i, "agent", fmt.Sprint("m", i), fmt.Sprintf("Line %02d.", i)))
	}
	s := newScreen(t, 80, 24, events...)
	x, y := s.find("Line 39.")

	// Act
	s.press(x+7, y)
	s.dragTo(x, 0)
	for range 12 {
		s.send(edgeTick{})
	}
	top := strings.Join(s.rows()[aboveBody:aboveBody+2], "")
	s.release(x, 0)

	// Assert
	lines := strings.Split(s.lastCopied(), "\n\n")
	if len(lines) < 15 || lines[len(lines)-1] != "Line 39." || !strings.Contains(top, lines[0]) {
		t.Errorf("copied %d lines, from %q to %q, with %q at the top", len(lines), lines[0], lines[len(lines)-1], top)
	}
}

func TestClickWithoutADragStillPresses(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 80, 24, message(1, "agent", "a", "Hello"))
	x, y := s.find("Trestle")

	// Act
	s.press(x, y)
	if s.app.showing == nil {
		t.Error("it went to the dashboard before the button was let go")
	}
	s.release(x, y)

	// Assert
	if s.app.showing != nil || len(s.copied) != 0 {
		t.Errorf("clicking a tab left %v showing, and copied %q", s.app.showing, s.copied)
	}
}

func TestLockingForgetsWhatWasSelected(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 80, 24, message(1, "agent", "a", "A secret"))
	x, y := s.find("secret")
	s.press(x, y)
	s.dragTo(x+3, y)

	// Act
	s.app.lockNow()
	s.dragTo(x+5, y)
	s.release(x+5, y)

	// Assert
	if len(s.copied) != 0 || s.app.selection != nil || s.app.panes != nil {
		t.Errorf("while locked it copied %q, and kept %v", s.copied, s.app.selection)
	}
}

func TestSelectingInThePromptBoxCopiesWithoutLosingIt(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 80, 24)
	s.app.showing.prompt.paste("keep this prompt")

	// Act
	got := s.drag("this", "this")
	s.send(pressed("!"))

	// Assert
	if text := s.app.showing.prompt.area.Value(); got != "this" || !strings.Contains(text, "keep this") {
		t.Errorf("copied %q, and the box then holds %q", got, text)
	}
}

func TestEveryListScrollsWithItsBar(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 80, 24)
	open := s.app.showing
	open.prompt.paste(strings.Repeat("line\n", 30))
	s.send(tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl})
	help := s.app.pane("help")
	s.send(pressed("esc"))
	prompt := s.app.pane("prompt")

	// Assert
	for _, p := range []*pane{help, prompt} {
		if p == nil || !p.scrolls() {
			t.Fatalf("%+v doesn't scroll", p)
		}
	}

	// Act: click the prompt box's track, above the thumb.
	s.press(prompt.barX, prompt.y)
	s.release(prompt.barX, prompt.y)

	// Assert
	if now := s.app.pane("prompt"); now.top >= prompt.top {
		t.Errorf("clicking the track left it at row %d, from %d", now.top, prompt.top)
	}
}

func TestAttachmentsEachGetARowInsideTheBox(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 80, 40)
	c := &s.app.showing.prompt

	// Act
	for i := range 6 {
		c.files = append(c.files, fmt.Sprintf("/tmp/CleanShot 2026-12-25 at 7.0%d.02 PM@2x %s.png", i, strings.Repeat("long ", 20)))
	}

	// Assert
	rows := s.rows()
	s.find("6 attachments")
	s.find("7.05.02") // The one just added is in view.
	if p := s.app.pane("attachments"); p == nil || !p.scrolls() {
		t.Error("the rest can't be scrolled to")
	}
	for _, r := range rows {
		if strings.Contains(r, "CleanShot") && (len([]rune(r)) != 80 || strings.Count(r, "CleanShot") != 1 || !strings.HasSuffix(r, "│")) {
			t.Errorf("an attachment runs out of the box: %q", r)
		}
	}
}

func TestPointerShowsWhatItIsOver(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 80, 40, message(1, "agent", "a", "Some text"))
	for _, c := range []struct{ over, want string }{{"Trestle", "pointer"}, {"Some text", "text"}, {"help", ""}} {
		x, y := s.find(c.over)

		// Act
		s.send(tea.MouseMotionMsg{Button: tea.MouseNone, X: x, Y: y})

		// Assert
		if s.app.shape != c.want {
			t.Errorf("over %q it's %q, want %q", c.over, s.app.shape, c.want)
		}
	}
}

func TestClearedPromptComesBack(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 100, 30)
	c := &s.app.showing.prompt
	c.paste("A long thought")
	c.files = []string{"/tmp/a.png"}
	ctrl := func(r rune) { s.send(tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}) }

	// Act
	ctrl('y')
	ctrl('c')

	// Assert
	if s.lastCopied() != "A long thought" || !c.isEmpty() {
		t.Fatalf("copied %q, and the box holds %q", s.lastCopied(), c.area.Value())
	}

	// Act
	ctrl('y')

	// Assert
	if c.area.Value() != "A long thought" || len(c.files) != 1 {
		t.Errorf("brought back %q with %d files", c.area.Value(), len(c.files))
	}
}

func TestControlCWithASelectionCopiesAndClearsNothing(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 100, 30)
	s.app.showing.prompt.paste("Keep all of this")
	s.drag("all", "all")
	s.copied = nil

	// Act
	s.send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})

	// Assert
	if got := s.app.showing.prompt.area.Value(); s.lastCopied() != "all" || got != "Keep all of this" {
		t.Errorf("copied %q, and the box holds %q", s.lastCopied(), got)
	}
}

func TestControlCNeverQuits(t *testing.T) {
	t.Parallel()

	quits := func(a *app, r rune) bool {
		_, cmd := a.Update(tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl})
		if cmd == nil {
			return false
		}
		switch msg := cmd().(type) {
		case tea.QuitMsg:
			return true
		case tea.BatchMsg:
			for _, each := range msg {
				if each != nil {
					if _, ok := each().(tea.QuitMsg); ok {
						return true
					}
				}
			}
		}
		return false
	}
	for name, prepare := range map[string]func(*app){
		"in a session": func(*app) {},
		"in the list":  func(a *app) { a.showing = nil },
		"in a picker":  func(a *app) { a.showing = nil; a.dashboard.pickNarrowing() },
		"in the help":  func(a *app) { a.help = true },
		"locked":       func(a *app) { a.lockNow() },
	} {
		// Arrange
		s := newScreen(t, 100, 30)
		s.app.showing.prompt.paste("text")
		prepare(s.app)

		// Act and assert
		for range 4 {
			if quits(s.app, 'c') {
				t.Errorf("%s, Ctrl+C quit", name)
			}
		}
		if !quits(s.app, 'q') {
			t.Errorf("%s, Ctrl+Q didn't quit", name)
		}
	}
}
