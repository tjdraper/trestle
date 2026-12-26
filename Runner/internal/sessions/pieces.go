package sessions

import (
	"encoding/json"
	"slices"
)

// maxPiece bounds what's sent of a session at once (spec §9, In pieces). A piece goes over it only
// to hold the whole of a message.
const maxPiece = 1 << 20

// event is one notification in a session's stream.
type event struct {
	position string
	method   string
	params   json.RawMessage
	// light is params with the images left out, or nil when there are none.
	light json.RawMessage
	// kind is the ACP update's, or empty.
	kind string
	// message names the message the event is part of, and messageID is the harness's ID for it.
	message, messageID string
	// request is the permission request or form the event asks a person for.
	request string
}

// messageKinds are the updates that build one message out of several.
var messageKinds = []string{
	"user_message_chunk", "agent_message_chunk", "agent_thought_chunk", "session_message", "session_message_chunk",
}

// standingKinds are the updates whose latest one a client's own interface shows.
var standingKinds = []string{"available_commands_update", "usage_update", "prompt_suggestions_update"}

func newEvent(position, method string, body json.RawMessage, params map[string]any) event {
	e := event{position: position, method: method, params: body}
	switch method {
	case "permission/requested":
		e.request, _ = params["permissionId"].(string)
	case "form/requested":
		e.request, _ = params["formId"].(string)
	case "session/event":
		var p struct {
			Subagent string `json:"subagent"`
			Update   struct {
				SessionUpdate string `json:"sessionUpdate"`
				MessageID     string `json:"messageId"`
			} `json:"update"`
		}
		if json.Unmarshal(body, &p) != nil {
			return e
		}
		e.kind = p.Update.SessionUpdate
		if slices.Contains(messageKinds, e.kind) {
			e.messageID = p.Update.MessageID
			e.message = e.kind + ":" + p.Subagent + ":" + e.messageID
		}
		e.light = withoutImages(position, body)
	}
	return e
}

// paramsFor is the event as f gets it.
func (e event) paramsFor(f Follower) json.RawMessage {
	if e.light != nil && f.Pieces() {
		return e.light
	}
	return e.params
}

func (e event) lightSize() int {
	if e.light != nil {
		return len(e.light)
	}
	return len(e.params)
}

// index returns where position is in the stream, or -1.
func (st *stream) index(position string) int {
	return slices.IndexFunc(st.events, func(e event) bool { return e.position == position })
}

// startOfPiece returns where a piece of about limit bytes that ends before end starts, no earlier
// than first. It holds at least one event, when there is one, and the whole of every message in it.
func (st *stream) startOfPiece(first, end, limit int) int {
	start, size := end, 0
	for start > first {
		size += st.events[start-1].lightSize()
		if size > limit && start < end {
			break
		}
		start--
	}
	messages := map[string]bool{}
	for _, e := range st.events[start:end] {
		if e.message != "" {
			messages[e.message] = true
		}
	}
	for i := start - 1; i >= first; i-- {
		if !messages[st.events[i].message] {
			continue
		}
		for _, e := range st.events[i:start] {
			if e.message != "" {
				messages[e.message] = true
			}
		}
		start = i
	}
	return start
}

// endOfPiece returns where a piece of about limit bytes that starts at start ends, no later than
// last, holding the whole of every message in it.
func (st *stream) endOfPiece(start, last, limit int) int {
	end, size := start, 0
	for end < last {
		size += st.events[end].lightSize()
		if size > limit && end > start {
			break
		}
		end++
	}
	messages := map[string]bool{}
	for _, e := range st.events[start:end] {
		if e.message != "" {
			messages[e.message] = true
		}
	}
	for i := end; i < last; i++ {
		if !messages[st.events[i].message] {
			continue
		}
		for _, e := range st.events[end : i+1] {
			if e.message != "" {
				messages[e.message] = true
			}
		}
		end = i + 1
	}
	return end
}

// earlier is the position a client asks for the events before start from, or nil when it has
// everything from first on.
func (st *stream) earlier(start, first int) any {
	if start <= first || start >= len(st.events) {
		return nil
	}
	return st.events[start].position
}

type notification struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

func notificationsFor(f Follower, events []event) ([]notification, int) {
	out, bytes := make([]notification, 0, len(events)), 0
	for _, e := range events {
		params := e.paramsFor(f)
		out = append(out, notification{Method: e.method, Params: params})
		bytes += len(params)
	}
	return out, bytes
}

