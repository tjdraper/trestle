package notifications

import (
	"context"
	"sync"
	"time"
)

// people is whether anyone is at a computer that runs one of the apps, as the apps' connections say.
type people struct {
	mu sync.Mutex
	at map[any]struct{}
	// leftAt is when the last of them left.
	leftAt time.Time
	// changed is closed, and replaced, when someone comes or the last one leaves.
	changed chan struct{}
}

func newPeople() *people {
	return &people{at: map[any]struct{}{}, changed: make(chan struct{})}
}

// set says whether a person is at the computer at the other end of connection, and reports whether
// that changed whether anyone is at any.
func (p *people) set(connection any, isThere bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	before := len(p.at) > 0
	if isThere {
		p.at[connection] = struct{}{}
	} else {
		delete(p.at, connection)
	}
	if before == (len(p.at) > 0) {
		return false
	}
	if before {
		p.leftAt = time.Now()
	}
	close(p.changed)
	p.changed = make(chan struct{})
	return true
}

// left returns how much longer the last person to leave still counts as there, which is 0 once
// they've been gone for grace, and a channel closed on the next change. While someone is there, it
// returns false.
func (p *people) left(grace time.Duration) (time.Duration, bool, <-chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.at) > 0 {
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
