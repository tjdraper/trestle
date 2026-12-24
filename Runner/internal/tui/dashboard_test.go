package tui

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDashboardListsWhatNeedsYouFirst(t *testing.T) {
	t.Parallel()

	// Arrange
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.Local)
	ago := func(hours int) time.Time { return now.Add(-time.Duration(hours) * time.Hour) }
	link := &runnerLink{name: "Ivy", sessions: map[string]summary{}}
	for _, s := range []summary{
		{SessionID: "old", UpdatedAt: ago(200)}, {SessionID: "today", UpdatedAt: ago(1)}, {SessionID: "pinned", UpdatedAt: ago(30), Pinned: true},
		{SessionID: "unread", UpdatedAt: ago(2), Unread: true}, {SessionID: "asks", UpdatedAt: ago(50), State: "waitingOnPerson"},
		{SessionID: "works", UpdatedAt: ago(0), State: "running"}, {SessionID: "archived", UpdatedAt: ago(0), Archived: true},
		{SessionID: "failed", UpdatedAt: ago(3), Error: &problem{Code: codeLoginRequired}},
	} {
		link.sessions[s.SessionID] = s
	}
	d := newDashboard([]*runnerLink{link})

	// Act
	got := ""
	for _, s := range d.sections(now) {
		got += s.name + ":"
		for _, e := range s.entries {
			got += " " + e.session.SessionID
		}
		got += "\n"
	}

	// Assert
	want := "Needs You: asks unread failed\nWorking: works\nPinned: pinned\nToday: today\nTuesday, December 15: old\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSearchPutsTitlesFirstAndInterleavesRunners(t *testing.T) {
	t.Parallel()

	// Arrange
	ivy := &runnerLink{name: "Ivy", sessions: map[string]summary{"titled": {SessionID: "titled", Title: "Fix the parser"}}}
	clu := &runnerLink{name: "Clu", sessions: map[string]summary{}}
	d := newDashboard([]*runnerLink{ivy, clu})
	d.search.SetValue("parser")
	hits := func(ids ...string) (out []hit) {
		for _, id := range ids {
			out = append(out, hit{Session: summary{SessionID: id}})
		}
		return out
	}

	// Act
	d.took(found{link: ivy, query: "parser", hits: hits("titled", "i1", "i2")})
	d.took(found{link: clu, query: "parser", hits: hits("c1")})
	d.took(found{link: clu, query: "pars", hits: hits("stale")})

	// Assert
	got := ""
	for _, e := range d.entries() {
		got += e.session.SessionID + " "
	}
	if want := "titled c1 i1 i2 "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDroppedFileIsAttachedAndOtherTextIsPasted(t *testing.T) {
	t.Parallel()

	// Arrange
	path := filepath.Join(t.TempDir(), "a file.txt")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c := newComposer()

	// Act
	c.paste("'" + path + "'")
	c.paste("/no/such/file")

	// Assert
	if len(c.files) != 1 || c.files[0] != path {
		t.Errorf("attached %q, want %q", c.files, path)
	}
	if got := c.area.Value(); got != "/no/such/file" {
		t.Errorf("the box holds %q", got)
	}
}

func TestSlashCommandCompletes(t *testing.T) {
	t.Parallel()

	// Arrange
	c := newComposer()
	c.commands = []slashCommand{{Name: "compact"}, {Name: "review"}, {Name: "security-review"}}

	// Act
	for _, name := range []string{"/", "r", "e", "v", "down", "tab"} {
		c.key(pressed(name))
	}

	// Assert
	if got := c.area.Value(); got != "/security-review " {
		t.Errorf("the box holds %q", got)
	}
}
