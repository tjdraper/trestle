package sessions

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/tjdraper/trestle/Runner/internal/lines"
)

var (
	// ErrOpen is returned for a session the runner has open in its line, which the Claude
	// adapter refuses to read on the same connection.
	ErrOpen = errors.New("sessions: the session is open in its line")
	// ErrInvalidCursor is returned when the line can't read on from a cursor, such as after a
	// compaction rewrote what it had read, so the session has to be read from the start.
	ErrInvalidCursor = errors.New("sessions: the line can't read on from the cursor")
)

// Stored is a session of a line that reads sessions without opening them.
type Stored struct {
	SessionID string
	UpdatedAt string
	// Open is whether the runner has it open in its line.
	Open bool
}

// StoredSessions lists the imported sessions, and those of every line that can read a session without opening it,
// starting the lines that aren't running, and returns the IDs of the lines it listed.
func (m *Coordinator) StoredSessions(ctx context.Context) ([]Stored, []string) {
	var stored []Stored
	var listed []string
	for _, l := range m.lines.Lines() {
		if m.ready(ctx, l) != nil {
			continue
		}
		if caps, _, _ := l.Capabilities(); !caps.Read {
			continue
		}
		rows, e := m.lineRows(ctx, l)
		if e != nil {
			m.log.Warn("couldn't list a line's sessions to index them", "lineId", l.ID(), "code", e.Code)
			continue
		}
		listed = append(listed, l.ID())
		open := m.openIn(l)
		for _, r := range rows {
			id := l.ID() + ":" + r.SessionID
			stored = append(stored, Stored{SessionID: id, UpdatedAt: r.UpdatedAt, Open: open[id]})
			delete(open, id)
		}
		// A session started here shows in the line's list only once its transcript has a message.
		for id := range open {
			stored = append(stored, Stored{SessionID: id, Open: true})
		}
	}
	imported, err := m.store.ImportedSessions(ctx)
	if err != nil {
		m.log.Warn("couldn't list the imported sessions to index them", "error", err)
		return stored, listed
	}
	for _, i := range imported {
		if !i.Deleted {
			// The revision changes whenever the content does, which updatedAt may not.
			stored = append(stored, Stored{SessionID: i.SessionID, UpdatedAt: i.Revision})
		}
	}
	return stored, listed
}

// openIn returns the IDs of the sessions the runner has open in the line.
func (m *Coordinator) openIn(l *lines.Line) map[string]bool {
	m.mu.Lock()
	var ofLine []*Session
	for _, s := range m.sessions {
		if s.line == l {
			ofLine = append(ofLine, s)
		}
	}
	m.mu.Unlock()
	open := map[string]bool{}
	for _, s := range ofLine {
		s.mu.Lock()
		if s.inLine {
			open[s.id] = true
		}
		s.mu.Unlock()
	}
	return open
}

// ReadStored reads a session the runner doesn't have open in its line, from cursor, or from the
// start when cursor is "", handing each update about it to sink, and returns the cursor to read
// on from next time, which is "" when the line gave none.
func (m *Coordinator) ReadStored(ctx context.Context, id, cursor string, sink func(kind string, update json.RawMessage)) (string, error) {
	s, e := m.anySession(ctx, id)
	if e != nil {
		return "", e
	}
	if s.line == nil {
		return "", m.store.ImportedUpdates(ctx, id, func(update json.RawMessage) { sink(kindOf(update), update) })
	}
	s.op.Lock()
	defer s.op.Unlock()
	s.mu.Lock()
	if s.inLine {
		s.mu.Unlock()
		return "", ErrOpen
	}
	s.sink = sink
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.sink = nil
		s.mu.Unlock()
	}()

	params := map[string]any{"sessionId": s.harnessID, "replayFrom": map[string]any{"type": "start"}}
	if cursor != "" {
		params["replayFrom"] = map[string]any{"type": "cursor", "cursorId": cursor}
	}
	if _, support, _ := s.line.Capabilities(); support.ReadStatusOnly {
		// The index holds no subagent's messages, so their transcripts needn't be read.
		params["filters"] = map[string]any{"subagents": "status"}
	}
	var res struct {
		CursorID string `json:"cursorId"`
	}
	err := s.line.Call(ctx, "_session/read", params, &res)
	switch reasonOf(err) {
	case "invalid_cursor":
		return "", ErrInvalidCursor
	case "session_already_open":
		return "", ErrOpen
	}
	if err != nil {
		return "", fromLine(s.line.ID(), err)
	}
	return res.CursorID, nil
}

// HeldUpdates returns the ACP updates the runner holds for a session it has open in its line,
// from the start of the session, and whether it holds them all.
func (m *Coordinator) HeldUpdates(id string) ([]json.RawMessage, bool) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.inLine || s.stream.dropped {
		return nil, false
	}
	var updates []json.RawMessage
	for _, e := range s.stream.events {
		if e.method != "session/event" {
			continue
		}
		var p struct {
			Update   json.RawMessage `json:"update"`
			Subagent string          `json:"subagent"`
		}
		if json.Unmarshal(e.params, &p) == nil && p.Subagent == "" {
			updates = append(updates, p.Update)
		}
	}
	return updates, true
}
