package lines

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// LoginShellEnvironment is the environment a terminal would give a harness: what the user's
// login shell sets up, starting from the runner's own. launchd and systemd start the runner with
// a bare PATH that holds neither the harness nor the tools a session runs, such as git. When the
// shell can't be asked, it returns the runner's own environment.
func LoginShellEnvironment(ctx context.Context) ([]string, error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		return os.Environ(), fmt.Errorf("lines: SHELL isn't set")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	// The environment goes to its own descriptor, so anything the shell's startup files print
	// can't corrupt it. bash, zsh, and fish all take this form.
	r, w, err := os.Pipe()
	if err != nil {
		return os.Environ(), fmt.Errorf("lines: %w", err)
	}
	defer func() { _ = r.Close() }()
	cmd := exec.CommandContext(ctx, shell, "-l", "-c", "exec /usr/bin/env -0 >&3") //nolint:gosec // G204: the user's own login shell.
	cmd.ExtraFiles = []*os.File{w}
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	if err := cmd.Start(); err != nil {
		_ = w.Close()
		return os.Environ(), fmt.Errorf("lines: starting the login shell: %w", err)
	}
	_ = w.Close()
	var out bytes.Buffer
	_, readErr := out.ReadFrom(r)
	if err := cmd.Wait(); err != nil {
		return os.Environ(), fmt.Errorf("lines: the login shell failed: %w", err)
	}
	if readErr != nil {
		return os.Environ(), fmt.Errorf("lines: reading the login shell's environment: %w", readErr)
	}

	var env []string
	for _, kv := range bytes.Split(out.Bytes(), []byte{0}) {
		name, _, ok := bytes.Cut(kv, []byte("="))
		// The shell's own bookkeeping, such as SHLVL, comes along. It's harmless.
		if ok && envName.Match(name) {
			env = append(env, string(kv))
		}
	}
	if len(env) == 0 {
		return os.Environ(), fmt.Errorf("lines: the login shell printed no environment")
	}
	return env, nil
}

// lookPath finds name in the PATH of env, as a shell started with env would. exec.LookPath
// searches the runner's own PATH instead.
func lookPath(name string, env []string) (string, error) {
	if filepath.IsAbs(name) {
		return name, executableFile(name)
	}
	path := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) {
			continue
		}
		candidate := filepath.Join(dir, name)
		if executableFile(candidate) == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("lines: %s: %w", name, exec.ErrNotFound)
}

func executableFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() || info.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("lines: %s isn't an executable file: %w", filepath.Base(path), exec.ErrNotFound)
	}
	return nil
}
