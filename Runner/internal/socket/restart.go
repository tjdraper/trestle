package socket

// runnerStatus is runner/status's answer (spec §6).
type runnerStatus struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Build   string `json:"build,omitempty"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	App     string `json:"app,omitempty"`
}

func (s *Server) status(c *conn, m request) {
	status := runnerStatus{Name: s.runner.Name, Version: s.runner.Version, Build: s.runner.Build, OS: s.runner.OS, Arch: s.runner.Arch}
	// Only the app on the runner's own computer compares it with its own copy.
	if c.address == "" {
		status.App = s.runner.App
	}
	c.reply(m.ID, map[string]any{"runner": status})
}

func (s *Server) restart(c *conn, m request) {
	if s.Restart == nil {
		c.fail(m.ID, -32601, "This runner can't restart.", nil)
		return
	}
	c.reply(m.ID, map[string]int{"turnsRunning": s.Restart()})
}
