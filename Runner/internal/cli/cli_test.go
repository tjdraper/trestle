package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/acp/acptest"
	"github.com/tjdraper/trestle/Runner/internal/attachments"
	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/sessions"
	"github.com/tjdraper/trestle/Runner/internal/settings"
	"github.com/tjdraper/trestle/Runner/internal/socket"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

func TestMain(m *testing.M) {
	acptest.Main()
	os.Exit(m.Run())
}

// startRunner serves a runner named Ivy whose one line, claude, plays the recording in the
// sessions package's testdata, and returns its socket's path. Its data directory is the socket's
// folder.
func startRunner(t *testing.T, recording string) string {
	t.Helper()
	return startNamedRunner(t, "Ivy", recording)
}

// startNamedRunner is startRunner for a runner with another name.
func startNamedRunner(t *testing.T, name, recording string, configure ...func(*socket.Server, *store.Store)) string {
	t.Helper()
	agent := acptest.New(t, filepath.Join("..", "sessions", "testdata", recording))
	lineDir := t.TempDir()
	manifest, _ := json.Marshal(map[string]any{
		"id": "claude", "name": "Claude",
		"agent":     map[string]any{"command": agent.Command, "env": agent.Env},
		"oversight": map[string]any{"modes": []string{"plan", "default", "bypassPermissions"}},
	})
	if err := os.WriteFile(filepath.Join(lineDir, "manifest.json"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	mf, err := lines.ReadManifest(lineDir)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	ctx, cancel := context.WithCancel(context.Background())
	registry := lines.NewRegistry(ctx, []lines.Manifest{mf}, lines.Options{
		Version: "test", Log: log, RestartDelay: 10 * time.Millisecond,
		Environment: func(context.Context) ([]string, error) { return []string{"PATH=/usr/bin:/bin"}, nil },
	})
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "trestle.db"))
	if err != nil {
		t.Fatal(err)
	}
	keeper, err := settings.Load(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	coordinator := sessions.New(ctx, registry, db, keeper, log)

	// t.TempDir's path can pass the 104-byte limit on a Unix socket's path on the Mac.
	dir, err := os.MkdirTemp("/tmp", "trestle-cli-")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "runner.sock")
	l, err := socket.Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	server := socket.NewServer(socket.Runner{Name: name, Version: "test", OS: "macOS", Arch: "arm64"}, log)
	kept, err := attachments.Open(dir, db, log)
	if err != nil {
		t.Fatal(err)
	}
	coordinator.Attachments = kept
	server.Lines, server.Sessions, server.Settings, server.Attachments = registry, coordinator, keeper, kept
	for _, f := range configure {
		f(server, db)
	}
	served := make(chan struct{})
	go func() {
		_ = server.Serve(ctx, l)
		close(served)
	}()
	t.Cleanup(func() {
		cancel()
		<-served
		coordinator.Wait()
		registry.Close()
		_ = db.Close()
		_ = os.RemoveAll(dir)
	})
	return path
}

type result struct {
	code           int
	stdout, stderr string
}

// trestle runs one CLI command against the runner at socketPath.
func trestle(t *testing.T, socketPath string, terminal bool, stdin string, args ...string) result {
	t.Helper()
	return trestleTo(&lockedBuffer{}, socketPath, terminal, stdin, args...)
}

// trestleTo runs a command whose standard output a test can read while it runs.
func trestleTo(stdout *lockedBuffer, socketPath string, terminal bool, stdin string, args ...string) result {
	return runWith(stdout, Env{Terminal: terminal, SocketPath: socketPath, Version: "test", Platform: "macOS"}, stdin, args...)
}

