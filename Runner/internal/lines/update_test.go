package lines

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/acp/acptest"
)

// latestRelease is the harness's newest release in these tests.
const latestRelease = "2.1.331"

// startUpdatableLine starts a line whose fake harness says the version in a file, and whose update
// command, `claude update`, runs updateScript.
func startUpdatableLine(t *testing.T, installed, updateScript string) (*Registry, *changes) {
	t.Helper()
	agent := acptest.New(t, filepath.Join("testdata", "starts-logged-in.json"))
	bin := t.TempDir()
	versionFile := filepath.Join(bin, "version")
	if err := os.WriteFile(versionFile, []byte(installed), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nif [ \"$1\" = update ]; then\n" + updateScript + "\nfi\necho \"$(cat '" + versionFile + "') (Claude Code)\"\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: a script the test runs.
		t.Fatal(err)
	}
	lineDir := t.TempDir()
	manifest, _ := json.Marshal(map[string]any{
		"id":    "claude",
		"name":  "Claude",
		"agent": map[string]any{"command": agent.Command, "env": agent.Env},
		"harness": map[string]any{
			"command": "claude", "versionArgs": []string{"--version"}, "minimum": "2.1.328",
			"update": map[string]any{"latest": "https://example.invalid/latest", "args": []string{"update"}},
		},
		"oversight": map[string]any{"modes": []string{"plan", "default"}},
	})
	if err := os.WriteFile(filepath.Join(lineDir, manifestFile), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := ReadManifest(lineDir)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRegistry(context.Background(), []Manifest{m}, Options{
		Version:      "test",
		Log:          slog.New(slog.DiscardHandler),
		Environment:  func(context.Context) ([]string, error) { return []string{"PATH=" + bin + ":/bin:/usr/bin"}, nil },
		RestartDelay: 10 * time.Millisecond,
		FetchLatest:  func(context.Context, string) (string, error) { return latestRelease, nil },
	})
	t.Cleanup(r.Close)
	c := &changes{}
	r.Subscribe(c.add)
	r.Line("claude").Use()
	return r, c
}

func TestANewerReleaseIsOfferedUntilTheHarnessIsUpdated(t *testing.T) {
	// Arrange
	r, c := startUpdatableLine(t, "2.1.330", `echo 2.1.331 > "$(dirname "$0")/version"; echo Updated`)
	waitUntil(t, "the line runs", func() bool { return c.last().State == StateRunning })

	// Act
	r.CheckLatest(context.Background())
	offered := *r.Line("claude").Info().Harness
	updated, err := r.UpdateHarness(context.Background(), "claude")

	// Assert
	if offered.Latest != "2.1.331" || !offered.Updatable {
		t.Errorf("before updating, the harness was %+v, want latest 2.1.331 and updatable", offered)
	}
	if err != nil || updated.Version != "2.1.331" || updated.Latest != "" {
		t.Errorf("updating answered %+v, %v, want version 2.1.331 with no newer release", updated, err)
	}
	if got := c.last().Harness; got == nil || got.Version != "2.1.331" {
		t.Errorf("the last line/changed had harness %+v, want version 2.1.331", got)
	}
}

func TestAHarnessThatUpdatesItselfIsNoticedWithoutAskingForItsLatestRelease(t *testing.T) {
	// Arrange
	r, c := startUpdatableLine(t, "2.1.353", ":")
	waitUntil(t, "the line runs", func() bool { return c.last().State == StateRunning })
	l := r.Line("claude")
	l.mu.Lock()
	versionFile := filepath.Join(filepath.Dir(l.harness.path), "version")
	l.mu.Unlock()

	// Act
	if err := os.WriteFile(versionFile, []byte("2.1.354"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.CheckInstalledEvery(10 * time.Millisecond)

	// Assert
	waitUntil(t, "the new version is told", func() bool {
		h := c.last().Harness
		return h != nil && h.Version == "2.1.354"
	})
}

func TestAnOlderOrEqualReleaseIsNotOffered(t *testing.T) {
	// Arrange
	r, c := startUpdatableLine(t, "2.1.331", ":")
	waitUntil(t, "the line runs", func() bool { return c.last().State == StateRunning })

	// Act
	r.CheckLatest(context.Background())

	// Assert
	if got := r.Line("claude").Info().Harness.Latest; got != "" {
		t.Errorf("offered %q, want nothing when the harness is the latest", got)
	}
}

func TestAFailedUpdateAnswersTheEndOfItsOutput(t *testing.T) {
	// Arrange
	r, c := startUpdatableLine(t, "2.1.330", "echo 'Another update is in progress' >&2; exit 1")
	waitUntil(t, "the line runs", func() bool { return c.last().State == StateRunning })

	// Act
	_, err := r.UpdateHarness(context.Background(), "claude")

	// Assert
	var failed *UpdateFailedError
	if !errors.As(err, &failed) || !strings.Contains(failed.Output, "Another update is in progress") {
		t.Errorf("updating returned %v, want the command's output in an UpdateFailedError", err)
	}
}

func TestAnUpdateThatLeavesTheVersionAnswersItsOutput(t *testing.T) {
	// Arrange
	r, c := startUpdatableLine(t, "2.1.330", "echo 'Claude is managed by a package manager.'")
	waitUntil(t, "the line runs", func() bool { return c.last().State == StateRunning })
	r.CheckLatest(context.Background())

	// Act
	_, err := r.UpdateHarness(context.Background(), "claude")

	// Assert
	var failed *UpdateFailedError
	if !errors.As(err, &failed) || !strings.Contains(failed.Output, "managed by a package manager") {
		t.Errorf("updating returned %v, want the command's output in an UpdateFailedError", err)
	}
	if got := r.Line("claude").Info().Harness.Latest; got != latestRelease {
		t.Errorf("after the update declined, latest was %q, want %s still offered", got, latestRelease)
	}
}

func TestUpdatingAHarnessTooOldStartsTheLine(t *testing.T) {
	// Arrange
	r, c := startUpdatableLine(t, "2.1.99", `echo 2.1.331 > "$(dirname "$0")/version"`)
	waitUntil(t, "the line settles", func() bool { return c.last().State == StateHarnessTooOld })

	// Act
	_, err := r.UpdateHarness(context.Background(), "claude")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the line runs", func() bool { return c.last().State == StateRunning })
}

func TestALineWithoutAnUpdateCommandCantBeUpdated(t *testing.T) {
	// Arrange
	r, _ := startLine(t, "starts-logged-in.json", "2.1.330")

	// Act
	_, err := r.UpdateHarness(context.Background(), "claude")

	// Assert
	if !errors.Is(err, ErrNoUpdate) {
		t.Errorf("updating returned %v, want ErrNoUpdate", err)
	}
}
