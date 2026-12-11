package lines

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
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
// the harness doesn't say in a form the runner reads.
type installedHarness struct {
	path, version string
}

// findHarness finds h in env's PATH and checks its version against the manifest's minimum.
func findHarness(ctx context.Context, h *Harness, env []string) (installedHarness, error) {
	path, err := lookPath(h.Command, env)
	if err != nil {
		return installedHarness{}, ErrHarnessMissing
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, h.VersionArgs...) //nolint:gosec // G204: the harness the line's manifest names.
	cmd.Env = env
	// A harness that won't say its version still runs, with its version left out (spec §6).
	out, _ := cmd.Output()
	found := installedHarness{path: path, version: versionPattern.FindString(string(out))}
	if found.version != "" && h.Minimum != "" && compareVersions(found.version, h.Minimum) < 0 {
		return found, &HarnessTooOldError{Found: found.version, Minimum: h.Minimum}
	}
	return found, nil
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
