package sessions

// News is something that happened in a session that a person may want to be told of.
type News struct {
	SessionID string
	Title     string
	// NeedsYou is whether the session waits on a permission request or a form. Otherwise its turn
	// ended.
	NeedsYou bool
	// What happened, in a word or two, as the apps name it.
	What string
	// Watched is whether a person was reading the session, as far as the runner can tell.
	Watched bool
}

// Waiting is whether the session waits on a person.
func (m *Coordinator) Waiting(id string) bool {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state == StateWaitingOnPerson
}

func (s *Session) needsPersonLocked() {
	s.tellLocked(true, "Needs you")
}

// turnEndedLocked tells how the last turn ended, unless someone cancelled it, the runner is
// stopping, or the next one has started.
func (s *Session) turnEndedLocked(failure map[string]any) {
	if s.inTurnLocked() || s.m.ctx.Err() != nil {
		return
	}
	what := "Finished"
	switch {
	case failure != nil && failure["code"] == codeLoginRequired:
		what = "Needs login"
	case failure != nil:
		what = "Failed"
	case s.stopReason == "cancelled":
		return
	case s.stopReason == "max_tokens":
		what = "Stopped at the token limit"
	case s.stopReason == "max_turn_requests":
		what = "Stopped at the turn limit"
	}
	s.tellLocked(false, what)
}

func (s *Session) tellLocked(needsYou bool, what string) {
	if s.m.Tell == nil {
		return
	}
	title, _ := s.summaryLocked(s.m.ctx)["title"].(string)
	s.m.Tell(News{SessionID: s.id, Title: title, NeedsYou: needsYou, What: what, Watched: s.entryLocked().watched})
}
