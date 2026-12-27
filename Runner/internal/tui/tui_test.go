package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tjdraper/trestle/Runner/internal/acp/acptest"
	"github.com/tjdraper/trestle/Runner/internal/appkeys"
	"github.com/tjdraper/trestle/Runner/internal/socket/sockettest"
)

func TestMain(m *testing.M) {
	acptest.Main()
	os.Exit(m.Run())
}

// terminal runs the TUI as Bubble Tea does, one message at a time, for a test to type into and read.
type terminal struct {
	t    *testing.T
	app  *app
	msgs chan tea.Msg
	// seen are the messages so far, as text.
	seen []string
}

func openTerminal(t *testing.T, recording string) *terminal {
	t.Helper()
	return newTerminal(t, sockettest.Start(t, "Ivy", filepath.Join("..", "sessions", "testdata", recording)))
}

func newTerminal(t *testing.T, socketPath string) *terminal {
	t.Helper()
	term := newLockedTerminal(t, socketPath, &testKeys{})
	term.unlock()
	return term
}

func newLockedTerminal(t *testing.T, socketPath string, keys appkeys.Keys) *terminal {
	t.Helper()
	a := newApp(t.Context(), Env{SocketPath: socketPath, Version: "test", Platform: "macOS", DeviceName: "Ivy", Keys: keys})
	return startTerminal(t, a)
}

func startTerminal(t *testing.T, a *app) *terminal {
	t.Helper()
	term := &terminal{t: t, app: a, msgs: make(chan tea.Msg)}
	term.run(a.Init())
	term.send(tea.WindowSizeMsg{Width: 100, Height: 40})
	return term
}

func (term *terminal) unlock() {
	term.t.Helper()
	term.typeText(testPassword)
	term.press("enter")
	term.waitFor("Needs You")
}

func (term *terminal) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		switch msg := cmd().(type) {
		case nil:
		case tea.BatchMsg:
			for _, each := range msg {
				term.run(each)
			}
		default:
			select {
			case term.msgs <- msg:
			case <-term.t.Context().Done():
			}
		}
	}()
}

func (term *terminal) send(msg tea.Msg) {
	term.seen = append(term.seen, fmt.Sprintf("%T %+v", msg, msg))
	_, cmd := term.app.Update(msg)
	term.run(cmd)
}

func (term *terminal) text() string { return ansi.Strip(term.app.View().Content) }

var keyCodes = map[string]tea.Key{
	"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "tab": {Code: tea.KeyTab}, "down": {Code: tea.KeyDown},
	"shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift}, "space": {Code: tea.KeySpace, Text: " "}, "ctrl+o": {Code: 'o', Mod: tea.ModCtrl},
	"ctrl+j": {Code: 'j', Mod: tea.ModCtrl}, "up": {Code: tea.KeyUp}, "ctrl+x": {Code: 'x', Mod: tea.ModCtrl},
	"ctrl+l": {Code: 'l', Mod: tea.ModCtrl}, "ctrl+r": {Code: 'r', Mod: tea.ModCtrl}, "ctrl+v": {Code: 'v', Mod: tea.ModCtrl},
	"backspace": {Code: tea.KeyBackspace}, "right": {Code: tea.KeyRight}, "ctrl+q": {Code: 'q', Mod: tea.ModCtrl},
}

func pressed(name string) tea.KeyPressMsg {
	if k, ok := keyCodes[name]; ok {
		return tea.KeyPressMsg(k)
	}
	r := []rune(name)[0]
	return tea.KeyPressMsg{Code: r, Text: name}
}

func (term *terminal) press(names ...string) {
	for _, name := range names {
		term.send(pressed(name))
	}
}

func (term *terminal) typeText(text string) {
	for _, r := range text {
		if r == ' ' {
			term.press("space")
		} else {
			term.press(string(r))
		}
	}
}

// waitFor handles messages until the screen shows want.
func (term *terminal) waitFor(want string) {
	term.t.Helper()
	term.waitUntil("showing "+strconv.Quote(want), func() bool { return strings.Contains(term.text(), want) })
}

func (term *terminal) waitUntil(what string, isDone func() bool) {
	term.t.Helper()
	deadline := time.After(5 * time.Second)
	for !isDone() {
		select {
		case msg := <-term.msgs:
			term.send(msg)
		case <-deadline:
			term.t.Fatalf("the screen never got to %s:\n%s", what, term.text())
		}
	}
}

// settle handles messages for a moment, for a test that nothing happens.
func (term *terminal) settle() {
	quiet := time.After(200 * time.Millisecond)
	for {
		select {
		case msg := <-term.msgs:
			term.send(msg)
		case <-quiet:
			return
		}
	}
}

// startSession starts a session in a new folder without a prompt, for a test of an open one.
func (term *terminal) startSession() {
	term.t.Helper()
	term.draftSession()
	term.run(term.app.showing.start())
	term.waitUntil("the session open", func() bool { return term.app.showing.loaded })
}

