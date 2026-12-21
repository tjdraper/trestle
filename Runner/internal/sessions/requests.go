package sessions

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/acp"
	"github.com/tjdraper/trestle/Runner/internal/lines"
)

// request is a permission request or form a line is waiting on a person to answer. The first
// answer wins (§6 of the plan).
type request struct {
	id   string
	form bool
	// s is the session that asked, or nil for a form outside any session, which every
	// interactive connection gets.
	s             *Session
	lineID        string
	subagent      string
	options       []string
	elicitationID string
	reply         chan json.RawMessage
	// asked is what form/requested carried, kept for a form outside any session, so a connection
	// that signs in later can list it.
	asked   map[string]any
	askedAt time.Time

	resolved   bool
	answeredBy any
}

// keepResolved is how long a resolved request is remembered, so a late answer learns who
// answered first instead of that there's no such request.
const keepResolved = 10 * time.Minute

func (m *Coordinator) permissionRequested(l *lines.Line, params json.RawMessage) (any, *acp.Error) {
	var p struct {
		SessionID string `json:"sessionId"`
		Options   []struct {
			OptionID string `json:"optionId"`
		} `json:"options"`
	}
	if json.Unmarshal(params, &p) != nil {
		return nil, &acp.Error{Code: -32602, Message: "Invalid params"}
	}
	s, subagent := m.existing(l, p.SessionID)
	if s == nil {
		return map[string]any{"outcome": map[string]string{"outcome": "cancelled"}}, nil
	}
	r := &request{id: "pr_" + randomID(), s: s, lineID: l.ID(), subagent: subagent, reply: make(chan json.RawMessage, 1)}
	for _, o := range p.Options {
		r.options = append(r.options, o.OptionID)
	}
	outcome := m.ask(r, "permission/requested", "permissionId", withoutSessionID(params), "")
	return map[string]any{"outcome": outcome}, nil
}

func (m *Coordinator) formRequested(l *lines.Line, params json.RawMessage) (any, *acp.Error) {
	var p struct {
		SessionID     string `json:"sessionId"`
		ElicitationID string `json:"elicitationId"`
	}
	if json.Unmarshal(params, &p) != nil {
		return nil, &acp.Error{Code: -32602, Message: "Invalid params"}
	}
	r := &request{id: "fm_" + randomID(), form: true, lineID: l.ID(), elicitationID: p.ElicitationID, reply: make(chan json.RawMessage, 1)}
	if p.SessionID != "" {
		r.s, r.subagent = m.existing(l, p.SessionID)
		if r.s == nil {
			return map[string]string{"action": "cancel"}, nil
		}
	}
	return m.ask(r, "form/requested", "formId", withoutSessionID(params), l.Manifest().Name), nil
}

func withoutSessionID(params json.RawMessage) map[string]json.RawMessage {
	var p map[string]json.RawMessage
	_ = json.Unmarshal(params, &p)
	delete(p, "sessionId")
	return p
}

// ask sends the request to whoever should answer it, and waits for the first answer, or for the
// request to be cancelled. lineName names the line that asked a form outside any session.
func (m *Coordinator) ask(r *request, method, idField string, body map[string]json.RawMessage, lineName string) json.RawMessage {
	params := map[string]any{idField: r.id, "request": body}
	if r.s == nil {
		params["lineId"] = r.lineID
		r.asked, r.askedAt = params, time.Now()
	}
	m.mu.Lock()
	m.requests[r.id] = r
	m.mu.Unlock()

	if r.subagent != "" {
		params["subagent"] = r.subagent
	}
	if s := r.s; s != nil {
		s.mu.Lock()
		s.pending[r.id] = r
		s.emitLocked(method, params)
		if s.state == StateRunning {
			s.setStateLocked(StateWaitingOnPerson, nil)
			s.needsPersonLocked()
		}
		s.mu.Unlock()
	} else {
		for _, f := range m.interactive() {
			f.Notify(method, params)
		}
		if m.Tell != nil {
			// It goes to every app that's open, so as with a session someone is reading, it's
			// pushed only if it waits on past the delay.
			m.Tell(News{LineID: r.lineID, FormID: r.id, Title: lineName, NeedsYou: true, What: "Needs you", Watched: true})
		}
	}

	select {
	case v := <-r.reply:
		return v
	case <-m.ctx.Done():
		return cancelledValue(r)
	}
}

func cancelledValue(r *request) json.RawMessage {
	if r.form {
		return json.RawMessage(`{"action":"cancel"}`)
	}
	return json.RawMessage(`{"outcome":"cancelled"}`)
}

// interactive returns every connection where a person can answer.
func (m *Coordinator) interactive() []Follower {
	if m.Everyone == nil {
		return nil
	}
	var fs []Follower
	for _, f := range m.Everyone() {
		if f.Interactive() {
			fs = append(fs, f)
		}
	}
	return fs
}

