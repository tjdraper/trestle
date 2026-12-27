// Package sockettest starts a runner for the tests of its clients, with a fake agent for its line. A
// test package's TestMain has to call acptest.Main first.
package sockettest

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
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

// fakeLogin prints a link, then waits for a code, as `claude auth login` does.
const fakeLogin = `echo "To log in, visit: https://example.com/oauth?code=true"; printf "Paste code: "; read code; test "$code" = good`

// Start serves a runner whose one line, claude, plays the recording at a path, and returns its
// socket's path. Its data directory is the socket's folder.
func Start(t *testing.T, name, recording string, configure ...func(*socket.Server, *store.Store)) string {
	t.Helper()
	agent := acptest.New(t, recording)
	lineDir := t.TempDir()
	manifest, _ := json.Marshal(map[string]any{
		"id": "claude", "name": "Claude",
		"agent":     map[string]any{"command": agent.Command, "env": agent.Env},
		"oversight": map[string]any{"modes": []string{"plan", "default", "bypassPermissions"}},
		"login":     map[string]any{"command": "/bin/sh", "args": []string{"-c", fakeLogin}},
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
	dir, err := os.MkdirTemp("/tmp", "trestle-test-")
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
