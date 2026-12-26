package service

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/tlsidentity"
)

// runInBackground starts Run on dataDir and returns a function that stops it and returns its error.
func runInBackground(t *testing.T, dataDir string) func() error {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Config{
			DataDir: dataDir, Version: "test", Log: slog.New(slog.DiscardHandler),
			IdentityStore: tlsidentity.FileStore{Path: filepath.Join(filepath.Dir(dataDir), "identity.key")},
		})
	}()
	waitFor(t, func() bool {
		c, err := (&net.Dialer{}).DialContext(t.Context(), "unix", filepath.Join(dataDir, "runner.sock"))
		if err == nil {
			_ = c.Close()
		}
		return err == nil
	})
	return func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			return errors.New("Run didn't return")
		}
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for range 100 {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out")
}

// shortTempDir keeps the socket's path under the Mac's 104-byte limit.
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "trestle-run-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "data")
}

func TestSecondRunnerRefusesToStart(t *testing.T) {
	// Arrange
	dataDir := shortTempDir(t)
	stop := runInBackground(t, dataDir)
	defer func() { _ = stop() }()

	// Act
	err := Run(context.Background(), Config{
		DataDir: dataDir, Version: "test", Log: slog.New(slog.DiscardHandler),
		IdentityStore: tlsidentity.FileStore{Path: filepath.Join(filepath.Dir(dataDir), "identity.key")},
	})

	// Assert
	if !errors.Is(err, ErrAlreadyRunning) {
		t.Errorf("second Run returned %v, want ErrAlreadyRunning", err)
	}
	// The refused runner mustn't have taken the first one's socket away.
	c, err := (&net.Dialer{}).DialContext(t.Context(), "unix", filepath.Join(dataDir, "runner.sock"))
	if err != nil {
		t.Fatalf("the first runner's socket stopped answering: %v", err)
	}
	_ = c.Close()
}

func TestRunnerStartsAfterOneThatStoppedAndLeftItsSocket(t *testing.T) {
	// Arrange
	dataDir := shortTempDir(t)
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		t.Fatal(err)
	}
	// A killed runner leaves its socket file, with nothing listening.
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dataDir, "runner.sock"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	l.SetUnlinkOnClose(false)
	_ = l.Close()

	// Act
	stop := runInBackground(t, dataDir)

	// Assert
	if err := stop(); err != nil {
		t.Errorf("Run returned %v", err)
	}
	info, err := os.Stat(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o700 {
		t.Errorf("data directory mode %o, want 700", mode)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "runner.sock")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the socket is still there after stopping: %v", err)
	}
}

func TestStoppingARunnerThatIsStillStartingIsNoFailure(t *testing.T) {
	// Arrange
	dataDir := shortTempDir(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Act
	err := Run(ctx, Config{
		DataDir: dataDir, Version: "test", Log: slog.New(slog.DiscardHandler),
		IdentityStore: tlsidentity.FileStore{Path: filepath.Join(filepath.Dir(dataDir), "identity.key")},
	})

	// Assert
	if err != nil {
		t.Errorf("Run returned %v", err)
	}
}

func TestTheCarryingAppIsTheBundleAroundContentsHelpers(t *testing.T) {
	for exe, want := range map[string]string{
		"/Applications/Trestle.app/Contents/Helpers/trestle":              "/Applications/Trestle.app",
		"/Users/example/Downloads/Trestle 2.app/Contents/Helpers/trestle": "/Users/example/Downloads/Trestle 2.app",
		"/home/example/.local/share/trestle-dev/trestle":                  "",
		"/opt/Helpers/trestle":                                            "",
	} {
		// Act
		got := carryingApp(exe)

		// Assert
		if got != want {
			t.Errorf("carryingApp(%q) = %q, want %q", exe, got, want)
		}
	}
}

func TestShippedLinesAreInTheAppsResourcesInsideAnAppBundle(t *testing.T) {
	for exe, want := range map[string]string{
		"/Applications/Trestle.app/Contents/Helpers/trestle": "/Applications/Trestle.app/Contents/Resources/lines",
		"/home/example/.local/share/trestle-dev/trestle":     "/home/example/.local/share/trestle-dev/lines",
		"/opt/MacOS/trestle": "/opt/MacOS/lines",
	} {
		// Act
		got := shippedLineDir(exe)

		// Assert
		if got != want {
			t.Errorf("shippedLineDir(%q) = %q, want %q", exe, got, want)
		}
	}
}
