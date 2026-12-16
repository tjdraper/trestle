package lines

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/acp"
	"github.com/tjdraper/trestle/Runner/internal/acp/acptest"
)

func TestMain(m *testing.M) {
	acptest.Main()
	os.Exit(m.Run())
}

// changes records every line/changed the registry publishes.
type changes struct {
	mu    sync.Mutex
	infos []Info
}

func (c *changes) add(i Info) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.infos = append(c.infos, i)
}

func (c *changes) states() []State {
	c.mu.Lock()
	defer c.mu.Unlock()
	var s []State
	for _, i := range c.infos {
		if len(s) == 0 || s[len(s)-1] != i.State {
			s = append(s, i.State)
		}
	}
	return s
}

func (c *changes) last() Info {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.infos[len(c.infos)-1]
}

// startLine starts a Claude-like line whose agent plays recording, with a fake harness that says
// it's harnessVersion, or none when harnessVersion is empty.
func startLine(t *testing.T, recording, harnessVersion string) (*Registry, *changes) {
	t.Helper()
	agent := acptest.New(t, filepath.Join("testdata", recording))
	bin := t.TempDir()
	if harnessVersion != "" {
		script := "#!/bin/sh\necho '" + harnessVersion + " (Claude Code)'\n"
		if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: a script the test runs.
			t.Fatal(err)
		}
	}
	lineDir := t.TempDir()
	manifest, _ := json.Marshal(map[string]any{
		"id":        "claude",
		"name":      "Claude",
		"agent":     map[string]any{"command": agent.Command, "env": agent.Env},
		"harness":   map[string]any{"command": "claude", "versionArgs": []string{"--version"}, "minimum": "2.1.328"},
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
		Environment:  func(context.Context) ([]string, error) { return []string{"PATH=" + bin}, nil },
		RestartDelay: 10 * time.Millisecond,
	})
	t.Cleanup(r.Close)
	c := &changes{}
	r.Subscribe(c.add)
	r.Line("claude").Use()
	return r, c
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLineStartsAndReportsItsLogin(t *testing.T) {
	// Arrange
	_, c := startLine(t, "starts-logged-in.json", "2.1.330")

	// Act
	waitUntil(t, "the line reports its login", func() bool {
		return c.last().Login.State == "authenticated"
	})

	// Assert
	got := c.last()
	if got.State != StateRunning {
		t.Errorf("state %q, want running", got.State)
	}
	if got.Harness == nil || *got.Harness != (HarnessInfo{Version: "2.1.330", Minimum: "2.1.328"}) {
		t.Errorf("harness %+v, want version 2.1.330 and minimum 2.1.328", got.Harness)
	}
	wantCaps := Capabilities{Prompt: PromptCapabilities{Image: true, EmbeddedContext: true}, SetTitle: true, Delete: true, Read: true, Steer: true}
	if got.Capabilities == nil || *got.Capabilities != wantCaps {
		t.Errorf("capabilities %+v, want %+v", got.Capabilities, wantCaps)
	}
	if want := []State{StateStarting, StateRunning}; !slices.Equal(c.states(), want) {
		t.Errorf("states %v, want %v", c.states(), want)
	}
	if want := []string{"plan", "default"}; !slices.Equal(got.Oversight.Modes, want) {
		t.Errorf("oversight %+v, want the manifest's modes %v", got.Oversight, want)
	}
}

func TestLineRestartsAfterACrash(t *testing.T) {
	// Arrange
	_, c := startLine(t, "crashes-once.json", "2.1.330")

	// Act
	want := []State{StateStarting, StateRunning, StateRestarting, StateRunning}
	waitUntil(t, "the line runs again", func() bool { return slices.Equal(c.states(), want) })

	// Assert
	time.Sleep(100 * time.Millisecond)
	if got := c.states(); !slices.Equal(got, want) {
		t.Errorf("states %v, want %v", got, want)
	}
}

func TestLineThatKeepsCrashingStopsUntilUsedAgain(t *testing.T) {
	// Arrange
	r, c := startLine(t, "always-crashes.json", "2.1.330")
	waitUntil(t, "the line is crashed", func() bool { return c.last().State == StateCrashed })

	// Act
	r.List(func([]Info) {})
	listed := c.last().State
	r.Line("claude").Use()

	// Assert
	if listed != StateCrashed {
		t.Errorf("listing restarted a crashed line: state %q", listed)
	}
	waitUntil(t, "using it starts it again", func() bool { return c.last().State != StateCrashed })
}

