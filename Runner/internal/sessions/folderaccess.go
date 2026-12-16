package sessions

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/store"
)

// A project's access, as projects/list says it (Protocol/spec.md §7). A folder that can be read
// or is missing has none.
const (
	accessDenied  = "denied"
	accessWaiting = "waiting"
)

const (
	// accessWaitsAfter is how long listing a folder can take before the runner calls it waiting.
	accessWaitsAfter = 5 * time.Second
	// accessChecksEvery is how often the runner checks the projects' folders again.
	accessChecksEvery = 5 * time.Minute
)

// folderAccess keeps whether the runner can list each project's folder. On a Mac a folder under
// Documents, Desktop, Downloads, or a removable volume can wait on a privacy prompt for
// Trestle.app, and macOS blocks the read until someone answers it. So each check reads on a
// goroutine of its own, and a read that finishes late updates the result.
type folderAccess struct {
	// list reads at most one entry of the folder. It returns an error that is fs.ErrPermission
	// when the folder can't be listed for lack of permission.
	list func(ctx context.Context, path string) error
	// waitsAfter is how long list can take before the folder counts as waiting.
	waitsAfter time.Duration
	// changed is called, off any lock, after any folder's access changed.
	changed func()

	mu      sync.Mutex
	folders map[string]*folderState
}

type folderState struct {
	access   string
	inFlight bool
}

func newFolderAccess(changed func()) *folderAccess {
	return &folderAccess{list: listOneEntry, waitsAfter: accessWaitsAfter, changed: changed, folders: map[string]*folderState{}}
}

// listOneEntry opens the folder and reads one name from it.
func listOneEntry(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := os.Open(path) //nolint:gosec // G304: a project's folder, opened to find out whether it can be listed.
	if err != nil {
		return err //nolint:wrapcheck // The caller only asks whether it's a permission error.
	}
	defer func() { _ = dir.Close() }()
	_, err = dir.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err //nolint:wrapcheck // The caller only asks whether it's a permission error.
}

// of is the folder's access, or empty.
func (a *folderAccess) of(path string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if f := a.folders[path]; f != nil {
		return f.access
	}
	return ""
}

// checkNew checks the folders nobody has checked yet.
func (a *folderAccess) checkNew(ctx context.Context, paths []string) {
	a.mu.Lock()
	var unseen []string
	for _, p := range paths {
		if a.folders[p] == nil {
			unseen = append(unseen, p)
		}
	}
	a.mu.Unlock()
	a.check(ctx, unseen)
}

// checkAll checks every folder again, skipping a folder whose last check hasn't finished, and
// forgets the folders that aren't in paths.
func (a *folderAccess) checkAll(ctx context.Context, paths []string) {
	keep := make(map[string]bool, len(paths))
	for _, p := range paths {
		keep[p] = true
	}
	a.mu.Lock()
	for p := range a.folders {
		if !keep[p] {
			delete(a.folders, p)
		}
	}
	a.mu.Unlock()
	a.check(ctx, paths)
}

func (a *folderAccess) check(ctx context.Context, paths []string) {
	for _, path := range paths {
		a.mu.Lock()
		f := a.folders[path]
		if f == nil {
			f = &folderState{}
			a.folders[path] = f
		}
		start := !f.inFlight
		f.inFlight = true
		a.mu.Unlock()
		if start {
			go a.checkOne(ctx, path, f)
		}
	}
}

func (a *folderAccess) checkOne(ctx context.Context, path string, f *folderState) {
	var mu sync.Mutex
	finished := false
	timer := time.AfterFunc(a.waitsAfter, func() {
		mu.Lock()
		defer mu.Unlock()
		if !finished {
			a.set(f, accessWaiting)
		}
	})
	err := a.list(ctx, path)
	timer.Stop()
	mu.Lock()
	finished = true
	result := ""
	if errors.Is(err, fs.ErrPermission) {
		result = accessDenied
	}
	a.set(f, result)
	mu.Unlock()
	a.mu.Lock()
	f.inFlight = false
	a.mu.Unlock()
}

// set records the folder's access and reports a change.
func (a *folderAccess) set(f *folderState, access string) {
	a.mu.Lock()
	changed := f.access != access
	f.access = access
	a.mu.Unlock()
	if changed && a.changed != nil {
		a.changed()
	}
}

// counts is how many folders are denied and how many are waiting, for the log.
func (a *folderAccess) counts() (denied, waiting int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, f := range a.folders {
		switch f.access {
		case accessDenied:
			denied++
		case accessWaiting:
			waiting++
		}
	}
	return denied, waiting
}

// WatchFolders checks the projects' folders now and every five minutes until the coordinator's
// context is cancelled. Set it up before the first client connects.
func (m *Coordinator) WatchFolders() {
	m.wg.Go(func() {
		ticker := time.NewTicker(m.accessEvery)
		defer ticker.Stop()
		for {
			m.checkFolders()
			select {
			case <-ticker.C:
			case <-m.ctx.Done():
				return
			}
		}
	})
}

func (m *Coordinator) checkFolders() {
	projects, err := m.store.Projects(m.ctx)
	if err != nil {
		return
	}
	m.access.checkAll(m.ctx, projectPaths(projects))
}

func projectPaths(projects []store.Project) []string {
	paths := make([]string, len(projects))
	for i, p := range projects {
		paths[i] = p.Path
	}
	return paths
}
