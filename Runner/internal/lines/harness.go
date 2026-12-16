package lines

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ErrHarnessMissing is returned when a line's harness isn't installed.
var ErrHarnessMissing = errors.New("lines: the harness isn't installed")

// HarnessTooOldError is returned when a line's harness is older than its manifest allows.
type HarnessTooOldError struct {
	Found, Minimum string
}

func (e *HarnessTooOldError) Error() string {
	return fmt.Sprintf("lines: the harness is %s, older than %s", e.Found, e.Minimum)
}

var versionPattern = regexp.MustCompile(`\d+(?:\.\d+)+`)

// installedHarness is where a line's harness is and which version it is, which is empty when
// the harness doesn't say in a form the runner reads. fallbackDir is the manifest's fallback
// folder it was found in, and empty when it was on the login shell's PATH.
type installedHarness struct {
	path, version, fallbackDir string
}

// foundIn names, for the log, where the harness was found, without its path.
func (h installedHarness) foundIn() string {
	if h.fallbackDir != "" {
		return "fallbackFolder"
	}
	return "loginShellPath"
}

// findHarness finds h in env's PATH, or else in its fallback folders, and checks its version
// against the manifest's minimum. A login shell other than the one a terminal starts, such as zsh
// under a terminal that runs fish, can leave the harness's folder off its PATH.
func findHarness(ctx context.Context, h *Harness, env []string) (installedHarness, error) {
	found := installedHarness{}
	path, err := lookPath(h.Command, env)
	if err != nil {
		path, found.fallbackDir = lookFallbackDirs(h.Command, h.FallbackDirs)
		if path == "" {
			return installedHarness{}, ErrHarnessMissing
		}
		env = appendPath(env, found.fallbackDir)
	}
	found.path = path
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, h.VersionArgs...) //nolint:gosec // G204: the harness the line's manifest names.
	cmd.Env = env
	// A harness that won't say its version still runs, with its version left out (spec §6).
	out, _ := cmd.Output()
	found.version = versionPattern.FindString(string(out))
	if found.version != "" && h.Minimum != "" && compareVersions(found.version, h.Minimum) < 0 {
		return found, &HarnessTooOldError{Found: found.version, Minimum: h.Minimum}
	}
	return found, nil
}

// lookFallbackDirs finds name in the first of dirs that has it, answering its path and the folder,
// with ~/ expanded, or empty strings when none does.
func lookFallbackDirs(name string, dirs []string) (path, dir string) {
	home, err := os.UserHomeDir()
	for _, d := range dirs {
		if rest, ok := strings.CutPrefix(d, "~/"); ok {
			if err != nil {
				continue
			}
			d = filepath.Join(home, rest)
		}
		candidate := filepath.Join(d, name)
		if executableFile(candidate) == nil {
			return candidate, d
		}
	}
	return "", ""
}

// appendPath adds dir to the end of env's PATH, so what the harness runs finds it as the harness
// was found.
func appendPath(env []string, dir string) []string {
	out := make([]string, 0, len(env)+1)
	added := false
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			if v != "" {
				v += string(filepath.ListSeparator)
			}
			kv = "PATH=" + v + dir
			added = true
		}
		out = append(out, kv)
	}
	if !added {
		out = append(out, "PATH="+dir)
	}
	return out
}

// parseVersion returns a version's numbers, or nil when it isn't a version such as 2.1.328.
func parseVersion(v string) []int {
	if versionPattern.FindString(v) != v {
		return nil
	}
	var parts []int
	for p := range strings.SplitSeq(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		parts = append(parts, n)
	}
	return parts
}

func compareVersions(a, b string) int {
	pa, pb := parseVersion(a), parseVersion(b)
	for i := range max(len(pa), len(pb)) {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}
