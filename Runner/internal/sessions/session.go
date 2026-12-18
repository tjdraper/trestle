package sessions

import (
	"context"
	"encoding/json"
	"maps"
	"strconv"
	"sync"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/protocol"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// The states of a session (Protocol/spec.md §9).
const (
	StateClosed          = "closed"
	StateIdle            = "idle"
	StateRunning         = "running"
	StateWaitingOnPerson = "waitingOnPerson"
	StateHeldByTerminal  = "heldByTerminal"
)

// Session is one session of a line, as the runner has it.
type Session struct {
	m         *Coordinator
	id        string
	line      *lines.Line
	harnessID string

	// op orders what changes where the session is open: loading it in its line, reading it
	// outside it, closing it, and deleting it. Only one runs at a time.
	op sync.Mutex

	mu        sync.Mutex
	cwd       string
	title     string
	updatedAt string
	// turnEndedAt is when a turn the runner ran last ended. The harness moves updatedAt
	// afterward, so it can't say whether a turn ended after a person stopped reading.
	turnEndedAt time.Time
	// turnStartedAt is when the turn under way started, or empty between turns.
	turnStartedAt string
	state         string
	stopReason    string
	failure       map[string]any
	// background is what the agent started that goes on after its turn, which will wake it.
	background  []backgroundTask
	inLine      bool
	held        bool
	canTakeOver bool
	reload      bool
	polling     bool
	// loading holds events back from followers while a stream is sent again from the start, so
	// they get session/reset before its events.
	loading bool
	// cursor is where the last read outside the line ended.
	cursor       string
	indexUpdated string
	acp          map[string]json.RawMessage
	modeID       string
	options      map[string]string
	stream       stream
	followers    map[Follower]bool
	pending      map[string]*request
	// queue holds prompts sent during a turn, which go to the line in order once it ends.
	queue []queuedPrompt
	// cancelling is set once the turn under way is stopped, so a prompt sent after that, such
	// as by stopping and sending at once, waits for the next turn instead of going into this one.
	cancelling bool
	idle       *time.Timer
	deleted    bool
	// sink takes what the line sends about the session in place of its stream, while the
	// session is read for someone other than its followers, such as the search index.
	sink func(kind string, update json.RawMessage)
}

// queuedPrompt is a prompt waiting for the session's turn to end, ready for its line.
type queuedPrompt struct {
	prompt []json.RawMessage
	inline []store.Attachment
}

// stream is the events the runner holds for a session, so it can send them again.
type stream struct {
	prefix string
	next   int
	events []event
	size   int
	// dropped is whether the stream no longer holds its oldest events.
	dropped bool
}

type event struct {
	position string
	method   string
	params   json.RawMessage
}

func newStream() stream {
	return stream{prefix: "s" + randomID()[:10]}
}

func (st *stream) last() any {
	if len(st.events) == 0 {
		return nil
	}
	return st.events[len(st.events)-1].position
}

// after returns the events after position, and whether the stream still holds all of them.
func (st *stream) after(position string) ([]event, bool) {
	for i, e := range st.events {
		if e.position == position {
			return st.events[i+1:], true
		}
	}
	return nil, false
}

// maxEvent leaves room in a message for the notification around an update.
const maxEvent = protocol.MaxMessageSize - 4096

// emitLocked adds an event to the session's stream and sends it to every follower, unless the
// stream is being sent again from the start.
func (s *Session) emitLocked(method string, params map[string]any) {
	s.stream.next++
	position := s.stream.prefix + ":" + strconv.Itoa(s.stream.next)
	params["sessionId"] = s.id
	params["position"] = position
	body, err := json.Marshal(params)
	if err != nil {
		return
	}
	s.stream.events = append(s.stream.events, event{position: position, method: method, params: body})
	s.stream.size += len(body)
	for s.stream.size > s.m.heldLimit && len(s.stream.events) > 1 {
		s.stream.size -= len(s.stream.events[0].params)
		s.stream.events = s.stream.events[1:]
		s.stream.dropped = true
	}
	if !s.loading {
		for f := range s.followers {
			f.Notify(method, json.RawMessage(body))
		}
	}
}

// updated adds an ACP update from the line to the stream, and learns what it says about the
// session's title, mode, and options.
func (s *Session) updated(kind string, update json.RawMessage, subagent string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if kind == "cursor_update" {
		// The adapter's cursors are for the runner's reads, and mean nothing to a client.
		return
	}
	if s.sink != nil {
		if subagent == "" {
			s.sink(kind, update)
		}
		return
	}
	if subagent == "" && !s.learnBackgroundLocked(kind, update) {
		s.learnLocked(kind, update)
	}
	if len(update) > maxEvent {
		update, _ = json.Marshal(map[string]any{"sessionUpdate": "_trestle_too_large", "kind": kind, "size": len(update)})
	}
	params := map[string]any{"update": update}
	if subagent != "" {
		params["subagent"] = subagent
	}
	s.emitLocked("session/event", params)
}

func (s *Session) learnLocked(kind string, update json.RawMessage) {
	switch kind {
	case "session_info_update":
		var u struct {
			Title     *string `json:"title"`
			UpdatedAt *string `json:"updatedAt"`
		}
		if json.Unmarshal(update, &u) == nil {
			if u.Title != nil {
				s.title = *u.Title
				s.m.changed(s.id)
			}
			if u.UpdatedAt != nil {
				s.updatedAt = *u.UpdatedAt
			}
		}
	case "current_mode_update":
		var u struct {
			CurrentModeID string `json:"currentModeId"`
		}
		if json.Unmarshal(update, &u) == nil && u.CurrentModeID != "" {
			s.modeID = u.CurrentModeID
		}
	case "config_option_update":
		var u struct {
			ConfigOptions json.RawMessage `json:"configOptions"`
		}
		if json.Unmarshal(update, &u) == nil {
			s.learnOptionsLocked(u.ConfigOptions)
			s.keepOptionsLocked()
		}
	}
}

// modeChangedLocked keeps a mode the line switched to on request, and tells every follower, since
// the line may tell nobody. One the line announced already is left at that.
func (s *Session) modeChangedLocked(modeID string) {
	if s.modeID == modeID {
		return
	}
	s.modeID = modeID
	s.keepOptionsLocked()
	s.emitLocked("session/event", map[string]any{"update": map[string]any{
		"sessionUpdate": "current_mode_update", "currentModeId": modeID,
	}})
}

// optionChangedLocked keeps an option the line changed on request, and tells every follower, since
// the Claude adapter tells nobody. answered is every option as the line says they are now, since
// changing one can change another, such as a model without the effort chosen for the last one.
func (s *Session) optionChangedLocked(configID, value string, answered json.RawMessage) {
	var all []json.RawMessage
	if json.Unmarshal(answered, &all) == nil && len(all) > 0 {
		acp := maps.Clone(s.acp)
		if acp == nil {
			acp = map[string]json.RawMessage{}
		}
		acp["configOptions"] = answered
		s.acp = acp
		s.learnOptionsLocked(answered)
	} else if s.options != nil && value != "" {
		s.options[configID] = value
	}
	s.keepOptionsLocked()
	if options, ok := s.acpLocked()["configOptions"]; ok {
		s.emitLocked("session/event", map[string]any{"update": map[string]any{
			"sessionUpdate": "config_option_update", "configOptions": options,
		}})
	}
}

func (s *Session) learnOptionsLocked(raw json.RawMessage) {
	var options []struct {
		ID           string          `json:"id"`
		CurrentValue json.RawMessage `json:"currentValue"`
	}
	if json.Unmarshal(raw, &options) != nil {
		return
	}
	if s.options == nil {
		s.options = map[string]string{}
	}
	for _, o := range options {
		var v string
		if json.Unmarshal(o.CurrentValue, &v) == nil {
			s.options[o.ID] = v
		}
	}
}

// setACPLocked keeps the line's answer to session/new, load, or resume, which clients get in
// acp, and learns the session's mode and options from it.
func (s *Session) setACPLocked(answer map[string]json.RawMessage) {
	delete(answer, "sessionId")
	if answer == nil {
		answer = map[string]json.RawMessage{}
	}
	s.acp = answer
	var modes struct {
		CurrentModeID string `json:"currentModeId"`
	}
	if json.Unmarshal(answer["modes"], &modes) == nil && modes.CurrentModeID != "" {
		s.modeID = modes.CurrentModeID
	}
	s.learnOptionsLocked(answer["configOptions"])
}

// setStateLocked changes the session's state and tells its followers, with extra fields such as
// stopReason.
func (s *Session) setStateLocked(state string, extra map[string]any) {
	s.state = state
	if !s.inTurnLocked() {
		s.turnStartedAt = ""
	} else if s.turnStartedAt == "" {
		s.turnStartedAt = now()
	}
	if failure, ok := extra["error"].(map[string]any); ok {
		s.failure = failure
	}
	params := map[string]any{"sessionId": s.id, "state": state}
	for k, v := range extra {
		params[k] = v
	}
	if state == StateHeldByTerminal {
		params["canTakeOver"] = s.canTakeOver
	}
	if s.turnStartedAt != "" {
		params["turnStartedAt"] = s.turnStartedAt
	}
	if len(s.queue) > 0 {
		params["queued"] = len(s.queue)
	}
	if len(s.background) > 0 {
		params["background"] = s.background
	}
	for f := range s.followers {
		f.Notify("session/state", params)
	}
	s.m.changed(s.id)
	s.scheduleIdleLocked()
}

// inTurnLocked is whether a turn is under way, waiting on a person or not.
func (s *Session) inTurnLocked() bool {
	return s.state == StateRunning || s.state == StateWaitingOnPerson
}

// summaryLocked is the session as a list has it (Protocol/spec.md §8).
func (s *Session) summaryLocked(ctx context.Context) map[string]any {
	return s.m.summarize(ctx, s.line, s.entryLocked())
}

// acpLocked is the line's answer to opening the session, with the mode and options as they are
// now. The Claude adapter announces no change it makes on request, so a client opening the session
// later would otherwise get the values from when it was loaded.
func (s *Session) acpLocked() map[string]json.RawMessage {
	current := make(map[string]json.RawMessage, len(s.acp))
	for k, v := range s.acp {
		current[k] = v
	}
	if raw, ok := current["modes"]; ok && s.modeID != "" {
		var modes map[string]json.RawMessage
		if json.Unmarshal(raw, &modes) == nil {
			modes["currentModeId"], _ = json.Marshal(s.modeID)
			current["modes"], _ = json.Marshal(modes)
		}
	}
	if raw, ok := current["configOptions"]; ok && len(s.options) > 0 {
		var options []map[string]json.RawMessage
		if json.Unmarshal(raw, &options) == nil {
			for _, option := range options {
				var id string
				if json.Unmarshal(option["id"], &id) != nil {
					continue
				}
				if value, ok := s.options[id]; ok {
					option["currentValue"], _ = json.Marshal(value)
				}
			}
			current["configOptions"], _ = json.Marshal(options)
		}
	}
	return current
}

func (s *Session) sendLocked(f Follower, events []event) {
	for _, e := range events {
		f.Notify(e.method, e.params)
	}
	f.Notify("session/caughtUp", map[string]any{"sessionId": s.id, "position": s.stream.last()})
}

// publishLocked sends the session's stream again from the start, after it was loaded or read
// again: answer answers the request that caused it, opener gets the whole stream as the answer
// to its session/open, and every other follower gets session/reset with reason first.
func (s *Session) publishLocked(opener Follower, answer func(), reason string) {
	if answer != nil {
		answer()
	}
	summary := s.summaryLocked(s.m.ctx)
	for f := range s.followers {
		if f == opener {
			continue
		}
		f.Notify("session/reset", map[string]any{"sessionId": s.id, "reason": reason, "session": summary, "acp": s.acpLocked()})
		s.sendLocked(f, s.stream.events)
	}
	if opener != nil {
		s.sendLocked(opener, s.stream.events)
		s.followers[opener] = true
	}
	s.scheduleIdleLocked()
}

// unfollow stops f following the session. A session nobody follows is closed in its line once it
// has been idle a while, and one followed outside its line stops being read.
func (s *Session) unfollow(f Follower) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reads, following := s.followers[f]
	if !following {
		return
	}
	delete(s.followers, f)
	if reads && f.Interactive() && !s.entryLocked().watched {
		// The last person following it read it up to now.
		if err := s.m.store.ReadSession(s.m.ctx, s.id, time.Now()); err != nil {
			s.m.log.Warn("couldn't record a session as read", "error", err)
		}
	}
	if len(s.followers) == 0 && !s.inLine {
		s.dropLocked()
	}
	s.scheduleIdleLocked()
}

