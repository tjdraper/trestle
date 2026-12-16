package lines

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/acp/acptest"
)

// writeHarness writes a fake harness named claude into dir that says it's version.
func writeHarness(t *testing.T, dir, version string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho '" + version + " (Claude Code)'\n"
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: a script the test runs.
		t.Fatal(err)
	}
}

func TestHarnessOffTheLoginShellsPathIsFoundInAFallbackFolder(t *testing.T) {
	// Arrange
	home := t.TempDir()
	t.Setenv("HOME", home)
	local := filepath.Join(home, ".local", "bin")
	writeHarness(t, local, "2.1.330")
	h := &Harness{Command: "claude", VersionArgs: []string{"--version"}, Minimum: "2.1.328", FallbackDirs: []string{"~/.local/bin"}}

	// Act
	found, err := findHarness(context.Background(), h, []string{"PATH=" + t.TempDir()})

	// Assert
	if err != nil {
		t.Fatalf("findHarness returned %v, want the harness in ~/.local/bin", err)
	}
	if found.path != filepath.Join(local, "claude") || found.version != "2.1.330" || found.fallbackDir != local {
		t.Errorf("found %+v, want ~/.local/bin/claude at 2.1.330 from the fallback folder", found)
	}
	if found.foundIn() != "fallbackFolder" {
		t.Errorf("foundIn %q, want fallbackFolder", found.foundIn())
	}
}

func TestHarnessOnTheLoginShellsPathWinsOverAFallbackFolder(t *testing.T) {
	// Arrange
	onPath, fallback := t.TempDir(), t.TempDir()
	writeHarness(t, onPath, "2.1.331")
	writeHarness(t, fallback, "2.1.330")
	h := &Harness{Command: "claude", VersionArgs: []string{"--version"}, FallbackDirs: []string{fallback}}

	// Act
	found, err := findHarness(context.Background(), h, []string{"PATH=" + onPath})

	// Assert
	if err != nil || found.version != "2.1.331" || found.foundIn() != "loginShellPath" {
		t.Errorf("found %+v with %v, want the login shell's 2.1.331", found, err)
	}
}

func TestHarnessInNoFolderIsMissing(t *testing.T) {
	// Arrange
	h := &Harness{Command: "claude", FallbackDirs: []string{t.TempDir()}}

	// Act
	_, err := findHarness(context.Background(), h, []string{"PATH=" + t.TempDir()})

	// Assert
	if !errors.Is(err, ErrHarnessMissing) {
		t.Errorf("findHarness returned %v, want ErrHarnessMissing", err)
	}
}

func TestAppendPathAddsTheFolderLast(t *testing.T) {
	// Act
	got := appendPath([]string{"HOME=/h", "PATH=/usr/bin:/bin"}, "/h/.local/bin")
	none := appendPath([]string{"HOME=/h"}, "/h/.local/bin")

	// Assert
	if !slices.Equal(got, []string{"HOME=/h", "PATH=/usr/bin:/bin:/h/.local/bin"}) {
		t.Errorf("got %q", got)
	}
	if !slices.Equal(none, []string{"HOME=/h", "PATH=/h/.local/bin"}) {
		t.Errorf("without a PATH, got %q", none)
	}
}

func TestManifestRefusesARelativeFallbackFolder(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	manifest, _ := json.Marshal(map[string]any{
		"id":        "claude",
		"name":      "Claude",
		"agent":     map[string]any{"command": "agent"},
		"harness":   map[string]any{"command": "claude", "fallbackDirs": []string{".local/bin"}},
		"oversight": map[string]any{"modes": []string{"default"}},
	})
	if err := os.WriteFile(filepath.Join(dir, manifestFile), manifest, 0o600); err != nil {
		t.Fatal(err)
	}

	// Act
	_, err := ReadManifest(dir)

	// Assert
	if err == nil {
		t.Error("ReadManifest took a fallback folder relative to wherever the runner runs")
	}
}

