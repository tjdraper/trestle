package lines

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ErrNoUpdate is returned for updating a harness whose manifest names no update command.
var ErrNoUpdate = errors.New("lines: the harness has no update command")

// UpdateFailedError is returned when a harness's update command fails or runs too long. Output
// is the end of what it printed, for a person to read, and never logged.
type UpdateFailedError struct {
	Output string
}

func (e *UpdateFailedError) Error() string {
	return "lines: the harness's update command failed"
}

const (
	// updateTimeout bounds a harness's update command (Protocol/spec.md §6).
	updateTimeout = 5 * time.Minute
	// updateOutputLimit is how much of the end of an update command's output is kept.
	updateOutputLimit = 4 << 10
	// latestSizeLimit bounds the answer of a harness's latest-release URL, which is a version.
	latestSizeLimit = 1 << 10
)

// FetchLatest reads the version at url, over HTTPS with TLS 1.3 alone, as nothing the runner
// sends leaves the computer on anything less.
func FetchLatest(ctx context.Context, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("asking for the harness's latest release: %w", err)
	}
	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13},
		Proxy:           http.ProxyFromEnvironment,
	}}
	res, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("asking for the harness's latest release: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("asking for the harness's latest release: status %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, latestSizeLimit))
	if err != nil {
		return "", fmt.Errorf("reading the harness's latest release: %w", err)
	}
	version := versionPattern.FindString(string(body))
	if version == "" {
		return "", errors.New("the harness's latest release isn't a version")
	}
	return version, nil
}

// CheckLatestEvery checks each harness's latest release now, and every period after, until the
// registry closes.
func (r *Registry) CheckLatestEvery(period time.Duration) {
	if r.fetchLatest == nil {
		return
	}
	r.wg.Go(func() {
		ticker := time.NewTicker(period)
		defer ticker.Stop()
		for {
			r.CheckLatest(r.ctx)
			select {
			case <-r.ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
}

// CheckInstalledEvery reads each harness's installed version every period until the registry
// closes, since the harness's own updater can change it while the runner runs.
func (r *Registry) CheckInstalledEvery(period time.Duration) {
	r.wg.Go(func() {
		ticker := time.NewTicker(period)
		defer ticker.Stop()
		for {
			select {
			case <-r.ctx.Done():
				return
			case <-ticker.C:
			}
			for _, l := range r.lines {
				if l.manifest.Harness != nil {
					l.refreshHarness(r.ctx)
				}
			}
		}
	})
}

// CheckLatest reads the installed version and the latest release of each harness whose manifest
// says where its updater looks, and tells subscribers of any change.
func (r *Registry) CheckLatest(ctx context.Context) {
	for _, l := range r.lines {
		h := l.manifest.Harness
		if h == nil || h.Update == nil || h.Update.Latest == "" {
			continue
		}
		latest, err := r.fetchLatest(ctx, h.Update.Latest)
		if err != nil {
			r.log.Info("couldn't check for a harness update", "lineId", l.manifest.ID, "error", err)
			continue
		}
		l.refreshHarness(ctx)
		l.mu.Lock()
		changed := l.latest != latest
		l.latest = latest
		installed := l.harness.version
		l.mu.Unlock()
		r.log.Info("checked for a harness update", "lineId", l.manifest.ID, "installed", installed, "latest", latest)
		if changed {
			r.publish(l)
		}
	}
}

// refreshHarness reads the harness's version again, since its own updater can change it while
// the line runs, and starts the line again if it was too old or missing.
func (l *Line) refreshHarness(ctx context.Context) {
	found, err := findHarness(ctx, l.manifest.Harness, l.registry.environment(ctx))
	var tooOld *HarnessTooOldError
	if err != nil && !errors.As(err, &tooOld) {
		return
	}
	l.mu.Lock()
	changed := l.harness.version != found.version
	l.harness.version = found.version
	if l.harness.path == "" {
		l.harness = found
	}
	stopped := l.state == StateHarnessTooOld || l.state == StateHarnessMissing
	l.mu.Unlock()
	switch {
	case stopped && err == nil:
		l.Use()
	case changed:
		l.registry.publish(l)
	}
}

// UpdateHarness runs the update command of the line's harness, and answers the harness once
// it has read the version again.
func (r *Registry) UpdateHarness(ctx context.Context, lineID string) (HarnessInfo, error) {
	l := r.Line(lineID)
	if l == nil {
		return HarnessInfo{}, ErrNotFound
	}
	h := l.manifest.Harness
	if h == nil || h.Update == nil || len(h.Update.Args) == 0 {
		return HarnessInfo{}, ErrNoUpdate
	}
	l.updating.Lock()
	defer l.updating.Unlock()

	env := r.environment(ctx)
	found, err := findHarness(ctx, h, env)
	var tooOld *HarnessTooOldError
	if err != nil && !errors.As(err, &tooOld) {
		return HarnessInfo{}, err
	}
	if found.fallbackDir != "" {
		env = appendPath(env, found.fallbackDir)
	}

	started := time.Now()
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, found.path, h.Update.Args...) //nolint:gosec // G204: the harness and arguments the line's manifest names.
	cmd.Env = env
	cmd.Dir, _ = os.UserHomeDir()
	cmd.WaitDelay = 5 * time.Second
	var output tail
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Run(); err != nil {
		r.log.Warn("the harness's update failed", "lineId", lineID, "timedOut", ctx.Err() != nil, "duration", time.Since(started).Round(time.Second))
		return HarnessInfo{}, &UpdateFailedError{Output: output.String()}
	}
	l.refreshHarness(ctx)
	info := l.Info()
	// An updater can decline and still succeed, as `claude update` does when a package manager
	// such as mise or Homebrew installed Claude Code, so a version that didn't move is a failure
	// whose output says why.
	if info.Harness != nil && info.Harness.Latest != "" && info.Harness.Version == found.version {
		r.log.Warn("the harness's update left its version unchanged", "lineId", lineID, "duration", time.Since(started).Round(time.Second))
		return HarnessInfo{}, &UpdateFailedError{Output: output.String()}
	}
	r.log.Info("updated the harness", "lineId", lineID, "from", found.version, "to", info.Harness.Version, "duration", time.Since(started).Round(time.Second))
	return *info.Harness, nil
}

// tail keeps the end of what's written to it.
type tail struct {
	b []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if extra := len(t.b) - updateOutputLimit; extra > 0 {
		t.b = t.b[extra:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	return strings.ToValidUTF8(strings.TrimSpace(string(t.b)), "")
}
