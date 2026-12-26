// Package service runs the runner in the background as its user's service, and installs it with
// launchd on the Mac and systemd on Linux (§4 of the plan).
package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/attachments"
	"github.com/tjdraper/trestle/Runner/internal/authentication"
	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
	"github.com/tjdraper/trestle/Runner/internal/downloads"
	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/notifications"
	"github.com/tjdraper/trestle/Runner/internal/pairing"
	"github.com/tjdraper/trestle/Runner/internal/remote"
	"github.com/tjdraper/trestle/Runner/internal/search"
	"github.com/tjdraper/trestle/Runner/internal/sessions"
	"github.com/tjdraper/trestle/Runner/internal/settings"
	"github.com/tjdraper/trestle/Runner/internal/socket"
	"github.com/tjdraper/trestle/Runner/internal/store"
	"github.com/tjdraper/trestle/Runner/internal/tlsidentity"
)

// Config is what Run needs.
type Config struct {
	DataDir string
	Version string
	Build   string
	Log     *slog.Logger
	// IdentityStore keeps the runner's identity key. Nil keeps it where §8 of the plan says: the
	// Keychain on the Mac, and a file in the data directory on Linux.
	IdentityStore tlsidentity.KeyStore
}

// Run runs the runner until ctx is cancelled. It refuses to start while another runner uses the
// same data directory.
func Run(ctx context.Context, cfg Config) error {
	err := run(ctx, cfg)
	// Stopping a runner that's still starting cuts short whatever it was doing, which is no failure.
	if ctx.Err() != nil && errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func run(ctx context.Context, cfg Config) error {
	started := time.Now()
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("creating the data directory: %w", err)
	}
	// MkdirAll leaves an existing directory's mode alone.
	if err := os.Chmod(cfg.DataDir, 0o700); err != nil { //nolint:gosec // G302: a directory needs its search bit.
		return fmt.Errorf("restricting the data directory: %w", err)
	}

	instance, err := lockInstance(cfg.DataDir)
	if err != nil {
		cfg.Log.Warn("refused to start: another runner is running")
		return err
	}
	defer instance.release()

	db, err := store.Open(ctx, filepath.Join(cfg.DataDir, "trestle.db"))
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	// Holding the instance lock means no other runner is using a socket left here.
	socketPath := filepath.Join(cfg.DataDir, "runner.sock")
	if err := os.Remove(socketPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing the socket a stopped runner left: %w", err)
	}
	listener, err := socket.Listen(socketPath)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(socketPath) }()

	registry := lines.NewRegistry(ctx, lines.LoadManifests(cfg.Log, lineDirs(cfg.DataDir)...), lines.Options{
		Version:      cfg.Version,
		Log:          cfg.Log,
		Environment:  lines.LoginShellEnvironment,
		LoginShell:   os.Getenv("SHELL"),
		RestartDelay: time.Second,
		FetchLatest:  lines.FetchLatest,
		CommandDir:   commandDir(),
	})
	defer registry.Close()
	registry.CheckLatestEvery(24 * time.Hour)
	// Reading the installed version runs only the harness, so it can be often, and a harness
	// that updates itself has its models offered soon after.
	registry.CheckInstalledEvery(15 * time.Minute)

	keeper, err := settings.Load(ctx, db)
	if err != nil {
		return err
	}
	kept, err := attachments.Open(cfg.DataDir, db, cfg.Log)
	if err != nil {
		return err
	}
	coordinator := sessions.New(ctx, registry, db, keeper, cfg.Log)
	coordinator.Attachments = kept
	coordinator.OfferFolder = filepath.Join(cfg.DataDir, "offers")
	coordinator.WatchFolders()
	// Deferred after the registry's Close, so it runs first: once ctx is cancelled, the
	// coordinator's turns and polls end, then the lines stop.
	defer coordinator.Wait()

	index := search.New(db, coordinator, cfg.Log)
	coordinator.TurnEnded = index.TurnEnded
	indexed := make(chan struct{})
	go func() {
		index.Run(ctx)
		close(indexed)
	}()
	// Deferred after the coordinator's Wait, so it runs first: the index stops reading before the
	// lines stop.
	defer func() { <-indexed }()

	if cfg.IdentityStore == nil {
		cfg.IdentityStore = tlsidentity.DefaultStore(cfg.DataDir)
	}
	identity, err := tlsidentity.Load(cfg.IdentityStore)
	if err != nil {
		return err
	}
	keyHash := tlsidentity.EncodeKeyHash(identity.KeyHash)

	self := describe(cfg.Version, cfg.Build)
	notifier := notifications.New(ctx, db, devicekeys.Default("Trestle runner push key", cfg.DataDir, "push"), self.Name, coordinator.StillNews, cfg.Log)
	coordinator.Tell = notifier.SessionNews
	notifier.ResumeHeld(coordinator.Title)
	notifier.WatchBuilds(func() bool { return keeper.Get().BuildExpiryWarnings })
	defer notifier.Wait()
	server := socket.NewServer(self, cfg.Log)
	server.Notifications = notifier
	server.Network = &socket.Network{
		Identity:      identity,
		Auth:          authentication.New(db, keyHash, authentication.NewLimiter(time.Now), time.Now),
		Windows:       pairing.NewWindows(time.Now),
		Store:         db,
		AskPerson:     pairing.AskPerson,
		CheckPassword: pairing.CheckPassword,
		Now:           time.Now,
	}
	server.Remote = remote.New(db, devicekeys.Default("Trestle runner device key", cfg.DataDir, "runners"),
		remote.Self{Name: self.Name, Version: self.Version, Platform: self.OS}, cfg.Log)
	server.Lines = registry
	server.Sessions = coordinator
	server.Settings = keeper
	server.Search = index
	server.Attachments = kept
	server.Downloads = downloads.New(cfg.Log, time.Now)
	server.Restart = restarter(ctx, coordinator, cfg.Log, stop)
	defer server.Downloads.Close()
	cfg.Log.Info("runner started", "version", cfg.Version, "startup", time.Since(started).Round(time.Millisecond))
	err = server.Serve(ctx, listener)
	cfg.Log.Info("runner stopped", "uptime", time.Since(started).Round(time.Second))
	return err
}

