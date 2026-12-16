package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/sessions"
)

// restartLimit is how long a restart waits for the turns under way, before cancelling them.
const restartLimit = 10 * time.Minute

// restarter returns what runner/restart calls: it stops new turns, and once the turns under way
// end, or restartLimit passes, stops the runner, which launchd or systemd then starts again from
// the binary now at its path (Protocol/spec.md §6).
func restarter(ctx context.Context, coordinator *sessions.Coordinator, log *slog.Logger, stop context.CancelFunc) func() int {
	var once sync.Once
	return func() int {
		running := coordinator.StopNewTurns()
		once.Do(func() {
			log.Info("restarting once the turns under way end", "turns", running)
			go func() {
				waited := time.Now()
				waitCtx, cancel := context.WithTimeout(ctx, restartLimit)
				defer cancel()
				cut := coordinator.AwaitTurns(waitCtx, time.Second)
				log.Info("restarting", "waited", time.Since(waited).Round(time.Second), "turnsCancelled", cut)
				stop()
			}()
		})
		return running
	}
}