// dropLocked frees what the runner held for a session it neither has open nor follows.
func (s *Session) dropLocked() {
	s.stream = newStream()
	s.held, s.canTakeOver, s.reload = false, false, false
	s.cursor, s.indexUpdated = "", ""
	s.state = StateClosed
	s.clearBackgroundLocked()
}

// scheduleIdleLocked starts the timer that closes a session in its line once it's idle and
// nobody follows it, and stops it otherwise.
func (s *Session) scheduleIdleLocked() {
	idle := s.inLine && s.state == StateIdle && len(s.followers) == 0 && len(s.background) == 0
	if !idle {
		if s.idle != nil {
			s.idle.Stop()
			s.idle = nil
		}
		return
	}
	if s.idle != nil {
		return
	}
	after := time.Duration(s.m.settings.Get().CloseIdleSessionsAfter) * s.m.idleUnit
	s.idle = time.AfterFunc(after, func() { s.m.closeIdle(s) })
}

// closeIdle closes a session that has been idle, with nobody following it, so a terminal can
// resume it safely.
func (m *Coordinator) closeIdle(s *Session) {
	s.op.Lock()
	defer s.op.Unlock()
	s.mu.Lock()
	s.idle = nil
	idle := s.inLine && s.state == StateIdle && len(s.followers) == 0 && len(s.background) == 0
	s.mu.Unlock()
	if !idle {
		return
	}
	if _, support, _ := s.line.Capabilities(); !support.Close {
		return
	}
	ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
	defer cancel()
	if err := s.line.Call(ctx, "session/close", map[string]any{"sessionId": s.harnessID}, nil); err != nil {
		m.log.Warn("couldn't close an idle session", "lineId", s.line.ID(), "error", fromLine(s.line.ID(), err).Message)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keepOptionsLocked()
	s.inLine = false
	if len(s.followers) == 0 {
		s.dropLocked()
	} else {
		s.state = StateClosed
	}
	m.changed(s.id)
	m.log.Info("closed an idle session", "lineId", s.line.ID())
}

// lineStopped ends what the session had under way in a line that stopped.
func (s *Session) lineStopped() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.inLine {
		return
	}
	s.keepOptionsLocked()
	s.inLine = false
	s.clearBackgroundLocked()
	s.resolveAllLocked()
	s.dropQueueLocked()
	extra := map[string]any{}
	if s.inTurnLocked() {
		failure := map[string]any{"code": codeLineUnavailable, "message": "The line stopped unexpectedly and is starting again."}
		extra["error"] = failure
		// Once the state says the turn is over, whichever way the session goes from here.
		defer s.turnEndedLocked(failure)
	}
	if len(s.followers) == 0 {
		s.dropLocked()
		s.m.changed(s.id)
		return
	}
	s.reload = true
	s.setStateLocked(StateIdle, extra)
}

func (s *Session) needsReload() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reload && !s.inLine
}

// reload loads a session again in its line, for the clients that follow it.
func (m *Coordinator) reload(s *Session, reason string) {
	s.op.Lock()
	defer s.op.Unlock()
	if !s.needsReload() {
		return
	}
	if e := m.load(m.ctx, s); e != nil {
		m.log.Warn("couldn't load a session again", "lineId", s.line.ID(), "code", e.Code)
		s.mu.Lock()
		s.reload = false
		s.setStateLocked(StateClosed, map[string]any{"error": map[string]any{"code": e.Code, "message": e.Message}})
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.publishLocked(nil, nil, reason)
	s.setStateLocked(s.state, nil)
}
