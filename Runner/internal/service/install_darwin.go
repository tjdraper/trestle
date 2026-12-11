package service

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// launchdLabel names the development runner's LaunchAgent. E1 replaces it with the agent
// Trestle.app registers through SMAppService.
const launchdLabel = "trestle.runner"

// InstallOptions are what installing the runner needs beyond the binary itself.
type InstallOptions struct {
	// AssociatedBundleID is the app that privacy prompts for the runner name, such as the Debug
	// app's bundle ID.
	AssociatedBundleID string
}

// Install writes a LaunchAgent for the running binary to ~/Library/LaunchAgents and starts it.
// launchd starts it at login and again whenever it exits.
func Install(ctx context.Context, opts InstallOptions) error {
	if opts.AssociatedBundleID == "" {
		return errors.New("the Mac needs --associated-bundle-id, the Debug app's bundle ID, so privacy prompts name the app")
	}
	program, err := executable()
	if err != nil {
		return err
	}
	path, err := plistPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G301: ~/Library/LaunchAgents is a standard folder others' tools expect readable.
		return fmt.Errorf("creating ~/Library/LaunchAgents: %w", err)
	}

	// Replacing a loaded agent needs it booted out first, or launchd keeps the old one.
	if err := bootout(ctx); err != nil {
		return err
	}
	if err := os.WriteFile(path, launchAgentPlist(program, opts.AssociatedBundleID), 0o644); err != nil { //nolint:gosec // G306: launchd plists are conventionally readable, and hold no secret.
		return fmt.Errorf("writing the LaunchAgent: %w", err)
	}
	if out, err := exec.CommandContext(ctx, "launchctl", "bootstrap", guiDomain(), path).CombinedOutput(); err != nil { //nolint:gosec // G204: the plist path is the runner's own, under the user's home.
		return fmt.Errorf("launchctl bootstrap: %w: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// Uninstall stops the LaunchAgent and removes its plist.
func Uninstall(ctx context.Context) error {
	path, err := plistPath()
	if err != nil {
		return err
	}
	if err := bootout(ctx); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing the LaunchAgent: %w", err)
	}
	return nil
}

// bootout stops the agent if it's loaded, and waits for launchd to finish removing it, which it
// does after bootout returns. Loading it again before then fails.
func bootout(ctx context.Context) error {
	service := guiDomain() + "/" + launchdLabel
	_ = exec.CommandContext(ctx, "launchctl", "bootout", service).Run() //nolint:gosec // G204: the domain and label are the runner's own.
	for range 50 {
		if !loaded(ctx, service) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("launchd didn't stop the runner's LaunchAgent")
}

// loaded reports whether launchd has service, which launchctl print fails for when it doesn't.
func loaded(ctx context.Context, service string) bool {
	return exec.CommandContext(ctx, "launchctl", "print", service).Run() == nil //nolint:gosec // G204: the domain and label are the runner's own.
}

func guiDomain() string {
	return "gui/" + strconv.Itoa(os.Getuid())
}

func plistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("finding the home folder: %w", err)
	}
	return filepath.Join(home, "Library", "LaunchAgents", launchdLabel+".plist"), nil
}

// launchAgentPlist is the LaunchAgent that runs program as the runner. Umask 077 keeps what the
// runner creates private to its user unless it chooses otherwise.
func launchAgentPlist(program, associatedBundleID string) []byte {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>` + launchdLabel + `</string>
    <key>ProgramArguments</key>
    <array>
        <string>`)
	_ = xml.EscapeText(&b, []byte(program))
	b.WriteString(`</string>
        <string>runner</string>
    </array>
    <key>AssociatedBundleIdentifiers</key>
    <array>
        <string>`)
	_ = xml.EscapeText(&b, []byte(associatedBundleID))
	b.WriteString(`</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
    <key>ProcessType</key>
    <string>Interactive</string>
    <key>Umask</key>
    <integer>63</integer>
</dict>
</plist>
`)
	return b.Bytes()
}