func TestHarnessTooOldOrMissingKeepsTheLineFromStarting(t *testing.T) {
	for _, tc := range []struct {
		name, version string
		want          State
		wantErr       func(error) bool
	}{
		{"too old", "2.1.99", StateHarnessTooOld, func(err error) bool { var e *HarnessTooOldError; return errors.As(err, &e) }},
		{"missing", "", StateHarnessMissing, func(err error) bool { return errors.Is(err, ErrHarnessMissing) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			r, c := startLine(t, "starts-logged-in.json", tc.version)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			// Act
			waitUntil(t, "the line settles", func() bool { return c.last().State != StateStarting })
			readyErr := r.Line("claude").Ready(ctx)

			// Assert
			if got := c.last(); got.State != tc.want || got.Capabilities != nil {
				t.Errorf("state %q with capabilities %+v, want %q and none", got.State, got.Capabilities, tc.want)
			}
			if !tc.wantErr(readyErr) {
				t.Errorf("Ready returned %v, want the line's harness problem", readyErr)
			}
		})
	}
}

func TestAuthRequiredMarksTheLineLoggedOut(t *testing.T) {
	// Arrange
	r, c := startLine(t, "needs-login.json", "2.1.330")
	waitUntil(t, "the line runs", func() bool { return c.last().State == StateRunning })
	if got := c.last().Login.State; got != "unknown" {
		t.Fatalf("login %q before any request, want unknown", got)
	}

	// Act
	err := r.Line("claude").Call(t.Context(), "session/new", map[string]any{"cwd": "/tmp", "mcpServers": []any{}}, nil)

	// Assert
	var acpErr *acp.Error
	if !errors.As(err, &acpErr) || acpErr.Code != acp.CodeAuthRequired {
		t.Errorf("session/new returned %v, want auth_required", err)
	}
	if got := c.last().Login.State; got != "unauthenticated" {
		t.Errorf("login %q, want unauthenticated", got)
	}
}

func TestLoginShellEnvironmentIsAskedAgainAfterAFailure(t *testing.T) {
	// Arrange
	calls := 0
	r := NewRegistry(context.Background(), nil, Options{
		Log: slog.New(slog.DiscardHandler),
		Environment: func(context.Context) ([]string, error) {
			calls++
			if calls == 1 {
				return []string{"PATH=/usr/bin"}, errors.New("the login shell failed")
			}
			return []string{"PATH=/opt/homebrew/bin"}, nil
		},
	})
	t.Cleanup(r.Close)

	// Act
	failed := r.environment(context.Background())
	soon := r.environment(context.Background())
	r.envFailedAt = time.Now().Add(-envRetryAfter)
	later := r.environment(context.Background())
	kept := r.environment(context.Background())

	// Assert
	if failed[0] != "PATH=/usr/bin" || soon[0] != "PATH=/usr/bin" {
		t.Errorf("before the retry, got %q and %q, want the runner's own PATH", failed, soon)
	}
	if later[0] != "PATH=/opt/homebrew/bin" || kept[0] != "PATH=/opt/homebrew/bin" {
		t.Errorf("after the retry, got %q and %q, want the login shell's PATH", later, kept)
	}
	if calls != 2 {
		t.Errorf("the login shell was asked %d times, want 2: once, and once after the failure aged", calls)
	}
}

func TestLinePassesItsQuotaThrough(t *testing.T) {
	// Arrange
	_, c := startLine(t, "quota.json", "2.1.330")

	// Act
	waitUntil(t, "the line reports its exhausted pool", func() bool {
		return strings.Contains(string(c.last().Quota), `"exhausted"`)
	})

	// Assert
	got := c.last().Quota
	if !strings.Contains(string(got), `"futureField":1`) {
		t.Errorf("quota %s lost a field the runner doesn't know", got)
	}
	var seen bool
	c.mu.Lock()
	for _, i := range c.infos {
		seen = seen || strings.Contains(string(i.Quota), `"available"`)
	}
	c.mu.Unlock()
	if !seen {
		t.Error("the answer to quota/status was never published")
	}
}