// draftSession opens a new session in a new folder from the dashboard, and returns the folder.
func (term *terminal) draftSession() string {
	term.t.Helper()
	folder := filepath.Join(term.t.TempDir(), "scratch")
	if err := os.Mkdir(folder, 0o700); err != nil {
		term.t.Fatal(err)
	}
	term.waitFor("No sessions here")
	// A line takes a moment to start, and refuses sessions until it has.
	term.waitUntil("every line running", func() bool {
		return !slices.ContainsFunc(term.app.links, func(l *runnerLink) bool {
			return len(l.lines) == 0 || slices.ContainsFunc(l.lines, func(ln line) bool { return ln.State != "running" })
		})
	})
	term.press("n")
	term.waitFor("New session in")
	term.send(tea.PasteMsg{Content: folder})
	term.waitFor("folder     │")
	term.press("enter")
	term.waitFor("Start in ")
	term.press("enter")
	term.waitFor("Write a prompt")
	return folder
}

func TestPersonAnswersPermissionOnlyAfterConfirming(t *testing.T) {
	t.Parallel()

	// Arrange
	term := openTerminal(t, "permission.json")
	term.startSession()
	term.typeText("Remove the build folder")
	term.press("enter")
	term.waitFor("1  Allow")

	// Act
	term.press("1")
	term.waitFor("Answer “Allow”?")
	term.press("enter", "space", "1")
	term.settle()

	// Assert
	if text := term.text(); !strings.Contains(text, "Answer “Allow”?") || strings.Contains(text, "Done.") {
		t.Fatalf("something but y answered the request:\n%s", text)
	}

	// Act
	term.press("y")

	// Assert
	term.waitFor("Done.")
	term.waitFor("✓ Permission for rm -rf build")
}

func TestTypingAPromptNeverAnswersARequest(t *testing.T) {
	t.Parallel()

	// Arrange
	term := openTerminal(t, "permission.json")
	term.startSession()
	term.typeText("Remove the build folder")
	term.press("enter")
	term.typeText("and")
	term.waitFor("Press Tab to answer")

	// Act
	term.typeText(" 1 y")
	term.settle()

	// Assert
	if text := term.text(); !strings.Contains(text, "and 1 y") || !strings.Contains(text, "Needs you") {
		t.Fatalf("typing in the prompt box did something else:\n%s", text)
	}
}

func TestModeWithLessOversightNeedsAPersonToConfirm(t *testing.T) {
	t.Parallel()

	// Arrange
	term := openTerminal(t, "permission.json")
	term.startSession()
	term.waitFor("Manual")

	// Act
	term.press("shift+tab")
	term.typeText("bypass")
	term.press("enter")
	term.waitFor("“Bypass” gives the agent less oversight. Switch to it?")
	term.press("n")
	term.settle()

	// Assert
	if got := term.app.showing.modeName(); got != "Manual" {
		t.Errorf("the mode is %q after saying no, want Manual", got)
	}
}

func TestOpenSessionsAreSwitchedFromTheKeyboard(t *testing.T) {
	t.Parallel()

	// Arrange
	term := openTerminal(t, "idle.json")
	term.startSession()
	open := term.app.showing

	// Act
	term.press("ctrl+o")

	// Assert
	if term.app.showing != nil {
		t.Fatal("Ctrl+O didn't go to the dashboard")
	}
	term.press("ctrl+o")
	if term.app.showing != open {
		t.Fatal("Ctrl+O again didn't go back to the session")
	}
	term.press("ctrl+x")
	if len(term.app.open) != 0 || term.app.showing != nil {
		t.Error("Ctrl+X didn't close the session")
	}
}

func TestChoosingAFolderFillsInItsPath(t *testing.T) {
	t.Parallel()

	// Arrange
	term := openTerminal(t, "idle.json")
	parent := t.TempDir()
	inner := filepath.Join(parent, "outer", "inner")
	if err := os.MkdirAll(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	term.waitFor("No sessions here")
	term.press("n")
	term.waitFor("New session in")
	box := func() string { return term.app.showing.panel.(*picker).input.Value() }

	// Act
	term.send(tea.PasteMsg{Content: parent + "/"})
	term.waitFor("folder     │")
	term.press("down", "enter")

	// Assert
	if got := filepath.Base(box()); term.app.showing.draft.folder != "" || got != "outer" || !strings.HasSuffix(box(), "/") {
		t.Fatalf("choosing a folder left %q in the box, and %q chosen", box(), term.app.showing.draft.folder)
	}

	// Act
	term.typeText("in")
	term.waitFor("folder     │")
	term.press("tab")

	// Assert
	if !strings.HasSuffix(box(), "/outer/inner/") {
		t.Errorf("Tab left %q in the box", box())
	}
}

func TestASecondRunnersFoldersLeaveTheCursorOnItsRow(t *testing.T) {
	t.Parallel()

	// Arrange
	p := newPicker("", "", nil)
	p.hidesRows = func(string) bool { return true }
	foldersListed{p, "", []pickerRow{{title: "Start in /a", detail: "Ivy"}, {title: "/a/b/", detail: "Ivy", fill: "/a/b/"}}}.take()
	p.cursor = 1

	// Act
	foldersListed{p, "", []pickerRow{{title: "Start in /a", detail: "Clu"}, {title: "/a/b/", detail: "Clu", fill: "/a/b/"}}}.take()

	// Assert
	if row := p.matching()[p.cursor]; row.title != "/a/b/" || row.detail != "Ivy" {
		t.Errorf("the cursor moved to %q on %s", row.title, row.detail)
	}
}
