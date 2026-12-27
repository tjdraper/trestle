package cli

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeAmpRun answers as amp does for an account with two threads, one of which won't export.
func fakeAmpRun(updated string) func(context.Context, string, ...string) ([]byte, error) {
	return func(_ context.Context, _ string, args ...string) ([]byte, error) {
		switch args[1] {
		case "list":
			return []byte(`[{"id":"T-1","updated":"` + updated + `","tree":"file:///home/me/git/app"},{"id":"T-2","updated":"x","tree":""}]`), nil
		case "export":
			if args[2] == "T-1" {
				return []byte(`{"title":"Fix the clock","updatedAt":"2026-11-20T09:30:00Z","env":{"initial":{"hostname":"Ivy.local"}},"messages":[
					{"role":"user","protocolMessageID":"M-1","content":[{"type":"text","text":"Fix it"}]}]}`), nil
			}
		}
		return nil, errors.New("exit status 1")
	}
}

func TestImportingAmpTwiceBringsInOnlyWhatChanged(t *testing.T) {
	// Arrange
	path := startRunner(t, "idle.json")
	run := func(updated string, args ...string) result {
		env := Env{SocketPath: path, Version: "test", Platform: "macOS", RunHarness: fakeAmpRun(updated), HarnessRetry: 1}
		return runWith(&lockedBuffer{}, env, "", append([]string{"import", "amp"}, args...)...)
	}

	// Act
	elsewhere := run("one", "--from", "Clu")
	first := run("one", "--map", "/home/me/git=/Volumes/git")
	listed := trestle(t, path, false, "", "sessions", "--line", "imported-amp")
	shown := trestle(t, path, false, "", "show", "imported-amp:T-1")
	second := run("one", "--json")
	changed := run("two", "--json")
	deleted := trestle(t, path, false, "", "delete", "--yes", "imported-amp:T-1")
	third := run("three", "--again", "--json")

	// Assert
	if !strings.Contains(elsewhere.stdout, "Imported 0 sessions. Left out those from other computers: Ivy (1).") {
		t.Errorf("importing only Clu's printed %q", elsewhere.stdout)
	}
	if first.code != exitFailed || !strings.Contains(first.stdout, "Imported 1 session.") || !strings.Contains(first.stderr, "T-2") {
		t.Errorf("the first import: %+v", first)
	}
	if !strings.Contains(listed.stdout, "Fix the clock") || !strings.Contains(listed.stdout, "in /Volumes/git/app") {
		t.Errorf("the list has %q", listed.stdout)
	}
	if !strings.Contains(shown.stdout, "Fix it") {
		t.Errorf("showing it printed %q", shown.stdout)
	}
	for name, c := range map[string]struct{ got, want string }{
		"nothing changed": {second.stdout, `"imported":0,"unchanged":1,"deleted":0,"failed":1`},
		"it changed":      {changed.stdout, `"imported":1,"unchanged":0,"deleted":0,"failed":1`},
		"it was deleted":  {third.stdout, `"imported":0,"unchanged":0,"deleted":1,"failed":1`},
	} {
		if !strings.Contains(c.got, c.want) {
			t.Errorf("once %s, importing printed %q, want %s", name, c.got, c.want)
		}
	}
	if deleted.code != 0 {
		t.Errorf("deleting it got %+v", deleted)
	}
}

func TestImportIsUsedWrongly(t *testing.T) {
	// Arrange
	path := startRunner(t, "idle.json")

	for _, args := range [][]string{
		{"import"}, {"import", "hive"}, {"import", "openclaw", "--from", "Ivy"}, {"import", "amp", "--from", ""}, {"import", "amp", "--map", "git=/b"}, {"--runner", "Clu", "import", "amp"},
	} {
		// Act
		got := trestle(t, path, false, "", args...)

		// Assert
		if got.code != exitUsage {
			t.Errorf("%v got %+v, want wrong usage", args, got)
		}
	}
}
