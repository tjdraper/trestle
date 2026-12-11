package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
)

const systemdUnit = "trestle-runner.service"

// InstallOptions are what installing the runner needs beyond the binary itself.
type InstallOptions struct {
	// AssociatedBundleID is used only on the Mac.
	AssociatedBundleID string
}

// Install writes a systemd user unit for the running binary, enables and starts it, and turns on
// lingering so it starts at boot without anyone logging in.
func Install(ctx context.Context, _ InstallOptions) error {
	program, err := executable()
	if err != nil {
		return err
	}
	if strings.ContainsAny(program, " \t\n\"'\\%$") {
		return fmt.Errorf("the binary's path holds a character systemd would read specially; move it somewhere plainer")
	}
	path, err := unitPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G301: systemd's user unit folder is conventionally readable.
		return fmt.Errorf("creating the systemd user unit folder: %w", err)
	}
	if err := os.WriteFile(path, userUnit(program), 0o644); err != nil { //nolint:gosec // G306: units are conventionally readable, and hold no secret.
		return fmt.Errorf("writing the systemd unit: %w", err)
	}
	if err := systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	if err := systemctl(ctx, "enable", "--now", systemdUnit); err != nil {
		return err
	}
	// enable --now leaves an already-running runner on the old binary.
	if err := systemctl(ctx, "restart", systemdUnit); err != nil {
		return err
	}
	u, err := user.Current()
	if err != nil {
		return fmt.Errorf("finding the current user: %w", err)
	}
	if out, err := exec.CommandContext(ctx, "loginctl", "enable-linger", u.Username).CombinedOutput(); err != nil { //nolint:gosec // G204: the user's own name.
		return fmt.Errorf("loginctl enable-linger: %w: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// Uninstall stops and disables the unit and removes it. Lingering stays on, since other user
// services may rely on it.
func Uninstall(ctx context.Context) error {
	path, err := unitPath()
	if err != nil {
		return err
	}
	_ = systemctl(ctx, "disable", "--now", systemdUnit)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing the systemd unit: %w", err)
	}
	return systemctl(ctx, "daemon-reload")
}

func systemctl(ctx context.Context, args ...string) error {
	out, err := exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...).CombinedOutput() //nolint:gosec // G204: the arguments are the runner's own.
	if err != nil {
		return fmt.Errorf("systemctl --user %s: %w: %s", strings.Join(args, " "), err, bytes.TrimSpace(out))
	}
	return nil
}

func unitPath() (string, error) {
	config := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(config) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("finding the home folder: %w", err)
		}
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, "systemd", "user", systemdUnit), nil
}

func userUnit(program string) []byte {
	return []byte(`[Unit]
Description=Trestle runner

[Service]
ExecStart=` + program + ` runner
Restart=always
RestartSec=2
UMask=0077

[Install]
WantedBy=default.target
`)
}
