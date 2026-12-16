package socket

import (
	"testing"
	"time"
)

func TestFailedPairingsAreCountedAndTheClientsToldAtMostOncePerInterval(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	clock := &testClock{t: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)}
	f.server.failedPairings.now = clock.now
	f.server.runnerNotices.interval = 300 * time.Millisecond
	c := dial(t, f.path)
	send(t, c, helloInteractive)
	receive(t, c)

	// Act
	f.pairWith(t, "pt_wrong")
	first := receive(t, c)
	f.pairWith(t, "pt_wrong_again")
	f.pairWith(t, "pt_wrong_once_more")
	started := time.Now()
	second := receive(t, c)
	waited := time.Since(started)

	// Assert
	wantFirst := map[string]any{"jsonrpc": "2.0", "method": "runner/changed", "params": map[string]any{
		"runner": map[string]any{
			"name": "Ivy", "version": "0.1.0", "os": "macOS", "arch": "arm64",
			"pairingFailures": map[string]any{"count": 1.0, "latest": "2026-12-16T10:00:00Z"},
		},
	}}
	assertJSON(t, "first runner/changed", first, wantFirst)
	params, _ := second["params"].(map[string]any)
	runner, _ := params["runner"].(map[string]any)
	failures, _ := runner["pairingFailures"].(map[string]any)
	if second["method"] != "runner/changed" || failures["count"] != 3.0 {
		t.Errorf("second notification %v, want runner/changed with 3 failures", second)
	}
	if waited < 100*time.Millisecond {
		t.Errorf("the second runner/changed came after %v, want it held until the interval was over", waited)
	}
}

func TestFailedPairingsOlderThanADayAreForgotten(t *testing.T) {
	// Arrange
	clock := &testClock{t: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)}
	failed := newFailedPairings(clock.now)
	failed.add()
	clock.advance(23 * time.Hour)
	failed.add()

	// Act
	both := failed.recent()
	clock.advance(2 * time.Hour)
	onlyLater := failed.recent()
	clock.advance(23 * time.Hour)
	none := failed.recent()

	// Assert
	if both == nil || both.Count != 2 {
		t.Errorf("after two failures, got %+v, want 2", both)
	}
	if onlyLater == nil || onlyLater.Count != 1 || onlyLater.Latest != "2026-12-17T09:00:00Z" {
		t.Errorf("a day after the first, got %+v, want 1 failure at 2026-12-17T09:00:00Z", onlyLater)
	}
	if none != nil {
		t.Errorf("a day after the last, got %+v, want none", none)
	}
}

func TestRunnerStatusLeavesOutPairingFailuresWhenThereWereNone(t *testing.T) {
	// Arrange
	f := startNetwork(t, false)
	c := dial(t, f.path)
	send(t, c, helloInteractive)
	receive(t, c)

	// Act
	send(t, c, `{"jsonrpc":"2.0","id":2,"method":"runner/status","params":{}}`)
	answer := receive(t, c)

	// Assert
	runner, _ := answer["result"].(map[string]any)["runner"].(map[string]any)
	if _, has := runner["pairingFailures"]; has {
		t.Errorf("runner/status %v, want no pairingFailures", runner)
	}
}
