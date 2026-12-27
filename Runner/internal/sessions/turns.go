package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/attachments"
	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// PromptParams are session/prompt's parameters.
type PromptParams struct {
	SessionID      string            `json:"sessionId"`
	Prompt         []json.RawMessage `json:"prompt"`
	IdempotencyKey string            `json:"idempotencyKey"`
	ByPerson       bool              `json:"byPerson"`
}

// inLine opens a session in its line when the runner doesn't have it open, so it can be sent
// to. A session a terminal has is refused.
func (m *Coordinator) inLine(ctx context.Context, s *Session) *Error {
	s.op.Lock()
	defer s.op.Unlock()
	s.mu.Lock()
	inLine, held, attached := s.inLine, s.held, s.polling
	s.mu.Unlock()
	switch {
	case inLine:
		return nil
	case held:
		return errHeld
	}
	if e := m.load(ctx, s); e != nil {
		if e == errHeld {
			s.mu.Lock()
			if len(s.followers) > 0 {
				s.setStateLocked(StateHeldByTerminal, nil)
			} else {
				s.held = false
			}
			s.mu.Unlock()
		}
		return e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if attached {
		s.publishLocked(nil, nil, nil, "takenOver")
	}
	return nil
}

// Prompt sends a prompt, and answers once the line has it. The turn's progress follows as events.
func (m *Coordinator) Prompt(ctx context.Context, f Follower, p PromptParams, answer Answer) {
	s, e := m.session(p.SessionID)
	if e != nil {
		answer(nil, e)
		return
	}
	if p.IdempotencyKey == "" || len(p.Prompt) == 0 {
		answer(nil, invalid("session/prompt needs prompt and idempotencyKey."))
		return
	}
	seen, err := m.store.ReservePromptKey(ctx, s.id, p.IdempotencyKey, time.Now())
	if err != nil {
		m.log.Error("couldn't record a prompt's key", "error", err)
		answer(nil, errInternal)
		return
	}
	if seen {
		answer(struct{}{}, nil)
		return
	}
	refuse := func(e *Error) {
		if err := m.store.ReleasePromptKey(ctx, s.id, p.IdempotencyKey); err != nil {
			m.log.Warn("couldn't release a prompt's key", "error", err)
		}
		answer(nil, e)
	}
	if startsWithSettingsCommand(p.Prompt, s.line.Manifest().Settings) && !byPerson(f, p.ByPerson) {
		refuse(errNeedsPerson)
		return
	}
	prompt, inline, e := m.withAttachments(ctx, s, p.Prompt)
	if e == nil {
		e = m.checkContent(s, prompt)
	}
	if e != nil {
		refuse(e)
		return
	}
	if e := m.inLine(ctx, s); e != nil {
		refuse(e)
		return
	}

	steering := steers(f, s.line)
	s.mu.Lock()
	busy := s.state == StateRunning || s.state == StateWaitingOnPerson
	if s.inLine && busy && steering && !s.cancelling {
		s.mu.Unlock()
		m.steer(s, prompt, inline, refuse, answer)
		return
	}
	defer s.mu.Unlock()
	switch {
	case m.restarting.Load():
		refuse(errRestarting)
		return
	case !s.inLine:
		refuse(errLineStopped)
		return
	case busy && len(s.queue) >= maxQueued:
		refuse(&Error{Code: codeSessionBusy, Message: "The session is in a turn, and has as many prompts waiting as it can hold."})
		return
	case busy:
		s.queue = append(s.queue, queuedPrompt{prompt: prompt, inline: inline})
		answer(map[string]any{"queued": true}, nil)
		s.setStateLocked(s.state, nil)
		return
	}
	answer(struct{}{}, nil)
	m.startTurnLocked(s, prompt, inline)
}

var errLineStopped = &Error{Code: codeLineUnavailable, Message: "The line stopped."}

var errRestarting = &Error{Code: codeRestarting, Message: "The runner is restarting. Send this again once it's back."}

// steers is whether a prompt goes into the turn under way instead of waiting for it to end. Only a
// person's does, since an agent's, such as another session's report, would land in the middle of
// this session's work (Protocol/spec.md §9).
func steers(f Follower, line *lines.Line) bool {
	caps, _, _ := line.Capabilities()
	return caps.Steer && f.Interactive()
}

// steer sends a prompt into the turn under way, which the harness reads at its next step. The
// turn stays one turn: the line answers the prompt that started it once the harness is done with
// both, so the session stays running and the turn ends once.
func (m *Coordinator) steer(s *Session, prompt []json.RawMessage, inline []store.Attachment, refuse func(*Error), answer Answer) {
	var res struct {
		Outcome string `json:"outcome"`
	}
	// Without promptRequired, a prompt that reaches the adapter just after the turn ended starts a
	// turn there that the runner wouldn't know was running.
	err := s.line.Call(m.ctx, "_session/steering", map[string]any{
		"sessionId": s.harnessID,
		"prompt":    prompt,
		"_meta":     map[string]any{"steering": map[string]any{"idleBehavior": "promptRequired"}},
	}, &res)
	if err != nil {
		refuse(fromLine(s.line.ID(), err))
		return
	}
	if res.Outcome != "promptRequired" {
		m.removeInline(inline)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case res.Outcome != "promptRequired":
		answer(struct{}{}, nil)
		if s.inLine {
			s.echoLocked(prompt)
		}
		m.log.Info("prompt steered a turn", "lineId", s.line.ID())
	case !s.inLine:
		refuse(errLineStopped)
	case s.state == StateIdle:
		answer(struct{}{}, nil)
		m.startTurnLocked(s, prompt, inline)
	default:
		// The line's turn has ended and the runner is about to hear so, so this goes first.
		s.queue = append([]queuedPrompt{{prompt: prompt, inline: inline}}, s.queue...)
		answer(map[string]any{"queued": true}, nil)
		s.setStateLocked(s.state, nil)
	}
}

// maxQueued is how many prompts can wait for a session's turn to end.
const maxQueued = 16

// startTurnLocked sends a prompt to the line, echoes it to the session's followers, and marks the
// session running. The turn starts while s.mu is held, so nothing the line sends about it reaches
// a follower before the echoed prompt.
func (m *Coordinator) startTurnLocked(s *Session, prompt []json.RawMessage, inline []store.Attachment) {
	m.wg.Go(func() { m.turn(s, prompt, inline) })
	s.echoLocked(prompt)
	s.updatedAt, s.stopReason, s.failure, s.cancelling = now(), "", nil, false
	s.turnStartedAt = s.updatedAt
	s.setStateLocked(StateRunning, nil)
}

// echoLocked shows a prompt the line has to the session's followers, since ACP doesn't report a
// prompt to the client that sent it. Each prompt carries its own message ID, since clients join
// chunks without one to the message before, and two prompts can follow each other with nothing
// between, such as a steer the harness dropped when its turn was cancelled.
func (s *Session) echoLocked(prompt []json.RawMessage) {
	messageID := "prompt_" + randomID()
	for _, block := range prompt {
		s.emitLocked("session/event", map[string]any{"update": map[string]any{
			"sessionUpdate": "user_message_chunk", "messageId": messageID, "content": block,
		}})
	}
}

// nextQueuedLocked starts the turn of the first prompt waiting, once a turn has ended.
func (m *Coordinator) nextQueuedLocked(s *Session) {
	if len(s.queue) == 0 || !s.inLine || s.state != StateIdle {
		return
	}
	next := s.queue[0]
	s.queue = s.queue[1:]
	m.startTurnLocked(s, next.prompt, next.inline)
}

// dropQueueLocked drops the prompts waiting for a session that left its line before they went.
func (s *Session) dropQueueLocked() {
	if len(s.queue) > 0 {
		s.m.log.Warn("dropped queued prompts, since the session left its line", "lineId", s.line.ID(), "prompts", len(s.queue))
		s.queue = nil
	}
}

// turn runs one prompt turn in the line, and reports how it ended.
func (m *Coordinator) turn(s *Session, prompt []json.RawMessage, inline []store.Attachment) {
	started := time.Now()
	var res struct {
		StopReason string `json:"stopReason"`
	}
	err := s.line.Call(m.ctx, "session/prompt", map[string]any{"sessionId": s.harnessID, "prompt": prompt}, &res)
	if err == nil {
		m.removeInline(inline)
	}
	if m.TurnEnded != nil {
		// Deferred before s.mu's unlock, so it runs after it.
		defer m.TurnEnded(s.id)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.resolveAllLocked()
	s.updatedAt, s.cancelling = now(), false
	s.turnEndedAt = time.Now()
	if !s.inLine {
		// The line stopped, and lineStopped has already ended the turn.
		return
	}
	s.keepOptionsLocked()
	ended := map[string]any{"stopReason": res.StopReason}
	var failure map[string]any
	if err != nil {
		e := fromLine(s.line.ID(), err)
		m.log.Info("turn failed", "lineId", s.line.ID(), "code", e.Code, "duration", time.Since(started).Round(time.Millisecond))
		failure = map[string]any{"code": e.Code, "message": e.Message}
		ended = map[string]any{"error": failure}
	} else {
		m.log.Info("turn ended", "lineId", s.line.ID(), "stopReason", res.StopReason, "duration", time.Since(started).Round(time.Millisecond))
		s.stopReason = res.StopReason
	}
	s.setStateLocked(StateIdle, ended)
	m.nextQueuedLocked(s)
	s.turnEndedLocked(failure)
}

// removeInline removes the attachments a line has taken inline, since the harness keeps them in
// its transcript.
func (m *Coordinator) removeInline(inline []store.Attachment) {
	for _, a := range inline {
		if err := m.Attachments.Remove(m.ctx, a); err != nil {
			m.log.Warn("couldn't remove an attachment the harness keeps")
		}
	}
}

// byPerson is whether a person chose a request: the client says so, at a connection that said a
// person can answer there (Protocol/spec.md §5).
func byPerson(f Follower, says bool) bool {
	return says && f.Interactive()
}

// startsWithSettingsCommand is whether the prompt's first text starts with one of the line's
// slash commands that change settings, plugins, MCP servers, or permissions.
func startsWithSettingsCommand(prompt []json.RawMessage, commands []string) bool {
	var first struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if len(prompt) == 0 || json.Unmarshal(prompt[0], &first) != nil || first.Type != "text" {
		return false
	}
	text := strings.TrimSpace(first.Text)
	name, ok := strings.CutPrefix(text, "/")
	if !ok {
		return false
	}
	name, _, _ = strings.Cut(name, " ")
	name, _, _ = strings.Cut(name, "\n")
	return slices.Contains(commands, name)
}

// checkContent refuses content the line's prompt capabilities don't allow.
func (m *Coordinator) checkContent(s *Session, prompt []json.RawMessage) *Error {
	caps, _, started := s.line.Capabilities()
	for _, raw := range prompt {
		var block struct {
			Type string `json:"type"`
			URI  string `json:"uri"`
		}
		if json.Unmarshal(raw, &block) != nil {
			return invalid("Each part of a prompt must be an ACP content block.")
		}
		switch {
		case !started:
		case block.Type == "image" && !caps.Prompt.Image,
			block.Type == "audio" && !caps.Prompt.Audio,
			block.Type == "resource" && !caps.Prompt.EmbeddedContext:
			return invalid("The line can't take " + block.Type + " content in a prompt.")
		}
	}
	return nil
}

// withAttachments replaces each attachment the prompt names with the content its line gets
// (Protocol/spec.md §11), and returns the attachments sent inline.
func (m *Coordinator) withAttachments(ctx context.Context, s *Session, prompt []json.RawMessage) ([]json.RawMessage, []store.Attachment, *Error) {
	caps, _, _ := s.line.Capabilities()
	out := make([]json.RawMessage, 0, len(prompt))
	var inline []store.Attachment
	for _, raw := range prompt {
		var block struct {
			Type string `json:"type"`
			URI  string `json:"uri"`
		}
		_ = json.Unmarshal(raw, &block)
		id, named := strings.CutPrefix(block.URI, "trestle-attachment:")
		if block.Type != "resource_link" || !named {
			out = append(out, raw)
			continue
		}
		if m.Attachments == nil {
			return nil, nil, notFound("attachment")
		}
		c, err := m.Attachments.Content(ctx, s.id, id, attachments.Caps{Image: caps.Prompt.Image, EmbeddedContext: caps.Prompt.EmbeddedContext})
		switch {
		case errors.Is(err, attachments.ErrNotFound):
			return nil, nil, notFound("attachment")
		case err != nil:
			m.log.Error("couldn't read an attachment")
			return nil, nil, errInternal
		}
		body, err := json.Marshal(c.Block)
		if err != nil {
			return nil, nil, errInternal
		}
		out = append(out, body)
		if c.Inline {
			inline = append(inline, c.Attachment)
		}
	}
	return out, inline, nil
}

// Cancel ends the session's turn, and answers every request it was waiting on as cancelled.
func (m *Coordinator) Cancel(_ context.Context, id string, answer Answer) {
	s, e := m.session(id)
	if e != nil {
		answer(nil, e)
		return
	}
	s.mu.Lock()
	held, inLine := s.held, s.inLine
	s.mu.Unlock()
	if held {
		answer(nil, errHeld)
		return
	}
	if inLine {
		if err := s.line.Notify("session/cancel", map[string]any{"sessionId": s.harnessID}); err != nil {
			answer(nil, fromLine(s.line.ID(), err))
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	answer(struct{}{}, nil)
	s.cancelling = s.state == StateRunning || s.state == StateWaitingOnPerson
	s.resolveAllLocked()
}

// SetModeParams are session/setMode's and session/setOption's parameters.
type SetModeParams struct {
	SessionID string          `json:"sessionId"`
	ModeID    string          `json:"modeId"`
	ConfigID  string          `json:"configId"`
	Value     json.RawMessage `json:"value"`
	ByPerson  bool            `json:"byPerson"`
}

// SetMode changes the session's mode. A change to less oversight needs a person.
func (m *Coordinator) SetMode(ctx context.Context, f Follower, p SetModeParams, answer Answer) {
	m.setOption(ctx, f, p, true, answer)
}

// SetOption changes one of the session's config options. A change to less oversight needs a
// person.
func (m *Coordinator) SetOption(ctx context.Context, f Follower, p SetModeParams, answer Answer) {
	m.setOption(ctx, f, p, false, answer)
}

func (m *Coordinator) setOption(ctx context.Context, f Follower, p SetModeParams, mode bool, answer Answer) {
	s, e := m.session(p.SessionID)
	if e != nil {
		answer(nil, e)
		return
	}
	if mode && p.ModeID == "" || !mode && (p.ConfigID == "" || len(p.Value) == 0) {
		answer(nil, invalid("The mode or option to change is missing."))
		return
	}
	if e := m.inLine(ctx, s); e != nil {
		answer(nil, e)
		return
	}
	oversight := s.line.Manifest().Oversight
	s.mu.Lock()
	order, current, next := oversight.Modes, s.modeID, p.ModeID
	if !mode {
		order, current = oversight.ConfigOptions[p.ConfigID], s.options[p.ConfigID]
		next = ""
		_ = json.Unmarshal(p.Value, &next)
	}
	s.mu.Unlock()
	// An option the manifest doesn't name doesn't change oversight. One it does name, set to a
	// value it doesn't list, counts as the least oversight of all (Protocol/spec.md §5).
	lowers := (mode || order != nil) && rank(order, next) > rankCurrent(order, current)
	if lowers && !byPerson(f, p.ByPerson) {
		answer(nil, errNeedsPerson)
		return
	}

	var err error
	if mode {
		err = s.line.Call(ctx, "session/set_mode", map[string]any{"sessionId": s.harnessID, "modeId": p.ModeID}, nil)
	} else {
		var res struct {
			ConfigOptions json.RawMessage `json:"configOptions"`
		}
		err = s.line.Call(ctx, "session/set_config_option", map[string]any{"sessionId": s.harnessID, "configId": p.ConfigID, "value": p.Value}, &res)
		if err == nil {
			s.mu.Lock()
			s.optionChangedLocked(p.ConfigID, next, res.ConfigOptions)
			s.mu.Unlock()
		}
	}
	if err != nil {
		answer(nil, fromLine(s.line.ID(), err))
		return
	}
	if mode {
		s.mu.Lock()
		s.modeChangedLocked(p.ModeID)
		s.mu.Unlock()
	}
	answer(struct{}{}, nil)
}

// rank is a value's place in order, from most oversight to least. A value order doesn't list
// ranks below them all.
func rank(order []string, value string) int {
	if i := slices.Index(order, value); i >= 0 {
		return i
	}
	return len(order)
}

// rankCurrent is rank for the value a session has now. One the runner doesn't know ranks first,
// so a change from it to anything but the most oversight needs a person.
func rankCurrent(order []string, value string) int {
	return max(slices.Index(order, value), 0)
}

// SetTitle sets the harness's title when the line can keep one, and Trestle's own when it can't.
func (m *Coordinator) SetTitle(ctx context.Context, id, title string, answer Answer) {
	s, e := m.session(id)
	if e != nil {
		answer(nil, e)
		return
	}
	if strings.TrimSpace(title) == "" {
		answer(nil, invalid("The title can't be blank."))
		return
	}
	s.mu.Lock()
	held := s.held
	s.mu.Unlock()
	if held {
		answer(nil, errHeld)
		return
	}
	if e := m.ready(ctx, s.line); e != nil {
		answer(nil, e)
		return
	}
	// The harness can move updatedAt when it keeps a title, which isn't something new to read.
	s.mu.Lock()
	wasUnread := s.summaryLocked(ctx)["unread"] == true
	s.mu.Unlock()
	if caps, _, _ := s.line.Capabilities(); caps.SetTitle {
		var res struct {
			Title string `json:"title"`
		}
		keep := m.keptThroughTitle(ctx, s)
		if err := s.line.Call(ctx, "session/set_title", map[string]any{"sessionId": s.harnessID, "title": title}, &res); err != nil {
			answer(nil, fromLine(s.line.ID(), err))
			return
		}
		keep()
		if res.Title != "" {
			title = res.Title
		}
	} else if err := m.store.SetSessionTitle(ctx, s.id, title); err != nil {
		answer(nil, errInternal)
		return
	}
	if !wasUnread {
		if err := m.store.ReadSession(ctx, s.id, time.Now()); err != nil {
			m.log.Warn("couldn't record a session as read", "error", err)
		}
	}
	s.mu.Lock()
	s.title = title
	s.mu.Unlock()
	m.changed(s.id)
	answer(struct{}{}, nil)
}

// Delete deletes the session in its harness, and what the runner keeps about it.
func (m *Coordinator) Delete(ctx context.Context, id string, answer Answer) {
	s, e := m.anySession(ctx, id)
	if e != nil {
		answer(nil, e)
		return
	}
	s.op.Lock()
	defer s.op.Unlock()
	if s.line == nil {
		m.deleteImported(ctx, s, answer)
		return
	}
	s.mu.Lock()
	held := s.held
	s.mu.Unlock()
	if held {
		answer(nil, errHeld)
		return
	}
	if e := m.ready(ctx, s.line); e != nil {
		answer(nil, e)
		return
	}
	if caps, _, _ := s.line.Capabilities(); !caps.Delete {
		answer(nil, invalid("This line can't delete sessions."))
		return
	}
	if err := s.line.Call(ctx, "session/delete", map[string]any{"sessionId": s.harnessID}, nil); err != nil {
		answer(nil, fromLine(s.line.ID(), err))
		return
	}
	if err := m.store.ForgetSession(ctx, s.id); err != nil {
		m.log.Warn("couldn't forget a deleted session", "error", err)
	}
	if m.Attachments != nil {
		if err := m.Attachments.RemoveSession(s.id); err != nil {
			m.log.Warn("couldn't remove a deleted session's attachments")
		}
	}
	m.forget(s)
	s.mu.Lock()
	defer s.mu.Unlock()
	answer(struct{}{}, nil)
	s.resolveAllLocked()
	s.dropQueueLocked()
	s.inLine, s.deleted = false, true
	if s.idle != nil {
		s.idle.Stop()
		s.idle = nil
	}
	for f := range s.followers {
		f.Notify("session/state", map[string]any{"sessionId": s.id, "state": StateClosed, "deleted": true})
	}
	s.followers = map[Follower]*following{}
	s.state = StateClosed
	m.removed(s.id)
	m.log.Info("session deleted", "lineId", s.line.ID())
}
