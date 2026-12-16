package socket

import (
	"sync"
	"time"
)

const (
	// failedPairingsWindow is how long a failed pairing attempt counts in runner/status.
	failedPairingsWindow = 24 * time.Hour
	// runnerChangedInterval is the least time between runner/changed notifications, so a flood of
	// attempts from many addresses can't flood the clients.
	runnerChangedInterval = 10 * time.Second
)

// pairingFailures is runner/status's pairingFailures (spec §6).
type pairingFailures struct {
	Count  int    `json:"count"`
	Latest string `json:"latest"`
}

// failedPairings counts the failed pairing attempts of the last day, in memory only, so a restart
// forgets them. It keeps one counter for each minute, which bounds its memory however many
// attempts there are.
type failedPairings struct {
	now func() time.Time

	mu        sync.Mutex
	perMinute map[int64]int
	latest    time.Time
}

func newFailedPairings(now func() time.Time) *failedPairings {
	return &failedPairings{now: now, perMinute: map[int64]int{}}
}

// add counts a failed attempt.
func (f *failedPairings) add() {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	f.perMinute[now.Unix()/60]++
	f.latest = now
	f.forget(now)
}

// recent returns the failures of the last day, or nil when there were none.
func (f *failedPairings) recent() *pairingFailures {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forget(f.now())
	count := 0
	for _, n := range f.perMinute {
		count += n
	}
	if count == 0 {
		return nil
	}
	return &pairingFailures{Count: count, Latest: f.latest.UTC().Truncate(time.Second).Format(time.RFC3339)}
}

func (f *failedPairings) forget(now time.Time) {
	oldest := now.Add(-failedPairingsWindow).Unix() / 60
	for minute := range f.perMinute {
		if minute <= oldest {
			delete(f.perMinute, minute)
		}
	}
}

// runnerNotices sends runner/changed to every signed-in connection when what runner/status says
// changes, at most once in each interval, and the latest state once the wait is over.
type runnerNotices struct {
	interval time.Duration

	mu      sync.Mutex
	sentAt  time.Time
	pending *time.Timer
}

// changed asks for a runner/changed, and sends it now or when the interval since the last one is over.
func (n *runnerNotices) changed(send func()) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.pending != nil {
		return
	}
	wait := n.interval - time.Since(n.sentAt)
	if n.sentAt.IsZero() || wait <= 0 {
		n.sentAt = time.Now()
		go send()
		return
	}
	n.pending = time.AfterFunc(wait, func() {
		n.mu.Lock()
		n.pending = nil
		n.sentAt = time.Now()
		n.mu.Unlock()
		send()
	})
}
