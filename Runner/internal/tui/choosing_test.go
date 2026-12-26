package tui

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/downloads"
	"github.com/tjdraper/trestle/Runner/internal/socket"
	"github.com/tjdraper/trestle/Runner/internal/socket/sockettest"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// opener records what the TUI hands to the system.
type opener struct{ opened, revealed []string }

func (o *opener) on(s *screen) {
	s.app.env.Open = func(_ context.Context, what string) error { o.opened = append(o.opened, what); return nil }
	s.app.env.Reveal = func(_ context.Context, path string) error { o.revealed = append(o.revealed, path); return nil }
}

func (s *screen) click(text string) {
	s.t.Helper()
	x, y := s.find(text)
	// Two in one place would count as a double click.
	s.app.pointer = pointer{}
	s.press(x, y)
	s.release(x, y)
}

func (s *screen) key(names ...string) {
	for _, name := range names {
		s.send(pressed(name))
	}
}

func (s *screen) shows(text string) bool {
	return strings.Contains(strings.ReplaceAll(strings.Join(s.rows(), "\n"), "\u00a0", " "), text)
}

func (s *screen) expect(texts ...string) {
	s.t.Helper()
	for _, text := range texts {
		if !s.shows(text) {
			s.t.Fatalf("%q isn't on screen:\n%s", text, strings.Join(s.rows(), "\n"))
		}
	}
}

func (s *screen) expectNot(texts ...string) {
	s.t.Helper()
	for _, text := range texts {
		if s.shows(text) {
			s.t.Fatalf("%q is on screen:\n%s", text, strings.Join(s.rows(), "\n"))
		}
	}
}