func TestMissingHarnessNamesTheLoginShellItSearched(t *testing.T) {
	for _, tc := range []struct {
		name       string
		envErr     error
		wantFailed bool
	}{
		{"read", nil, false},
		{"waiting on a prompt", errors.New("the login shell timed out"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			agent := acptest.New(t, filepath.Join("testdata", "starts-logged-in.json"))
			lineDir := t.TempDir()
			manifest, _ := json.Marshal(map[string]any{
				"id":        "claude",
				"name":      "Claude",
				"agent":     map[string]any{"command": agent.Command, "env": agent.Env},
				"harness":   map[string]any{"command": "claude", "minimum": "2.1.328"},
				"oversight": map[string]any{"modes": []string{"default"}},
			})
			if err := os.WriteFile(filepath.Join(lineDir, manifestFile), manifest, 0o600); err != nil {
				t.Fatal(err)
			}
			m, err := ReadManifest(lineDir)
			if err != nil {
				t.Fatal(err)
			}
			empty := t.TempDir()
			r := NewRegistry(context.Background(), []Manifest{m}, Options{
				Log:          slog.New(slog.DiscardHandler),
				Environment:  func(context.Context) ([]string, error) { return []string{"PATH=" + empty}, tc.envErr },
				LoginShell:   "/bin/zsh",
				RestartDelay: 10 * time.Millisecond,
			})
			t.Cleanup(r.Close)
			c := &changes{}
			r.Subscribe(c.add)

			// Act
			r.Line("claude").Use()
			waitUntil(t, "the line settles", func() bool { return c.last().State == StateHarnessMissing })

			// Assert
			got := c.last().Harness
			if got == nil || got.LoginShell != "zsh" || got.LoginShellFailed != tc.wantFailed {
				t.Errorf("harness %+v, want loginShell zsh and loginShellFailed %v", got, tc.wantFailed)
			}
		})
	}
}

func TestMissingHarnessReadsTheLoginShellAgainOnTheNextCheck(t *testing.T) {
	// Arrange
	calls := 0
	r := NewRegistry(context.Background(), nil, Options{
		Log: slog.New(slog.DiscardHandler),
		Environment: func(context.Context) ([]string, error) {
			calls++
			return []string{"PATH=/usr/bin"}, nil
		},
	})
	t.Cleanup(r.Close)
	r.environment(context.Background())

	// Act
	r.recheckEnvironment()
	soon := calls
	r.environment(context.Background())
	afterSoon := calls
	r.envReadAt = time.Now().Add(-envRecheckAfter)
	r.environment(context.Background())
	r.environment(context.Background())

	// Assert
	if soon != 1 || afterSoon != 1 {
		t.Errorf("asked %d times right after the harness went missing, want 1", afterSoon)
	}
	if calls != 2 {
		t.Errorf("asked %d times, want 2: once, and once after the harness went missing and a moment passed", calls)
	}
}

func TestZshLoginShellWithoutClaudesFolderStillFindsItInLocalBin(t *testing.T) {
	// Arrange
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh isn't installed")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", zsh)
	// launchd starts the runner with a bare PATH, and zsh's config lives in HOME.
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")
	t.Setenv("ZDOTDIR", home)
	// Only fish's config adds ~/.local/bin, which a zsh login shell never reads.
	fishConfig := filepath.Join(home, ".config", "fish")
	if err := os.MkdirAll(fishConfig, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fishConfig, "config.fish"), []byte("fish_add_path ~/.local/bin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeHarness(t, filepath.Join(home, ".local", "bin"), "2.1.330")
	h := &Harness{Command: "claude", VersionArgs: []string{"--version"}, Minimum: "2.1.328", FallbackDirs: []string{"~/.local/bin"}}

	// Act
	env, envErr := LoginShellEnvironment(context.Background())
	found, err := findHarness(context.Background(), h, env)

	// Assert
	if envErr != nil {
		t.Fatalf("reading zsh's login environment: %v", envErr)
	}
	if err != nil || found.foundIn() != "fallbackFolder" || found.version != "2.1.330" {
		t.Errorf("found %+v with %v, want 2.1.330 from ~/.local/bin", found, err)
	}
}