// runWith runs one CLI command in env, with its standard streams set here.
func runWith(stdout *lockedBuffer, env Env, stdin string, args ...string) result {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stderr bytes.Buffer
	env.Stdin, env.Stdout, env.Stderr = strings.NewReader(stdin), stdout, &stderr
	code := Run(ctx, args, env)
	return result{code, stdout.String(), stderr.String()}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// waitFor waits until the buffer holds want.
func (b *lockedBuffer) waitFor(t *testing.T, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(b.String(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("the output never held %q: %q", want, b.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

const sessionA = "claude:aaaaaaaa-0000-4000-8000-000000000001"

func TestPersonAnswersPermissionOnlyAtTerminal(t *testing.T) {
	// Arrange
	path := startRunner(t, "permission.json")
	cwd := t.TempDir()
	// new follows the turn, which waits on the permission request until a person answers it.
	startedOut := &lockedBuffer{}
	startedDone := make(chan result)
	go func() {
		startedDone <- trestleTo(startedOut, path, false, "", "new", "--follow", "--json", "--cwd", cwd, "clean up the build folder")
	}()
	startedOut.waitFor(t, "permission/requested")

	// Act
	noTerminal := trestle(t, path, false, "1\ny\n", "answer", sessionA)
	asJSON := trestle(t, path, true, "1\ny\n", "answer", "--json", sessionA)
	declined := trestle(t, path, true, "1\nn\n", "answer", sessionA)
	answered := trestle(t, path, true, "1\ny\n", "answer", sessionA)
	started := <-startedDone
	followed := trestle(t, path, false, "", "follow", sessionA)

	// Assert
	if started.code != 0 {
		t.Fatalf("new --follow exited %d: %s", started.code, started.stderr)
	}
	for _, want := range []string{`"resume":"cd '`, "claude --resume aaaaaaaa-0000-4000-8000-000000000001", `"stopReason":"end_turn"`} {
		if !strings.Contains(started.stdout, want) {
			t.Errorf("new --follow printed %q, want it to contain %q", started.stdout, want)
		}
	}
	for name, r := range map[string]result{"without a terminal": noTerminal, "with --json": asJSON} {
		if r.code != exitNeedsPerson || r.stdout != "" {
			t.Errorf("answer %s exited %d and printed %q, want %d and nothing asked", name, r.code, r.stdout, exitNeedsPerson)
		}
	}
	if declined.code != 0 || !strings.Contains(declined.stdout, "rm -rf build") {
		t.Errorf("declining exited %d and printed %q", declined.code, declined.stdout)
	}
	if answered.code != 0 || !strings.Contains(answered.stdout, "Allow (allow_once)") {
		t.Errorf("answering exited %d and printed %q (%s)", answered.code, answered.stdout, answered.stderr)
	}
	// The refused and declined answers reached nobody, so the request was still waiting for the
	// one a person confirmed, and the turn ran to its end.
	for _, want := range []string{"> clean up the build folder", "[rm -rf build]", "answered by trestle CLI on macOS", "Done."} {
		if !strings.Contains(followed.stdout, want) {
			t.Errorf("follow printed %q, want it to contain %q", followed.stdout, want)
		}
	}
}

func TestExitCodes(t *testing.T) {
	// Arrange
	missing := filepath.Join(t.TempDir(), "runner.sock")

	// Act
	noRunner := trestle(t, missing, false, "", "status")
	noRunnerJSON := trestle(t, missing, false, "", "status", "--json")
	unknown := trestle(t, missing, false, "", "stauts")
	tooMany := trestle(t, missing, false, "", "follow", "a", "b")

	// Assert
	if noRunner.code != exitNoRunner || !strings.Contains(noRunner.stderr, "isn't running") {
		t.Errorf("status without a runner exited %d: %q", noRunner.code, noRunner.stderr)
	}
	var report map[string]map[string]string
	if noRunnerJSON.code != exitNoRunner || json.Unmarshal([]byte(noRunnerJSON.stderr), &report) != nil || report["error"]["message"] == "" {
		t.Errorf("status --json without a runner exited %d: %q, want the error as JSON", noRunnerJSON.code, noRunnerJSON.stderr)
	}
	for name, r := range map[string]result{"an unknown command": unknown, "too many arguments": tooMany} {
		if r.code != exitUsage {
			t.Errorf("%s exited %d, want %d", name, r.code, exitUsage)
		}
	}
}

func TestNewSetsTheSessionsModelEffortAndModeBeforeItsPrompt(t *testing.T) {
	// Arrange
	path := startRunner(t, "new-with-settings.json")

	// Act
	started := trestle(t, path, false, "", "new", "--json", "--model", "haiku", "--effort", "low", "--mode", "plan", "--cwd", t.TempDir())
	modes := trestle(t, path, false, "", "mode", sessionA)

	// Assert
	if started.code != 0 || !strings.Contains(started.stdout, sessionA) {
		t.Errorf("new with a model, effort, and mode exited %d: %q %q", started.code, started.stdout, started.stderr)
	}
	// The line's recording takes the mode only after the model and the effort, in that order.
	if !strings.Contains(modes.stdout, "* plan") {
		t.Errorf("the new session's modes are %q, want plan", modes.stdout)
	}
}

func TestNewWithLessOversightNeedsAPerson(t *testing.T) {
	// Arrange
	path := startRunner(t, "idle.json")

	// Act
	started := trestle(t, path, false, "", "new", "--mode", "bypassPermissions", "--cwd", t.TempDir())

	// Assert
	if started.code != exitNeedsPerson || !strings.Contains(started.stderr, "bypassPermissions") {
		t.Errorf("new with less oversight and no terminal exited %d: %q, want %d", started.code, started.stderr, exitNeedsPerson)
	}
}

func TestHelpSaysWhatEachFlagDoes(t *testing.T) {
	// Arrange
	missing := filepath.Join(t.TempDir(), "runner.sock")

	// Act
	help := trestle(t, missing, false, "", "new", "--help")

	// Assert
	if help.code != 0 || !strings.Contains(help.stdout, "--effort <level>   its effort") {
		t.Errorf("new --help exited %d: %q", help.code, help.stdout)
	}
}

func TestRunnerNamedForThisComputerIsThisComputersRunner(t *testing.T) {
	// Arrange
	path := startRunner(t, "idle.json")

	// Act
	status := trestle(t, path, false, "", "--runner", "ivy", "status", "--json")

	// Assert
	if status.code != 0 || !strings.Contains(status.stdout, `"lineId":"claude"`) {
		t.Errorf("--runner naming this computer's own runner exited %d: %q %q", status.code, status.stdout, status.stderr)
	}
}
