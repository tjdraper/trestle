package sessions

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// OpenParams are session/open's parameters.
type OpenParams struct {
	SessionID string `json:"sessionId"`
	After     string `json:"after"`
	ReadOnly  bool   `json:"readOnly"`
	// Reading is false for a follower that keeps up with the session without a person looking
	// at it, such as a tab behind another.
	Reading *bool `json:"reading"`
	// Tail is how many bytes of the end of the session to send, or zero for all of it.
	Tail int `json:"tail"`
}

func (p OpenParams) reads() bool { return p.Reading == nil || *p.Reading }

// following is how f follows a session opened with p.
func (p OpenParams) following(f Follower) *following {
	fo := &following{reads: p.reads(), openedAt: time.Now()}
	if f.Pieces() && p.Tail > 0 {
		fo.tail = min(p.Tail, maxPiece)
	}
	return fo
}

// New starts a session in cwd and has f follow it.
func (m *Coordinator) New(ctx context.Context, f Follower, lineID, cwd string, answer Answer) {
	l := m.lines.Line(lineID)
	if l == nil {
		answer(nil, notFound("line"))
		return
	}
	if !filepath.IsAbs(cwd) {
		answer(nil, invalid("cwd must be an absolute path."))
		return
	}
	if info, err := os.Stat(cwd); err != nil || !info.IsDir() {
		answer(nil, invalid("cwd must be a folder that exists."))
		return
	}
	if e := m.ready(ctx, l); e != nil {
		answer(nil, e)
		return
	}
	var res map[string]json.RawMessage
	if err := l.Call(ctx, "session/new", withSessionMeta(l, map[string]any{"cwd": cwd, "mcpServers": []any{}}), &res); err != nil {
		answer(nil, fromLine(lineID, err))
		return
	}
	var harnessID string
	if json.Unmarshal(res["sessionId"], &harnessID) != nil || harnessID == "" {
		answer(nil, errInternal)
		return
	}
	m.offerACP(l, res, true)
	if _, err := m.store.ProjectFor(ctx, cwd); err != nil {
		m.log.Warn("couldn't add a session's project", "error", err)
	}
	s := m.sessionOf(l, harnessID)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cwd, s.updatedAt = cwd, now()
	s.inLine, s.state = true, StateIdle
	s.stream = newStream()
	s.setACPLocked(res)
	s.keepOptionsLocked()
	s.publishLocked(f, OpenParams{}.following(f), func(opened map[string]any) { answer(opened, nil) }, "")
	m.changed(s.id)
	m.log.Info("session started", "lineId", lineID)
}

