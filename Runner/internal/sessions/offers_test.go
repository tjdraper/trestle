package sessions

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// keptBeforeUpdate is what the line offered under the harness's previous version.
var keptBeforeUpdate = store.LineOffer{
	ACP:            json.RawMessage(`{"configOptions":[{"id":"model","options":[{"value":"opus","name":"Opus 5.5"}]}]}`),
	ACPFromNew:     true,
	HarnessVersion: "2.1.353",
}

// waitForOffer waits for the line to offer what done accepts, and fails the test after a while.
func waitForOffer(t *testing.T, m *Coordinator, done func(*lines.Offered) bool) *lines.Offered {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if offered := m.lines.Line("claude").Info().Offered; offered != nil && done(offered) {
			return offered
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the line offers %+v, still not what the test waited for", m.lines.Line("claude").Info().Offered)
	return nil
}

func TestAnUpdatedHarnessHasWhatItOffersRefreshedWithoutASessionShown(t *testing.T) {
	// Arrange
	m := startCoordinatorWith(t, "refresh-offer.json", lineSetup{harnessVersion: "2.1.354", offer: &keptBeforeUpdate})
	ctx := context.Background()
	subscriber := newFollower("subscriber", true)
	m.mu.Lock()
	m.subscribers[subscriber] = &subscription{m: m, f: subscriber, changed: map[string]bool{}, removed: map[string]bool{}}
	m.mu.Unlock()

	// Act
	m.lines.Line("claude").Use()

	// Assert
	offered := waitForOffer(t, m, func(o *lines.Offered) bool { return len(o.Commands) > 0 && o.HarnessVersion == "2.1.354" })
	if !strings.Contains(string(offered.ACP), "Opus 5.6") || offered.HarnessVersion != "2.1.354" {
		t.Errorf("the line offers %s from version %q, want Opus 5.6 from 2.1.354", offered.ACP, offered.HarnessVersion)
	}
	if !strings.Contains(string(offered.Commands), "compact") {
		t.Errorf("the line offers commands %s, want the refreshed session's", offered.Commands)
	}
	if s, _ := m.existing(m.lines.Line("claude"), "dddddddd-0000-4000-8000-000000000004"); s != nil {
		t.Errorf("the session opened to refresh the offer is %s, want it unknown to clients", s.id)
	}
	var kept store.LineOffer
	deadline := time.Now().Add(5 * time.Second)
	for kept.HarnessVersion != "2.1.354" || len(kept.Commands) == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("the store keeps %+v, want the refreshed offer, its commands, and its version", kept)
		}
		offers, err := m.store.LineOffers(ctx)
		if err != nil {
			t.Fatal(err)
		}
		kept = offers["claude"]
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(string(kept.ACP), "Opus 5.6") {
		t.Errorf("the store keeps %s, want the refreshed models", kept.ACP)
	}
	for _, msg := range subscriber.messages() {
		if strings.HasPrefix(msg.Method, "session") {
			t.Errorf("a subscriber was sent %s, want nothing about the refreshing session", msg.Method)
		}
	}
}

func TestAFailedRefreshKeepsWhatTheLineOffered(t *testing.T) {
	// Arrange
	logged := &syncBuffer{}
	m := startCoordinatorWith(t, "refresh-offer-fails.json", lineSetup{
		harnessVersion: "2.1.354", offer: &keptBeforeUpdate, log: slog.New(slog.NewTextHandler(logged, nil)),
	})

	// Act
	m.lines.Line("claude").Use()

	// Assert
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(logged.String(), "couldn't refresh what a line offers") {
		if time.Now().After(deadline) {
			t.Fatalf("the coordinator logged %q, want the refresh's failure", logged.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	offered := m.lines.Line("claude").Info().Offered
	if offered == nil || string(offered.ACP) != string(keptBeforeUpdate.ACP) || offered.HarnessVersion != "2.1.353" {
		t.Errorf("the line offers %+v, want what it offered before", offered)
	}
}

// syncBuffer is a buffer that a log can write to while a test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
