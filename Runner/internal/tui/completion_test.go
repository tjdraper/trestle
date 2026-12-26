package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestMentionIsChosenFromTheSessionsFiles(t *testing.T) {
	t.Parallel()

	// Arrange
	term := openTerminal(t, "idle.json")
	folder := term.draftSession()
	if err := os.MkdirAll(filepath.Join(folder, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"docs/guide.md", "main.go"} {
		if err := os.WriteFile(filepath.Join(folder, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := &term.app.showing.prompt
	term.typeText("Read , please")
	for range len(", please") {
		term.send(tea.KeyPressMsg{Code: tea.KeyLeft})
	}

	// Act
	term.typeText("@doc")
	term.waitFor("docs/  ")
	term.press("tab")
	term.waitUntil("the files in the folder", func() bool {
		all := c.completions()
		return len(all) == 1 && all[0].path == "docs/guide.md"
	})
	term.press("enter")

	// Assert
	if got := c.area.Value(); got != "Read @docs/guide.md , please" {
		t.Fatalf("the box holds %q", got)
	}
	if len(c.completions()) > 0 || term.app.showing.draft.starting {
		t.Error("choosing a file left the list open, or sent the prompt")
	}
	blocks, _ := json.Marshal(promptBlocks(c.area.Value(), c.mentions, "/code/my app"))
	want := `[{"text":"Read ","type":"text"},{"name":"docs/guide.md","type":"resource_link","uri":"file:///code/my%20app/docs/guide.md"},{"text":" , please","type":"text"}]`
	if string(blocks) != want {
		t.Errorf("it sends %s", blocks)
	}
}

func TestOnlyChosenFilesAreMentioned(t *testing.T) {
	t.Parallel()

	chosen := map[string]bool{"a.go": true, "my notes.md": true, "docs": true}
	for text, want := range map[string]string{
		"@a.go":                  "a.go",
		"@b.go and me@a.go":      "",
		"@a.gox":                 "",
		"see @my notes.md now":   "my notes.md",
		"in @docs/ and\n@a.go":   "docs a.go",
		"in @docs/other.md only": "",
	} {
		// Act
		var got []string
		for _, b := range promptBlocks(text, chosen, "/code") {
			if name, ok := b["name"].(string); ok {
				got = append(got, name)
			}
		}

		// Assert
		if strings.Join(got, " ") != want {
			t.Errorf("%q mentions %q, want %q", text, got, want)
		}
	}
}

func TestEscapeHidesTheFilesForOneMention(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 100, 30)
	c := &s.app.showing.prompt
	found := func() {
		s.send(filesFound{session: s.app.showing, search: c.searches, files: []foundFile{{Path: "a.go"}}})
	}
	s.send(pressed("@"))
	found()

	// Act
	s.send(pressed("esc"))
	s.send(pressed("a"))
	found()

	// Assert
	if len(c.completions()) > 0 {
		t.Error("the list came back for the same mention")
	}

	// Act
	s.send(pressed("space"))
	s.send(pressed("@"))
	found()

	// Assert
	if len(c.completions()) != 1 {
		t.Error("the list didn't come for the next mention")
	}
}

func TestFileNameThatPrintsAsSomethingElseIsLeftOut(t *testing.T) {
	t.Parallel()

	// Arrange
	c := newComposer()
	c.insert("@")

	// Act
	c.tookFiles(filesFound{search: c.searches, files: []foundFile{{Path: "a\x1b[2Jb"}, {Path: "a\u202eb"}, {Path: "ok"}}})

	// Assert
	if all := c.completions(); len(all) != 1 || all[0].path != "ok" {
		t.Errorf("offers %+v", all)
	}
}
