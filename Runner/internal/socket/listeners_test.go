package socket

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"
)

// fakeComputer is a computer whose addresses change when a test says so. Its retry timer fires only
// when the test sends on again.
type fakeComputer struct {
	mu       sync.Mutex
	has      []netip.Addr
	readErr  error
	watchErr error
	changes  chan struct{}
	again    chan time.Time
	reads    int
	watches  int
	watching context.Context
	timers   int
}

func newFakeComputer(has ...string) *fakeComputer {
	c := &fakeComputer{changes: make(chan struct{}, 1), again: make(chan time.Time)}
	for _, a := range has {
		c.has = append(c.has, netip.MustParseAddr(a))
	}
	return c
}

func (c *fakeComputer) configure(s *Server) {
	s.addresses = func() ([]netip.Addr, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.reads++
		return c.has, c.readErr
	}
	s.watchAddresses = func(ctx context.Context) (<-chan struct{}, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.watches++
		c.watching = ctx
		return c.changes, c.watchErr
	}
	s.listenAgain = func() <-chan time.Time {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.timers++
		return c.again
	}
}

func (c *fakeComputer) set(change func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	change()
}

func (c *fakeComputer) counts() (reads, watches, timers int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads, c.watches, c.timers
}

func (c *fakeComputer) fireTimer(t *testing.T) {
	t.Helper()
	select {
	case c.again <- time.Now():
	case <-time.After(5 * time.Second):
		t.Fatal("nothing waits to try again")
	}
}

func (f *networkFixture) choose(t *testing.T, addresses ...string) {
	t.Helper()
	c := dial(t, f.path)
	send(t, c, helloInteractive)
	receive(t, c)
	if m := ask(t, c, 2, "settings/update", map[string]any{"settings": map[string]any{"listenAddresses": append([]string{}, addresses...)}}); m["error"] != nil {
		t.Fatalf("choosing %v got %v", addresses, m)
	}
}

func TestListensOnAnAddressThatAppearsAndStopsWhenItGoesAway(t *testing.T) {
	// Arrange
	computer := newFakeComputer()
	f := startNetworkWith(t, true, computer.configure)
	waitUntil(t, func() bool { reads, _, _ := computer.counts(); return reads > 0 })
	before := f.reachable()

	// Act
	computer.set(func() { computer.has = []netip.Addr{netip.MustParseAddr("127.0.0.1")} })
	computer.changes <- struct{}{}
	waitUntil(t, f.reachable)
	computer.set(func() { computer.has = nil })
	computer.changes <- struct{}{}

	// Assert
	waitUntil(t, func() bool { return !f.reachable() })
	if before {
		t.Error("the runner listened on an address the computer didn't have")
	}
	if _, _, timers := computer.counts(); timers != 0 {
		t.Errorf("started %d timers with nothing to try again", timers)
	}
}

func TestListensOnceATakenPortIsFree(t *testing.T) {
	// Arrange
	computer := newFakeComputer("127.0.0.1")
	f := startNetworkWith(t, false, computer.configure)
	taken, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", f.address)
	if err != nil {
		t.Fatal(err)
	}
	f.choose(t, "127.0.0.1")
	computer.fireTimer(t)
	waitUntil(t, func() bool { _, _, timers := computer.counts(); return timers == 2 })

	// Act
	_ = taken.Close()
	computer.fireTimer(t)
	waitUntil(t, f.reachable)

	// Assert
	_, _, before := computer.counts()
	computer.changes <- struct{}{}
	reads, _, _ := computer.counts()
	waitUntil(t, func() bool { now, _, _ := computer.counts(); return now > reads })
	time.Sleep(50 * time.Millisecond)
	if _, _, after := computer.counts(); after != before {
		t.Error("a timer still runs once the runner listens")
	}
}

func TestNothingIsWatchedUntilAnAddressIsChosen(t *testing.T) {
	// Arrange
	computer := newFakeComputer("127.0.0.1")
	f := startNetworkWith(t, false, computer.configure)

	// Act
	f.choose(t, "all")
	waitUntil(t, f.reachable)
	reads, watches, timers := computer.counts()
	f.choose(t, "127.0.0.1")
	waitUntil(t, func() bool { _, watches, _ := computer.counts(); return watches == 1 })
	f.choose(t)

	// Assert
	if reads+watches+timers != 0 {
		t.Errorf("with none and all chosen: %d reads, %d watches, and %d timers, want none", reads, watches, timers)
	}
	waitUntil(t, func() bool {
		computer.mu.Lock()
		defer computer.mu.Unlock()
		return computer.watching.Err() != nil
	})
}

func TestKeepsListeningWhileTheAddressesCannotBeRead(t *testing.T) {
	// Arrange
	computer := newFakeComputer("127.0.0.1")
	f := startNetworkWith(t, true, computer.configure)
	waitUntil(t, f.reachable)

	// Act
	computer.set(func() { computer.readErr, computer.has = errors.New("no"), nil })
	computer.changes <- struct{}{}
	computer.fireTimer(t)
	during := f.reachable()
	f.choose(t, "127.0.0.2")

	// Assert
	if !during {
		t.Error("the runner stopped listening because it couldn't read the addresses")
	}
	waitUntil(t, func() bool { return !f.reachable() })
}

func TestLooksOnATimerWhenTheAddressesCannotBeWatched(t *testing.T) {
	tests := map[string]func(*fakeComputer){
		"it can't start": func(c *fakeComputer) { c.watchErr = errors.New("no") },
		"it stops":       func(c *fakeComputer) { close(c.changes) },
	}
	for name, breakWatch := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			computer := newFakeComputer()
			breakWatch(computer)
			f := startNetworkWith(t, true, computer.configure)
			computer.fireTimer(t)

			// Act
			computer.set(func() { computer.has = []netip.Addr{netip.MustParseAddr("127.0.0.1")} })
			computer.fireTimer(t)

			// Assert
			waitUntil(t, f.reachable)
			if _, watches, _ := computer.counts(); watches != 1 {
				t.Errorf("started watching %d times, want once", watches)
			}
		})
	}
}

func TestWatchingTheComputersAddressesStartsAndStops(t *testing.T) {
	// Arrange
	ctx, cancel := context.WithCancel(t.Context())
	changes, err := watchAddresses(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// Act
	cancel()

	// Assert
	deadline := time.After(5 * time.Second)
	for {
		select {
		case _, open := <-changes:
			if !open {
				return
			}
		case <-deadline:
			t.Fatal("watching went on after it was cancelled")
		}
	}
}

func TestListensOnAnAddressThatAppearsWhileTheWatchStarts(t *testing.T) {
	// Arrange
	computer := newFakeComputer()

	// Act
	f := startNetworkWith(t, true, func(s *Server) {
		computer.configure(s)
		start := s.watchAddresses
		s.watchAddresses = func(ctx context.Context) (<-chan struct{}, error) {
			computer.set(func() { computer.has = []netip.Addr{netip.MustParseAddr("127.0.0.1")} })
			return start(ctx)
		}
	})

	// Assert
	waitUntil(t, f.reachable)
}
