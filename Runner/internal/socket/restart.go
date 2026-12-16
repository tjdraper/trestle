package socket

// runnerStatus is runner/status's answer (spec §6).
type runnerStatus struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Build   string `json:"build,omitempty"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	App     string `json:"app,omitempty"`
	// PairingFailures is left out when there were none in the last 24 hours.
	PairingFailures *pairingFailures `json:"pairingFailures,omitempty"`
}

func (s *Server) status(c *conn, m request) {
	c.reply(m.ID, map[string]any{"runner": s.statusFor(c)})
}

// statusFor is the runner as runner/status answers the connection.
func (s *Server) statusFor(c *conn) runnerStatus {
	status := runnerStatus{Name: s.runner.Name, Version: s.runner.Version, Build: s.runner.Build, OS: s.runner.OS, Arch: s.runner.Arch}
	// Only the app on the runner's own computer compares it with its own copy.
	if c.address == "" {
		status.App = s.runner.App
	}
	status.PairingFailures = s.failedPairings.recent()
	return status
}

// pairingFailed counts a failed pairing attempt, and tells the connected clients.
func (s *Server) pairingFailed() {
	s.failedPairings.add()
	s.log.Info("pairing attempt failed", "failedInLastDay", s.failedPairings.recent().Count)
	s.runnerNotices.changed(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		for c := range s.conns {
			if c.ready.Load() {
				c.notify("runner/changed", map[string]any{"runner": s.statusFor(c)})
			}
		}
	})
}

func (s *Server) restart(c *conn, m request) {
	if s.Restart == nil {
		c.fail(m.ID, -32601, "This runner can't restart.", nil)
		return
	}
	c.reply(m.ID, map[string]int{"turnsRunning": s.Restart()})
}