// lineDirs are where the runner finds lines: those it ships with, in lines next to its binary or
// in Trestle.app's resources, then those the user adds, in lines in its data directory. A shipped
// line wins over an added one with the same ID.
func lineDirs(dataDir string) []string {
	dirs := []string{}
	if exe, err := executable(); err == nil {
		dirs = append(dirs, shippedLineDir(exe))
	}
	return append(dirs, filepath.Join(dataDir, "lines"))
}

// shippedLineDir is where the lines shipped with the binary at exe are. Inside Trestle.app, the
// binary is in Contents/Helpers, which code signing keeps for code alone, so they're in
// Contents/Resources.
func shippedLineDir(exe string) string {
	if app := carryingApp(exe); app != "" {
		return filepath.Join(app, "Contents", "Resources", "lines")
	}
	return filepath.Join(filepath.Dir(exe), "lines")
}

// carryingApp is the app bundle whose Contents/Helpers holds the binary at exe, or empty when
// it isn't in one.
func carryingApp(exe string) string {
	contents := filepath.Dir(filepath.Dir(exe))
	if filepath.Base(filepath.Dir(exe)) != "Helpers" || filepath.Base(contents) != "Contents" {
		return ""
	}
	return filepath.Dir(contents)
}

func describe(version, build string) socket.Runner {
	// A Mac's host name is often Ivy.local, and the runner is named for the computer, Ivy.
	name, _ := os.Hostname()
	name, _, _ = strings.Cut(name, ".")

	osName := map[string]string{"darwin": "macOS", "linux": "Linux"}[runtime.GOOS]
	arch := map[string]string{"amd64": "x86_64"}[runtime.GOARCH]
	if arch == "" {
		arch = runtime.GOARCH
	}
	app := ""
	if exe, err := executable(); err == nil {
		app = carryingApp(exe)
	}
	return socket.Runner{Name: name, Version: version, Build: build, OS: osName, Arch: arch, App: app}
}

// commandDir is the folder holding this trestle binary, or empty when it can't be found.
func commandDir() string {
	exe, err := executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}
