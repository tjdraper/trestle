package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tjdraper/trestle/Runner/internal/socket/sockettest"
)

func openKeeping(t *testing.T, socketPath, tabs string) *terminal {
	t.Helper()
	term := startTerminal(t, newApp(t.Context(), Env{
		SocketPath: socketPath, Version: "test", Platform: "macOS", DeviceName: "Ivy", Keys: &testKeys{}, Tabs: tabs,
	}))
	term.unlock()
	term.waitUntil("Ivy connected", func() bool { return term.app.links[0].client != nil })
	return term
}

func (term *terminal) quit() {
	term.app.keepTabs()
	term.app.tabs.close()
}

func TestTabsComeBackWithTheirPromptsAndOnlyIDsAreKept(t *testing.T) {
	t.Parallel()

	// Arrange
	path := filepath.Join(t.TempDir(), "tabs.json")
	open := func() *app {
		a := newApp(t.Context(), Env{Keys: &testKeys{}, Tabs: path})
		l := a.links[0]
		l.lines = []line{{LineID: "claude", State: "running"}}
		l.projects = []project{{ProjectID: "p1", Path: "/secret/folder"}}
		l.sessions["claude:a"] = summary{SessionID: "claude:a", Title: "Secret title", Cwd: "/secret/folder"}
		a.bringTabsBack()
		a.openWaiting(l, true)
		return a
	}
	a := open()
	l := a.links[0]
	a.show(entry{link: l, session: l.sessions["claude:a"]})
	a.showing.prompt.insert("A plan")
	a.startDraft(draftPlace{link: l, folder: "/secret/folder", lineID: "claude"})
	a.showing.prompt.insert("Not started")
	a.startDraft(draftPlace{link: l, folder: "/secret/folder", lineID: "claude"})
	a.showing = a.open[0]

	// Act
	a.keepTabs()
	a.tabs.close()
	kept, err := os.ReadFile(path) //nolint:gosec // G304: the test's own file.
	again := open()

	// Assert
	if err != nil || strings.Contains(string(kept), "ecret") {
		t.Errorf("kept %s (%v)", kept, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the file is %v (%v), want one only its user can read", info.Mode(), err)
	}
	if len(again.open) != 2 {
		t.Fatalf("%d tabs came back, want the session and the draft with a prompt", len(again.open))
	}
	first, second := again.open[0], again.open[1]
	if first.id != "claude:a" || first.prompt.area.Value() != "A plan" || again.showing != first {
		t.Errorf("the first tab is %q with %q", first.id, first.prompt.area.Value())
	}
	if second.draft == nil || second.draft.folder != "/secret/folder" || second.prompt.area.Value() != "Not started" {
		t.Errorf("the second is %+v with %q", second.draft, second.prompt.area.Value())
	}
}

func TestATabWaitsForALineThatHasntStarted(t *testing.T) {
	t.Parallel()

	// Arrange
	a := newApp(t.Context(), Env{Keys: &testKeys{}})
	l := a.links[0]
	l.lines = []line{{LineID: "claude", State: "starting"}}
	a.tabs.waiting = []keptTab{{Runner: "local", Session: "claude:a", place: 0}}

	// Act
	a.openWaiting(l, true)
	meanwhile := a.kept()
	l.sessions["claude:a"] = summary{SessionID: "claude:a"}
	a.openLate(l)

	// Assert
	if len(meanwhile.Tabs) != 1 || len(a.open) != 1 || len(a.tabs.waiting) != 0 {
		t.Errorf("kept %d tabs before it started, and opened %d after", len(meanwhile.Tabs), len(a.open))
	}
}

func TestATabWhoseSessionOrRunnerIsGoneIsLeftOut(t *testing.T) {
	t.Parallel()

	// Arrange
	path := filepath.Join(t.TempDir(), "tabs.json")
	kept := `{"tabs":[{"runner":"local","session":"claude:gone"},{"runner":"unpaired","session":"claude:x"}],"showing":1}`
	if err := os.WriteFile(path, []byte(kept), 0o600); err != nil {
		t.Fatal(err)
	}

	// Act
	term := openKeeping(t, sockettest.Start(t, "Ivy", filepath.Join("..", "sessions", "testdata", "idle.json")), path)
	term.quit()

	// Assert
	if len(term.app.open) != 0 || len(term.app.tabs.waiting) != 0 || term.app.showing != nil {
		t.Errorf("%d tabs opened, and %d wait", len(term.app.open), len(term.app.tabs.waiting))
	}
	if now, _ := os.ReadFile(path); strings.Contains(string(now), "claude:") { //nolint:gosec // G304: the test's own file.
		t.Errorf("still keeping %s", now)
	}
}

func TestASecondTUIKeepsItsHandsOffTheTabs(t *testing.T) {
	t.Parallel()

	// Arrange
	socket := sockettest.Start(t, "Ivy", filepath.Join("..", "sessions", "testdata", "idle.json"))
	path := filepath.Join(t.TempDir(), "tabs.json")
	first := openKeeping(t, socket, path)
	first.startSession()
	first.app.keepTabs()
	before, _ := os.ReadFile(path) //nolint:gosec // G304: the test's own file.

	// Act
	second := openKeeping(t, socket, path)
	second.quit()

	// Assert
	if after, _ := os.ReadFile(path); len(second.app.open) != 0 || string(after) != string(before) { //nolint:gosec // G304: the test's own file.
		t.Errorf("the second opened %d tabs and left %s, want %s", len(second.app.open), after, before)
	}
}

func TestTabsOfARunnerThatIsntHereYetKeepTheirPlace(t *testing.T) {
	t.Parallel()

	// Arrange
	a := newApp(t.Context(), Env{Keys: &testKeys{}})
	ivy := a.links[0]
	clu := &runnerLink{name: "Clu", keyHash: "clu", sessions: map[string]summary{"c": {SessionID: "c"}}}
	a.setLinks([]*runnerLink{ivy, clu})
	ivy.sessions["a"], ivy.sessions["b"], ivy.sessions["new"] = summary{SessionID: "a"}, summary{SessionID: "b"}, summary{SessionID: "new"}
	a.tabs.waiting = []keptTab{{Runner: "local", Session: "a", place: 0}, {Runner: "clu", Session: "c", place: 1}, {Runner: "local", Session: "b", place: 2}}
	a.tabs.showing = 1
	names := func(tabs []keptTab) (out string) {
		for _, tab := range tabs {
			out += tab.Session + " "
		}
		return out
	}

	// Act
	a.openWaiting(ivy, true)
	a.show(entry{link: ivy, session: ivy.sessions["new"]})
	a.showing = nil
	whileAway := a.kept()
	a.openWaiting(clu, true)

	// Assert
	if got := names(whileAway.Tabs); got != "a c b new " || whileAway.Showing != 1 {
		t.Errorf("kept %q showing %d", got, whileAway.Showing)
	}
	if got := names(a.kept().Tabs); got != "a c b new " || a.showing == nil || a.showing.id != "c" {
		t.Errorf("open %q", got)
	}
}