// LineForms answers lineForms/list with the forms outside any session still waiting on a person,
// oldest first. Only a connection where a person can answer gets them, as with form/requested.
func (m *Coordinator) LineForms(f Follower) []map[string]any {
	forms := []map[string]any{}
	if !f.Interactive() {
		return forms
	}
	m.mu.Lock()
	var waiting []*request
	for _, r := range m.requests {
		if r.form && r.s == nil && !r.resolved {
			waiting = append(waiting, r)
		}
	}
	m.mu.Unlock()
	slices.SortFunc(waiting, func(a, b *request) int { return a.askedAt.Compare(b.askedAt) })
	for _, r := range waiting {
		forms = append(forms, r.asked)
	}
	return forms
}

// AnswerParams are permission/answer's and form/answer's parameters.
type AnswerParams struct {
	PermissionID string          `json:"permissionId"`
	FormID       string          `json:"formId"`
	Outcome      json.RawMessage `json:"outcome"`
	Response     json.RawMessage `json:"response"`
	ByPerson     bool            `json:"byPerson"`
}

// AnswerRequest answers a permission request or form, when nobody has yet. It always needs a
// person.
func (m *Coordinator) AnswerRequest(_ context.Context, f Follower, p AnswerParams, form bool, answer Answer) {
	if !byPerson(f, p.ByPerson) {
		answer(nil, errNeedsPerson)
		return
	}
	id, value, kind := p.PermissionID, p.Outcome, "permission request"
	if form {
		id, value, kind = p.FormID, p.Response, "form"
	}
	if id == "" || len(value) == 0 {
		answer(nil, invalid("The answer is missing."))
		return
	}
	m.mu.Lock()
	r := m.requests[id]
	m.mu.Unlock()
	if r == nil || r.form != form {
		answer(nil, notFound(kind))
		return
	}
	if !form {
		var outcome struct {
			Outcome  string `json:"outcome"`
			OptionID string `json:"optionId"`
		}
		if json.Unmarshal(value, &outcome) != nil || outcome.Outcome == "selected" && !slices.Contains(r.options, outcome.OptionID) {
			answer(nil, invalid("The request didn't offer that option."))
			return
		}
	}

	by := map[string]string{"name": f.Name()}
	if s := r.s; s != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.resolved {
			answer(nil, alreadyAnswered(r))
			return
		}
		answer(struct{}{}, nil)
		s.resolveLocked(r, value, by)
		if len(s.pending) == 0 && s.state == StateWaitingOnPerson {
			s.setStateLocked(StateRunning, nil)
		}
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.resolved {
		answer(nil, alreadyAnswered(r))
		return
	}
	answer(struct{}{}, nil)
	m.resolveOutsideLocked(r, value, by, false)
}

func alreadyAnswered(r *request) *Error {
	return &Error{Code: codeAlreadyAnswered, Message: "Another device answered first.", Data: map[string]any{"answeredBy": r.answeredBy}}
}

// resolveLocked answers the line, and tells every follower how the request was answered.
// answeredBy is nil when it was cancelled.
func (s *Session) resolveLocked(r *request, value json.RawMessage, answeredBy any) {
	r.resolved, r.answeredBy = true, answeredBy
	delete(s.pending, r.id)
	r.reply <- value
	params := map[string]any{"answeredBy": answeredBy}
	if r.form {
		params["formId"], params["response"] = r.id, value
		s.emitLocked("form/resolved", params)
	} else {
		params["permissionId"], params["outcome"] = r.id, value
		s.emitLocked("permission/resolved", params)
	}
	s.m.forgetLater(r)
}

// resolveAllLocked cancels every request the session is waiting on, when its turn ends.
func (s *Session) resolveAllLocked() {
	for _, r := range s.pending {
		s.resolveLocked(r, cancelledValue(r), nil)
	}
}

func (m *Coordinator) resolveOutsideLocked(r *request, value json.RawMessage, answeredBy any, completed bool) {
	if !r.resolved {
		r.resolved, r.answeredBy = true, answeredBy
		r.reply <- value
	}
	params := map[string]any{"formId": r.id, "lineId": r.lineID, "answeredBy": r.answeredBy}
	if completed {
		params["completed"] = true
	} else {
		params["response"] = value
	}
	for _, f := range m.interactive() {
		f.Notify("form/resolved", params)
	}
	m.forgetLater(r)
}

// elicitationCompleted handles ACP's elicitation/complete for a URL form, once the person has
// finished in the browser.
func (m *Coordinator) elicitationCompleted(l *lines.Line, params json.RawMessage) {
	var p struct {
		ElicitationID string `json:"elicitationId"`
	}
	if json.Unmarshal(params, &p) != nil || p.ElicitationID == "" {
		return
	}
	m.mu.Lock()
	var found *request
	for _, r := range m.requests {
		if r.form && r.lineID == l.ID() && r.elicitationID == p.ElicitationID {
			found = r
		}
	}
	if found == nil || found.s != nil {
		m.mu.Unlock()
		if found != nil {
			found.s.mu.Lock()
			found.s.emitLocked("form/resolved", map[string]any{"formId": found.id, "completed": true, "answeredBy": found.answeredBy})
			found.s.mu.Unlock()
		}
		return
	}
	defer m.mu.Unlock()
	m.resolveOutsideLocked(found, json.RawMessage(`{"action":"accept"}`), found.answeredBy, true)
}

func (m *Coordinator) forgetLater(r *request) {
	time.AfterFunc(keepResolved, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.requests, r.id)
	})
}
