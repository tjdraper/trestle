package sessions

import (
	"context"
	"time"
)

// StopNewTurns refuses every prompt that would start a turn from now on, as the runner restarts,
// and returns how many turns are under way. A person's prompt still steers a turn under way, and
// the prompts already waiting behind one still run.
func (m *Coordinator) StopNewTurns() int {
	m.restarting.Store(true)
	return m.turnsUnderWay()
}

// AwaitTurns returns once no turn is under way and no prompt is waiting for one, or when ctx
// ends, with how many turns were still under way.
func (m *Coordinator) AwaitTurns(ctx context.Context, every time.Duration) int {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		running := m.turnsUnderWay()
		if running == 0 {
			return 0
		}
		select {
		case <-ctx.Done():
			return running
		case <-ticker.C:
		}
	}
}

// turnsUnderWay counts the sessions in a turn, or with prompts waiting for one.
func (m *Coordinator) turnsUnderWay() int {
	m.mu.Lock()
	all := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		all = append(all, s)
	}
	m.mu.Unlock()
	running := 0
	for _, s := range all {
		s.mu.Lock()
		if s.inLine && (s.state == StateRunning || s.state == StateWaitingOnPerson || len(s.queue) > 0) {
			running++
		}
		s.mu.Unlock()
	}
	return running
}