// standingLocked returns what came before start and still holds: the latest of what a client shows
// outside the transcript, and the requests that wait on a person.
func (s *Session) standingLocked(f Follower, start int) []notification {
	latest := map[string]int{}
	for i, e := range s.stream.events {
		// A subagent's say nothing about the session itself.
		if slices.Contains(standingKinds, e.kind) && !e.isSubagents() {
			latest[e.kind] = i
		}
	}
	var events []event
	for i, e := range s.stream.events[:start] {
		_, waiting := s.pending[e.request]
		if at, ok := latest[e.kind]; ok && at == i || e.request != "" && waiting {
			events = append(events, e)
		}
	}
	standing, _ := notificationsFor(f, events)
	return standing
}

func (e event) isSubagents() bool {
	var p struct {
		Subagent string `json:"subagent"`
	}
	return json.Unmarshal(e.params, &p) == nil && p.Subagent != ""
}

// PieceParams are session/earlier's and session/part's parameters.
type PieceParams struct {
	SessionID string `json:"sessionId"`
	Before    string `json:"before"`
	After     string `json:"after"`
	MessageID string `json:"messageId"`
	Limit     int    `json:"limit"`
}

// followedBy returns a session f follows, locked, for the caller to unlock.
func (m *Coordinator) followedBy(f Follower, id string) (*Session, *following, *Error) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s != nil {
		s.mu.Lock()
		if fo := s.followers[f]; fo != nil {
			return s, fo, nil
		}
		s.mu.Unlock()
	}
	return nil, nil, invalid("The connection doesn't follow this session.")
}

// Earlier answers with the events just before a position.
func (m *Coordinator) Earlier(f Follower, p PieceParams, answer Answer) {
	s, fo, e := m.followedBy(f, p.SessionID)
	if e != nil {
		answer(nil, e)
		return
	}
	defer s.mu.Unlock()
	end, first := s.stream.index(p.Before), 0
	if p.After != "" {
		first = s.stream.index(p.After) + 1
	}
	if end < 0 || p.After != "" && first == 0 || first > end {
		answer(nil, notFound("position"))
		return
	}
	start := s.stream.startOfPiece(first, end, min(p.Limit, maxPiece))
	events, bytes := notificationsFor(f, s.stream.events[start:end])
	earlier := s.stream.earlier(start, first)
	answer(map[string]any{"events": events, "earlier": earlier, "earlierSize": sizeOf(s.stream.events[first:start])}, nil)
	fo.pieces++
	fo.pieceBytes += bytes
	if earlier == nil {
		s.logPiecesLocked(fo)
	}
}

// Part answers with the events around a message, or the start of the session without one.
func (m *Coordinator) Part(f Follower, p PieceParams, answer Answer) {
	s, fo, e := m.followedBy(f, p.SessionID)
	if e != nil {
		answer(nil, e)
		return
	}
	defer s.mu.Unlock()
	last := s.stream.index(p.Before)
	if last < 0 {
		answer(nil, notFound("position"))
		return
	}
	limit := min(p.Limit, maxPiece)
	start := 0
	if p.MessageID != "" {
		at := slices.IndexFunc(s.stream.events[:last], func(e event) bool { return e.messageID == p.MessageID })
		if at < 0 {
			answer(nil, notFound("message"))
			return
		}
		// Some of what led to the message shows above it.
		start = s.stream.startOfPiece(0, at+1, limit/4)
	}
	end := s.stream.endOfPiece(start, last, limit)
	// Growing one way to hold a whole message can take in part of another.
	for {
		size := sizeOf(s.stream.events[start:end])
		wholeStart := s.stream.startOfPiece(0, end, size)
		wholeEnd := s.stream.endOfPiece(wholeStart, last, sizeOf(s.stream.events[wholeStart:end]))
		if wholeStart == start && wholeEnd == end {
			break
		}
		start, end = wholeStart, wholeEnd
	}
	events, bytes := notificationsFor(f, s.stream.events[start:end])
	answer(map[string]any{
		"events": events, "earlier": s.stream.earlier(start, 0), "earlierSize": sizeOf(s.stream.events[:start]), "reachesBefore": end == last,
	}, nil)
	fo.pieces++
	fo.pieceBytes += bytes
}

func sizeOf(events []event) int {
	size := 0
	for _, e := range events {
		size += e.lightSize()
	}
	return size
}
