package notifications

import (
	"context"
	"maps"
	"sync"
	"time"
)

// Place is what shows alerts of its own at the other end of a connection.
type Place struct {
	// DeviceID is whose choices of what to be told it follows.
	DeviceID string
	// IsTerminal is true for the TUI, which can run beside an app that would show the same alert.
	IsTerminal bool
}

// presence is what a connection last said about the person at it.
type presence struct {
	Place
	isThere bool
	// at is when it last said so, or, once they left, when they did. It's zero until someone has
	// been there.
	at time.Time
}

// people is whether anyone is at a computer that runs one of the apps, as the apps' connections say.
type people struct {
	mu     sync.Mutex
	places map[any]presence
	// leftAt is when the last of them left.
	leftAt time.Time
	// changed is closed, and replaced, when someone comes or the last one leaves.
	changed chan struct{}
}

func newPeople() *people {
	return &people{places: map[any]presence{}, changed: make(chan struct{})}
}

// set says whether a person is at the computer at the other end of connection, and reports whether
// that changed whether anyone is at any.
func (p *people) set(connection any, place Place, isThere bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	before := p.anyoneLocked()
	now := p.places[connection]
	if isThere || now.isThere {
		now.at = time.Now()
	}
	now.Place, now.isThere = place, isThere
	p.places[connection] = now
	return p.changedLocked(before)
}

// forget drops a connection that ended, and reports whether that changed whether anyone is at any.
func (p *people) forget(connection any) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	before := p.anyoneLocked()
	delete(p.places, connection)
	return p.changedLocked(before)
}

func (p *people) anyoneLocked() bool {
	for _, there := range p.places {
		if there.isThere {
			return true
		}
	}
	return false
}

func (p *people) changedLocked(before bool) bool {
	if before == p.anyoneLocked() {
		return false
	}
	if before {
		p.leftAt = time.Now()
	}
	close(p.changed)
	p.changed = make(chan struct{})
	return true
}

// others returns what the connection last said, and what every other one did.
func (p *people) others(connection any) (own presence, others map[any]presence) {
	p.mu.Lock()
	defer p.mu.Unlock()
	others = maps.Clone(p.places)
	delete(others, connection)
	return p.places[connection], others
}

// isBefore is whether a person was at other later than at p, so other shows the alert. Between an
// app and a terminal, someone at both is at the app, since using a terminal on the app's computer is
// using that computer.
func (p presence) isBefore(other presence) bool {
	switch {
	case p.isThere != other.isThere:
		return other.isThere
	case p.IsTerminal && !other.IsTerminal:
		return p.isThere || !other.at.IsZero() && !other.at.Before(p.at)
	case !p.IsTerminal && other.IsTerminal:
		return !other.isBefore(p)
	}
	return other.at.After(p.at)
}

// left returns how much longer the last person to leave still counts as there, which is 0 once
// they've been gone for grace, and a channel closed on the next change. While someone is there, it
// returns false.
func (p *people) left(grace time.Duration) (time.Duration, bool, <-chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.anyoneLocked() {
		return 0, false, p.changed
	}
	return max(0, grace-time.Since(p.leftAt)), true, p.changed
}

// anyone is whether anyone is at a computer, or was within grace.
func (p *people) anyone(grace time.Duration) bool {
	remaining, isEmpty, _ := p.left(grace)
	return !isEmpty || remaining > 0
}

// waitUntilAway waits until nobody has been at a computer for grace, so an app that restarts or
// loses its connection for a moment doesn't look like someone leaving. It returns false when ctx is
// cancelled first.
func (p *people) waitUntilAway(ctx context.Context, grace time.Duration) bool {
	for ctx.Err() == nil {
		remaining, isEmpty, changed := p.left(grace)
		if isEmpty && remaining == 0 {
			return true
		}
		var waited <-chan time.Time
		if isEmpty {
			waited = time.After(remaining)
		}
		select {
		case <-ctx.Done():
		case <-changed:
		case <-waited:
		}
	}
	return false
}