func write(t *testing.T, path, content string, mode os.FileMode) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWhatAMessageNames(t *testing.T) {
	t.Parallel()

	link := "trestle://session/xF1Oc0e5n7xh4gCDOJPzCbeFsDqE_gs-AlCKoxDBJHc/claude:x"
	for _, c := range []struct {
		markdown string
		kind     targetKind
		want     []string
	}{
		{"See `build/report.pdf`.", toFile, []string{"build/report.pdf"}},
		{"`/tmp/my_long_name.txt:12`", toFile, []string{"/tmp/my_long_name.txt"}},
		{"`notes.md` and `Sources/App.swift:12:4`", toFile, []string{"notes.md", "Sources/App.swift"}},
		{"`console.log`, `a/b`, `~/x.md`, `-rf/x.md`, `go test ./...`", toFile, nil},
		{"Saved to /Users/me/a_b/c_d.png, and done.", toFile, []string{"/Users/me/a_b/c_d.png"}},
		{"https://example.com/a/b and x/y/z", toFile, nil},
		{"[the report](docs/My%20Report.md)", toFile, []string{"docs/My Report.md"}},
		{"[it](file:///tmp/a.txt), [no](file://server/a.txt), [no](javascript:alert(1))", toFile, []string{"/tmp/a.txt"}},
		{"[site](https://example.com/x)", toWeb, []string{"https://example.com/x"}},
		{"[script](javascript:alert(1)) [app](vscode://file/x)", toWeb, nil},
		{"Follow " + link + ".", toSession, []string{link}},
		{"`" + link + "` or [that](" + link + ")", toSession, []string{link, link}},
		{"trestle://prompt/x and `trestle://session/short/x`", toSession, nil},
		{"| A |\n| - |\n| `a/b.md` |", toFile, []string{"a/b.md"}},
	} {
		var got []string
		for _, r := range (&elements{}).markdown(c.markdown, 300, false) {
			for _, at := range r.targets {
				if at.target.kind == c.kind {
					got = append(got, at.target.where)
				}
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s names %q, want %q", c.markdown, got, c.want)
		}
	}
}

func TestAFileOpensOnlyWhenTheSystemWouldNotRunIt(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	script := write(t, filepath.Join(dir, "run.command"), "#!/bin/sh\n", 0o700)
	program := write(t, filepath.Join(dir, "program"), "#!/bin/sh\n", 0o700)
	hidden := write(t, filepath.Join(dir, "plain"), "#!/bin/sh\n", 0o600)
	macros := write(t, filepath.Join(dir, "sheet.xlsm"), "x", 0o600)
	entry := write(t, filepath.Join(dir, "x.desktop"), "[Desktop Entry]", 0o600)
	notes := write(t, filepath.Join(dir, "NOTES"), "Just words", 0o600)
	report := write(t, filepath.Join(dir, "report.pdf"), "%PDF", 0o600)
	disguised := filepath.Join(dir, "photo.png")
	if err := os.Symlink(script, disguised); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(dir, "Tool.app")
	if err := os.Mkdir(app, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, opens := range map[string]bool{
		script: false, program: false, hidden: false, macros: false, entry: false, disguised: false, app: false,
		notes: true, report: true,
	} {
		s := newScreen(t, 200, 40, message(1, "agent", "a", "It’s at `"+path+"`."))
		var system opener
		system.on(s)
		s.click(filepath.Base(path))
		s.expect("Copy the path", "Show in its folder")
		if got := s.shows("Open  ") || s.shows(" Open "); got != opens {
			t.Errorf("%s offers to open: %v\n%s", filepath.Base(path), got, strings.Join(s.rows(), "\n"))
		}
		// Even asked to directly, as when the file changed since its menu was drawn.
		s.run(s.app.showing.openFile(filepath.Base(path), path))
		if got := len(system.opened) > 0; got != opens {
			t.Errorf("%s was opened: %v", filepath.Base(path), got)
		}
		if opens != s.shows("Opened “") {
			t.Errorf("%s: the screen says otherwise:\n%s", path, strings.Join(s.rows(), "\n"))
		}
	}
}

func TestShowingAFileInItsFolder(t *testing.T) {
	t.Parallel()

	path := write(t, filepath.Join(t.TempDir(), "run.sh"), "x", 0o600)
	s := newScreen(t, 200, 40, message(1, "agent", "a", "`"+path+"`"))
	var system opener
	system.on(s)
	s.click("run.sh")
	s.key("down", "enter")
	if !slices.Equal(system.revealed, []string{path}) || system.opened != nil {
		t.Fatalf("revealed %q and opened %q", system.revealed, system.opened)
	}
}

func TestWithoutAScreenHereAFileIsOnlySavedOrCopied(t *testing.T) {
	t.Parallel()

	path := write(t, filepath.Join(t.TempDir(), "a.txt"), "x", 0o600)
	s := newScreen(t, 200, 40, message(1, "agent", "a", "`"+path+"` and [site](https://example.com)"))
	s.click("a.txt")
	s.expect("Save…", "Copy the path")
	if !s.shows("There’s no desktop here") && !s.shows("Over SSH") {
		t.Error("it doesn’t say why it can’t be opened")
	}
	s.expectNot("Show in its folder")
	s.key("esc")
	s.click("site")
	s.expect("Copy the address")
	s.expectNot("Open in the browser")
	s.key("enter")
	if got := s.lastCopied(); got != "https://example.com" {
		t.Errorf("copied %q", got)
	}
}

func TestSavingNeverWritesOverAFileUnasked(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	from := write(t, filepath.Join(dir, "run.sh"), "new", 0o700)
	to := write(t, filepath.Join(dir, "there.sh"), "old", 0o600)
	s := newScreen(t, 200, 40, message(1, "agent", "a", "`"+from+"`"))
	save := func(path string) {
		s.click("run.sh")
		s.key("enter")
		s.expect("Save on")
		ask := s.app.showing.panel.(*textPrompt)
		if !strings.HasPrefix(ask.input.Value(), "~/") {
			t.Errorf("it starts at %q", ask.input.Value())
		}
		ask.input.SetValue(path)
		s.key("enter")
	}
	read := func(path string) string {
		data, err := os.ReadFile(path) //nolint:gosec // G304: a file in the test's folder.
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	save(to)
	s.expect("There’s already a file at", "y yes")
	s.key("n")
	if read(to) != "old" {
		t.Fatal("it was written over without a yes")
	}
	s.key("enter", "y")
	if read(to) != "new" {
		t.Fatal("it wasn’t replaced after a yes")
	}
	other := filepath.Join(dir, "other.sh")
	save(other)
	s.expect("Saved ", "other.sh.")
	if info, err := os.Stat(other); err != nil || info.Mode()&0o111 != 0 {
		t.Errorf("saved as %v, %v; what’s saved can’t be run", info.Mode(), err)
	}
	if err := writeNew(strings.NewReader("x"), to, false); err == nil || read(to) != "new" {
		t.Error("a file that appeared since it was asked about was written over")
	}
	save(filepath.Join(dir, "nowhere", "x"))
	s.expect("There’s no folder at", "Save on")
}

func TestALinkShowsItsWholeAddressFirst(t *testing.T) {
	t.Parallel()

	s := newScreen(t, 200, 40, message(1, "agent", "a", "[https://good.example](https://evil.example/x) or <https://plain.example/>"))
	var system opener
	system.on(s)
	s.click("https://good")
	if system.opened != nil {
		t.Fatalf("opened %q, whose text said something else", system.opened)
	}
	s.expect("Open in the browser")
	s.key("enter")
	s.click("https://plain")
	if want := []string{"https://evil.example/x", "https://plain.example/"}; !slices.Equal(system.opened, want) {
		t.Fatalf("opened %q, want %q", system.opened, want)
	}
}

func TestReturnListsWhatAMessageNames(t *testing.T) {
	t.Parallel()

	s := newScreen(t, 200, 40, message(1, "agent", "a", "`a/one.md` and `a/two.md`"))
	s.key("tab", "enter")
	s.expect("a/one.md", "one.md", "two.md", "pick")
	s.key("esc")
	s.click("two.md")
	s.expect("There’s no file at")
}

func TestSessionLinks(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("..", "..", "..", "Protocol", "session-links.json"))
	if err != nil {
		t.Fatal(err)
	}
	type example struct{ Link, KeyHash, SessionID string }
	var all struct {
		Valid, ValidWithExtras []example
		Invalid                []string
	}
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	for _, c := range append(all.Valid, all.ValidWithExtras...) {
		if got, ok := readSessionLink(c.Link); !ok || got != (sessionLink{c.KeyHash, c.SessionID}) {
			t.Errorf("%s reads as %+v, %v", c.Link, got, ok)
		}
	}
	for _, link := range all.Invalid {
		if got, ok := readSessionLink(link); ok {
			t.Errorf("%s opens %+v", link, got)
		}
	}
	if len(all.Valid) == 0 || len(all.Invalid) == 0 {
		t.Error("no examples were read")
	}
}

func TestASessionLinkIsAKeptCurrentCardThatOpensIt(t *testing.T) {
	t.Parallel()

	link := "trestle://session/xF1Oc0e5n7xh4gCDOJPzCbeFsDqE_gs-AlCKoxDBJHc/claude:x"
	s := newScreen(t, 200, 40, message(1, "agent", "a", "I started "+link))
	s.expect("On a runner you haven’t paired with")
	s.click("Trestle\u00a0session")
	s.expect("is on a runner you haven’t paired with here")
	if len(s.app.open) != 1 {
		t.Fatal("a link to an unknown runner opened something")
	}

	l := s.app.links[0]
	l.keyHash, l.name = "xF1Oc0e5n7xh4gCDOJPzCbeFsDqE/gs+AlCKoxDBJHc=", "Ivy"
	l.sessions["claude:x"] = summary{SessionID: "claude:x", Title: "Fix the parser", State: "running"}
	s.expect("Fix the parser", "Working")
	l.sessions["claude:x"] = summary{SessionID: "claude:x", Title: "Fix the parser", State: "waitingOnPerson"}
	s.expect("Needs You")
	s.click("Fix\u00a0the\u00a0parser")
	if s.app.showing.id != "claude:x" || len(s.app.open) != 2 {
		t.Fatalf("it went to %q", s.app.showing.id)
	}
}

func TestLockingTakesPicturesOffTheScreen(t *testing.T) {
	t.Parallel()

	s := newScreen(t, 100, 40, heldImage(40, 40))
	s.app.around.images = tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20}
	s.waitForPicture()
	s.app.lockNow()
	if v := s.app.View(); len(v.Images) != 0 {
		t.Fatal("a picture shows behind the lock")
	}
}

// onAnotherComputer opens a session of a real runner as if it were another computer's.
func onAnotherComputer(t *testing.T) (*terminal, *opener) {
	t.Helper()
	term := newTerminal(t, sockettest.Start(t, "Ivy", recording("idle.json"), func(server *socket.Server, _ *store.Store) {
		server.Downloads = downloads.New(slog.New(slog.DiscardHandler), time.Now)
	}))
	term.startSession()
	term.app.showing.link.isLocal = false
	term.app.env.Files = filepath.Join(t.TempDir(), "files")
	system := &opener{}
	term.app.env.Open = func(_ context.Context, what string) error { system.opened = append(system.opened, what); return nil }
	return term, system
}

func TestAFileOnAnotherComputerIsReadThenOpened(t *testing.T) {
	t.Parallel()

	term, system := onAnotherComputer(t)
	content := strings.Repeat("0123456789abcdef", 200_000)
	path := write(t, filepath.Join(t.TempDir(), "report.txt"), content, 0o755)
	s := term.app.showing
	term.run(s.choose(&target{kind: toFile, where: path}))
	term.waitFor("Open")
	if entries, _ := os.ReadDir(term.app.env.Files); len(entries) != 0 {
		t.Fatal("it was read before a person chose to")
	}
	term.press("enter")
	term.waitFor("Reading “report.txt”")
	term.waitFor("Opened “report.txt”")
	info, err := os.Stat(system.opened[0])
	if err != nil || info.Mode().Perm() != 0o600 || system.opened[0] == path {
		t.Fatalf("opened %s: %v, %v", system.opened[0], info, err)
	}
	if got, _ := os.ReadFile(system.opened[0]); string(got) != content { //nolint:gosec // G304: a file in the test's folder.
		t.Error("what was opened isn’t the whole file")
	}
	term.waitUntil("it’s no longer reading", func() bool { return len(s.downloads) == 0 })
}

func TestAScriptOnAnotherComputerIsOnlySaved(t *testing.T) {
	t.Parallel()

	term, system := onAnotherComputer(t)
	dir := t.TempDir()
	s := term.app.showing
	script := write(t, filepath.Join(dir, "run.sh"), "#!/bin/sh\n", 0o755)
	term.run(s.choose(&target{kind: toFile, where: script}))
	term.waitFor("since the system could run it")
	if strings.Contains(term.text(), "Show in its folder") {
		t.Error("it offers a folder on another computer")
	}

	// Its name says nothing, so what it is shows only once it’s here.
	hidden := write(t, filepath.Join(dir, "run"), "#!/bin/sh\n", 0o755)
	term.run(s.openFile("run", hidden))
	term.waitFor("Couldn’t open “run”")
	if system.opened != nil {
		t.Fatalf("opened %q", system.opened)
	}

	to := filepath.Join(t.TempDir(), "saved.sh")
	term.run(s.save(savedFrom{path: script}, to, false))
	term.waitFor("Saved ")
	if info, err := os.Stat(to); err != nil || info.Mode()&0o111 != 0 {
		t.Errorf("saved as %v, %v", info, err)
	}
}

func TestStoppingAFileBeingRead(t *testing.T) {
	t.Parallel()

	term, system := onAnotherComputer(t)
	path := write(t, filepath.Join(t.TempDir(), "large.txt"), strings.Repeat("x", 8<<20), 0o600)
	term.run(term.app.showing.openFile("large.txt", path))
	term.press("esc")
	term.waitFor("Stopped reading “large.txt”")
	term.settle()
	if entries, _ := os.ReadDir(term.app.env.Files); len(entries) != 0 || system.opened != nil {
		t.Errorf("left %d files, and opened %q", len(entries), system.opened)
	}
}

func TestAMissingFileOnAnotherComputerSaysWhy(t *testing.T) {
	t.Parallel()

	term, _ := onAnotherComputer(t)
	term.run(term.app.showing.openFile("gone.txt", filepath.Join(t.TempDir(), "gone.txt")))
	term.waitFor("Couldn’t read “gone.txt”")
}
