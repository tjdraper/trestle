package sessions

// News is something that happened in a session that a person may want to be told of, or a form
// outside any session, which has LineID and FormID in place of SessionID.
type News struct {
	SessionID string
	LineID    string
	FormID    string
	// Title is the session's, or the name of the line that asked the form.
	Title string
	// NeedsYou is whether the session waits on a permission request or a form. Otherwise its turn
	// ended.
	NeedsYou bool
	// What happened, in a word or two, as the apps name it.
	What string
	// Watched is whether a person was reading the session, as far as the runner can tell.
	Watched bool
}

// Subject is what the news is about, the session or the form, unique across both.
func (n News) Subject() string {
	if n.FormID != "" {
		return "form:" + n.FormID
	}
	return n.SessionID
}

// Waiting is whether what the news is about still waits on a person.
func (m *Coordinator) Waiting(n News) bool {
	m.mu.Lock()
	if n.FormID != "" {
		defer m.mu.Unlock()
		r := m.requests[n.FormID]
		return r != nil && !r.resolved
	}
	s := m.sessions[n.SessionID]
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
