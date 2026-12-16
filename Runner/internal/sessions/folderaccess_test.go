package sessions

import (
	"context"
	"io/fs"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func accessOf(t *testing.T, m *Coordinator) map[string]any {
	t.Helper()
	r, err := call(func(a Answer) { m.Projects(context.Background(), a) })
	if err != nil {
		t.Fatalf("projects/list failed: %v", err)
	}
	access := map[string]any{}
	for _, p := range r.(map[string]any)["projects"].([]map[string]any) {
		access[p["path"].(string)] = p["access"]
	}
	return access
}

func TestProjectsSayWhichFoldersCantBeListed(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "idle.json")
	m.access.waitsAfter = 20 * time.Millisecond
	release := make(chan struct{})
	var slowChecks atomic.Int32
	m.access.list = func(_ context.Context, path string) error {
		switch path {
		case "/denied":
			return &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
		case "/slow":
			slowChecks.Add(1)
			<-release
		}
		return nil
	}
	for _, path := range []string{"/denied", "/slow", "/fine"} {
		if _, err := m.store.ProjectFor(context.Background(), path); err != nil {
			t.Fatal(err)
		}
	}
	subscriber := newFollower("subscriber", true)
	m.mu.Lock()
	m.subscribers[subscriber] = &subscription{m: m, f: subscriber, changed: map[string]bool{}, removed: map[string]bool{}}
	m.mu.Unlock()
	var released sync.Once
	t.Cleanup(func() { released.Do(func() { close(release) }) })

	// Act
	m.WatchFolders()
	subscriber.waitFor(t, "the slow folder waiting", func(msg message) bool {
		return msg.Method == "projects/changed" && accessIn(msg) == "/denied=denied /slow=waiting"
	})
	m.checkFolders()
	duringWait := accessOf(t, m)
	released.Do(func() { close(release) })
	subscriber.waitFor(t, "the slow folder readable", func(msg message) bool {
		return msg.Method == "projects/changed" && accessIn(msg) == "/denied=denied"
	})

	// Assert
	if duringWait["/denied"] != "denied" || duringWait["/slow"] != "waiting" || duringWait["/fine"] != nil {
		t.Errorf("access while the slow folder waited was %v, want denied, waiting, and none", duringWait)
	}
	if n := slowChecks.Load(); n != 1 {
		t.Errorf("the slow folder was read %d times, want one check in flight at a time", n)
	}
}

// accessIn lists the projects/changed notification's projects that have access, sorted by path.
func accessIn(msg message) string {
	projects, _ := msg.Params["projects"].([]any)
	var out string
	for _, p := range projects {
		project := p.(map[string]any)
		if access, ok := project["access"].(string); ok {
			if out != "" {
				out += " "
			}
			out += project["path"].(string) + "=" + access
		}
	}
	return out
}