// Open has f follow a session, loading it in its line, or reading it outside the line when it's
// read only or a terminal has it.
func (m *Coordinator) Open(ctx context.Context, f Follower, p OpenParams, answer Answer) {
	s, e := m.anySession(ctx, p.SessionID)
	if e != nil {
		answer(nil, e)
		return
	}
	s.op.Lock()
	defer s.op.Unlock()

	s.mu.Lock()
	imported, followed := s.imported != nil, len(s.followers) > 0
	// Polling goes on for a moment after the last follower left, when what it read was freed.
	inLine, attached, held := s.inLine, s.inLine || s.polling && len(s.followers) > 0, s.held
	before := s.followers[f]
	delete(s.followers, f)
	s.mu.Unlock()

	fresh := false
	switch {
	case imported && followed:
	case imported:
		e, fresh = m.loadImported(ctx, s), true
	case inLine, attached && (p.ReadOnly || held):
	case p.ReadOnly:
		e, fresh = m.startReading(ctx, s, false), true
	default:
		e, fresh = m.load(ctx, s), true
		if e == errHeld {
			if attached {
				e, fresh = nil, false
				s.mu.Lock()
				s.setStateLocked(StateHeldByTerminal, nil)
				s.mu.Unlock()
			} else {
				e = m.startReading(ctx, s, true)
			}
		}
	}

	if e == nil && !imported {
		m.showKeptOptions(ctx, s)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if e != nil {
		if before != nil {
			before.reads = p.reads()
			s.followers[f] = before
		}
		answer(nil, e)
		return
	}
	// A reconnect opens with after, and leaves a mark as unread for someone to open it again.
	if f.Interactive() && p.reads() && p.After == "" {
		read := true
		if err := m.store.Organize(ctx, s.id, store.Organizing{Read: &read, At: time.Now()}); err != nil {
			m.log.Warn("couldn't record a session as read", "error", err)
		}
		m.changed(s.id)
	}
	fo := p.following(f)
	missed, resumes := s.missedLocked(fo, p.After)
	if before != nil && p.After != "" && resumes {
		// What the connection was sent since after is still on its way to it.
		if unsent, ok := s.missedLocked(fo, before.position); ok {
			missed = unsent
		}
	}
	switch {
	case fresh:
		s.publishLocked(f, fo, func(opened map[string]any) { answer(opened, nil) }, "takenOver")
	case resumes:
		answer(map[string]any{"session": s.summaryLocked(ctx), "replay": "resumed", "acp": s.acpLocked()}, nil)
		s.sendLocked(f, fo, missed)
		s.followers[f] = fo
		s.scheduleIdleLocked()
	default:
		start, opened := s.openedLocked(f, fo)
		opened["replay"] = "full"
		answer(opened, nil)
		s.sendLocked(f, fo, s.stream.events[start:])
		s.followers[f] = fo
		s.scheduleIdleLocked()
	}
	s.startPollingLocked()
}

// load opens the session in its line, which sends it from the start into a new stream, and sets
// back the options it had when the runner last closed it. The caller holds s.op, and publishes
// the stream once it's loaded.
func (m *Coordinator) load(ctx context.Context, s *Session) *Error {
	s.mu.Lock()
	s.restoring = true
	s.mu.Unlock()
	e := m.loadInLine(ctx, s)
	complete := e == nil && m.restoreKeptOptions(ctx, s)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.restoring = false
	if complete && s.inLine {
		s.keepOptionsLocked()
	}
	return e
}

func (m *Coordinator) loadInLine(ctx context.Context, s *Session) *Error {
	if e := m.ready(ctx, s.line); e != nil {
		return e
	}
	s.mu.Lock()
	cwd := s.cwd
	s.mu.Unlock()
	if cwd == "" {
		r, found, e := m.indexRow(ctx, s.line, s.harnessID)
		if e != nil {
			return e
		}
		if !found {
			return notFound("session")
		}
		s.mu.Lock()
		s.learnRowLocked(r)
		cwd = s.cwd
		s.mu.Unlock()
	}

	s.mu.Lock()
	old := s.stream
	s.loading, s.stream = true, newStream()
	s.mu.Unlock()
	var res map[string]json.RawMessage
	err := s.line.Call(ctx, "session/load", withSessionMeta(s.line, map[string]any{"sessionId": s.harnessID, "cwd": cwd, "mcpServers": []any{}}), &res)
	if err == nil {
		m.offerACP(s.line, res, false)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.loading = false
	if err != nil {
		s.stream = old
		if reasonOf(err) == "thread_active_writer" {
			s.held = true
			return errHeld
		}
		return fromLine(s.line.ID(), err)
	}
	s.inLine, s.held, s.canTakeOver, s.reload = true, false, false, false
	s.cursor = ""
	s.state, s.stopReason, s.failure = StateIdle, "", nil
	s.setACPLocked(res)
	m.changed(s.id)
	return nil
}

// startReading reads a session from the start without opening it in its line, for following it
// read only or while a terminal has it. held is whether the line already refused it as held.
func (m *Coordinator) startReading(ctx context.Context, s *Session, held bool) *Error {
	if e := m.ready(ctx, s.line); e != nil {
		return e
	}
	if caps, _, _ := s.line.Capabilities(); !caps.Read {
		return invalid("This line can't read a session without opening it.")
	}
	r, found, e := m.indexRow(ctx, s.line, s.harnessID)
	if e != nil {
		return e
	}
	if !found {
		return notFound("session")
	}
	busy := r.busy()
	s.mu.Lock()
	s.learnRowLocked(r)
	s.held = held || busy
	s.canTakeOver = s.held && !busy
	s.mu.Unlock()
	if err := m.read(ctx, s, true); err != nil {
		return fromLine(s.line.ID(), err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = StateClosed
	if s.held {
		s.state = StateHeldByTerminal
	}
	return nil
}

// read reads what the session gained since the last read, or all of it from the start into a new
// stream, through the Claude adapter's _session/read.
func (m *Coordinator) read(ctx context.Context, s *Session, fromStart bool) error {
	s.mu.Lock()
	fromStart = fromStart || s.cursor == ""
	replayFrom := map[string]any{"type": "start"}
	if !fromStart {
		replayFrom = map[string]any{"type": "cursor", "cursorId": s.cursor}
	}
	old := s.stream
	if fromStart {
		s.loading, s.stream = true, newStream()
	}
	s.mu.Unlock()

	var res struct {
		CursorID string `json:"cursorId"`
	}
	err := s.line.Call(ctx, "_session/read", map[string]any{"sessionId": s.harnessID, "replayFrom": replayFrom}, &res)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.loading = false
	if err != nil {
		if fromStart {
			s.stream = old
		}
		return err
	}
	s.cursor = res.CursorID
	return nil
}

func (s *Session) startPollingLocked() {
	if s.imported != nil || s.polling || s.inLine || len(s.followers) == 0 {
		return
	}
	s.polling = true
	s.m.wg.Go(func() { s.m.poll(s) })
}

// poll reads a session followed outside its line again every little while, for what a terminal
// added and whether its turn has ended, until nobody follows it or the runner opens it.
func (m *Coordinator) poll(s *Session) {
	t := time.NewTicker(m.pollEvery)
	defer t.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-t.C:
		}
		s.op.Lock()
		s.mu.Lock()
		if s.inLine || len(s.followers) == 0 {
			s.polling = false
			s.mu.Unlock()
			s.op.Unlock()
			return
		}
		s.mu.Unlock()
		ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
		m.pollOnce(ctx, s)
		cancel()
		s.op.Unlock()
	}
}

// pollOnce learns from the line's session index whether a terminal is in a turn, and reads what
// it added. While a terminal has a session between turns, the index reports it idle, the same as
// one nobody has, so canTakeOver turns true at the end of a turn.
func (m *Coordinator) pollOnce(ctx context.Context, s *Session) {
	r, found, e := m.indexRow(ctx, s.line, s.harnessID)
	if e != nil || !found {
		return
	}
	busy := r.busy()
	s.mu.Lock()
	indexChanged := r.UpdatedAt != s.indexUpdated
	s.learnRowLocked(r)
	switch {
	case !s.held && busy:
		s.held, s.canTakeOver = true, false
		s.setStateLocked(StateHeldByTerminal, nil)
	case s.held && s.canTakeOver == busy:
		s.canTakeOver = !busy
		s.setStateLocked(StateHeldByTerminal, nil)
	}
	hasCursor := s.cursor != ""
	s.mu.Unlock()

	if hasCursor {
		if err := m.read(ctx, s, false); reasonOf(err) != "invalid_cursor" {
			return
		}
	} else if !indexChanged {
		return
	}
	// The transcript changed under what was read, such as by a compaction, or the adapter gives
	// no cursor for it, so it's read again from the start.
	if m.read(ctx, s, true) == nil {
		s.mu.Lock()
		s.publishLocked(nil, nil, nil, "rewritten")
		s.mu.Unlock()
	}
}

// TakeOver opens a session a terminal had, once its turn has ended, and sends it again to every
// follower.
func (m *Coordinator) TakeOver(ctx context.Context, id string, answer Answer) {
	s, e := m.session(id)
	if e != nil {
		answer(nil, e)
		return
	}
	s.op.Lock()
	defer s.op.Unlock()
	s.mu.Lock()
	held, can := s.held, s.canTakeOver
	s.mu.Unlock()
	switch {
	case !held:
		answer(nil, invalid("Only a session a terminal has open can be taken over."))
		return
	case !can:
		answer(nil, errHeld)
		return
	}
	e = m.load(ctx, s)
	s.mu.Lock()
	defer s.mu.Unlock()
	if e == errHeld {
		s.canTakeOver = false
		answer(nil, e)
		s.setStateLocked(StateHeldByTerminal, nil)
		return
	}
	if e != nil {
		answer(nil, e)
		return
	}
	answer(struct{}{}, nil)
	s.publishLocked(nil, nil, nil, "takenOver")
	s.setStateLocked(StateIdle, nil)
	m.log.Info("took over a session from a terminal", "lineId", s.line.ID())
}

// Unfollow stops f following a session.
func (m *Coordinator) Unfollow(f Follower, id string) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s != nil {
		s.unfollow(f)
	}
}

// SetReading changes whether f reads a session it follows. Starting to read it reads it as opening
// it does, clearing a mark as unread, and stopping reads it up to now, as unfollowing does.
func (m *Coordinator) SetReading(ctx context.Context, f Follower, id string, reading bool, answer Answer) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil {
		answer(nil, invalid("The connection doesn't follow this session."))
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	fo := s.followers[f]
	if fo == nil {
		answer(nil, invalid("The connection doesn't follow this session."))
		return
	}
	was := fo.reads
	fo.reads = reading
	if was != reading && f.Interactive() {
		if reading {
			read := true
			if err := m.store.Organize(ctx, s.id, store.Organizing{Read: &read, At: time.Now()}); err != nil {
				m.log.Warn("couldn't record a session as read", "error", err)
			}
		} else if !s.entryLocked().watched {
			if err := m.store.ReadSession(ctx, s.id, time.Now()); err != nil {
				m.log.Warn("couldn't record a session as read", "error", err)
			}
		}
		m.changed(s.id)
	}
	answer(struct{}{}, nil)
}

// IsReading is whether a person looks at the session at f.
func (m *Coordinator) IsReading(f Follower, id string) bool {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	fo := s.followers[f]
	return fo != nil && fo.reads
}

// Disconnected stops f following anything, once its connection has closed.
func (m *Coordinator) Disconnected(f Follower) {
	m.mu.Lock()
	all := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		all = append(all, s)
	}
	if sub := m.subscribers[f]; sub != nil {
		sub.stop()
		delete(m.subscribers, f)
	}
	m.mu.Unlock()
	for _, s := range all {
		s.unfollow(f)
	}
}

// withSessionMeta adds what the line's manifest gives every session it starts or loads, such as
// the plugin carrying Trestle's skill.
func withSessionMeta(l *lines.Line, params map[string]any) map[string]any {
	if meta := l.Manifest().SessionMeta(); meta != nil {
		params["_meta"] = meta
	}
	return params
}
