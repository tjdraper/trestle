package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// outgoing is a prompt on its way.
type outgoing struct {
	key   string
	text  string
	files []*attachment
	// mentions are the files chosen from the list, by the time it was sent.
	mentions map[string]bool
	blocks   []map[string]any
}

type promptSent struct {
	session *session
	prompt  *outgoing
	queued  bool
	// changed is how many of the choices held for it were made.
	changed int
	// failed is the choice that wasn't, when that's what err is about.
	failed *change
	err    error
}

// unsendable gives a prompt that couldn't go back to the box.
func (s *session) unsendable() {
	if s.unsent != nil && s.prompt.isEmpty() {
		s.prompt.area.SetValue(s.unsent.text)
		s.prompt.files, s.prompt.mentions = s.unsent.files, s.unsent.mentions
	}
}

func (s *session) send() tea.Cmd {
	if s.prompt.isEmpty() {
		return nil
	}
	switch {
	case s.link.client == nil:
		s.say("Not connected to "+s.link.name+". The prompt stays here until it is.", true)
		return nil
	case s.state == "heldByTerminal":
		s.say("A terminal has this session open."+s.takeOverHint(), true)
		return nil
	case s.draft != nil && s.draft.starting:
		return nil
	case s.draft != nil && s.draft.folder == "":
		s.pickFolder([]*runnerLink{s.link})
		return nil
	case s.draft != nil && s.draft.lineID == "":
		s.say(s.link.name+" has no agent to start a session with.", true)
		return nil
	}
	for _, f := range s.prompt.files {
		if err := f.check(); err != nil {
			s.say(sentence(err), true)
			return nil
		}
	}
	p := &outgoing{key: newKey(), text: s.prompt.area.Value(), files: s.prompt.files, mentions: s.prompt.mentions}
	// The connection dropped before the same prompt's answer came, so the runner may have it.
	if u := s.unsent; u != nil && u.text == p.text && slices.Equal(u.files, p.files) {
		p = u
	}
	s.unsent = p
	s.prompt.clear()
	s.prompt.mentions = nil
	s.suggestion, s.notice = "", ""
	s.view.toEnd()
	if s.draft != nil {
		return s.startToSend(p)
	}
	return s.inLine(func() tea.Cmd { return s.deliver(p, false) })
}

func (s *session) deliver(p *outgoing, byPerson bool) tea.Cmd {
	c := s.link.client
	if c == nil {
		s.unsendable()
		return nil
	}
	held, folder := slices.Clone(s.changes), string(s.summary.Cwd)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*callTimeout)
		defer cancel()
		for i, choice := range held {
			if err := choice.make(ctx, c, s.id); err != nil {
				return promptSent{session: s, prompt: p, changed: i, failed: &choice, err: err}
			}
		}
		if p.blocks == nil {
			var blocks []map[string]any
			if strings.TrimSpace(p.text) != "" {
				blocks = promptBlocks(p.text, p.mentions, folder)
			}
			for _, f := range p.files {
				block, err := f.upload(ctx, c, s.id)
				if err != nil {
					return promptSent{session: s, prompt: p, changed: len(held), err: err}
				}
				blocks = append(blocks, block)
			}
			p.blocks = blocks
		}
		params := map[string]any{"sessionId": s.id, "prompt": p.blocks, "idempotencyKey": p.key}
		if byPerson {
			params["byPerson"] = true
		}
		var answer struct {
			Queued bool `json:"queued"`
		}
		err := c.Call(ctx, "session/prompt", params, &answer)
		return promptSent{session: s, prompt: p, queued: answer.Queued, changed: len(held), err: err}
	}
}

func (c change) make(ctx context.Context, to *client.Client, sessionID string) error {
	method, params := "session/setMode", map[string]any{"sessionId": sessionID, "modeId": c.value}
	if c.option != "" {
		method, params = "session/setOption", map[string]any{"sessionId": sessionID, "configId": c.option, "value": c.value}
	}
	if c.byPerson {
		params["byPerson"] = true
	}
	return to.Call(ctx, method, params, nil)
}

func (s *session) sent(msg promptSent) {
	s.changes = s.changes[min(msg.changed, len(s.changes)):]
	switch {
	case msg.failed != nil && isCode(msg.err, codeNeedsPerson):
		// The session started with more oversight than its line last offered.
		s.panel = lessOversight(msg.failed.name, func() tea.Cmd {
			s.changes[0].byPerson = true
			return s.deliver(msg.prompt, false)
		}, func() {
			s.changes = s.changes[1:]
			s.unsendable()
		})
	case msg.failed != nil:
		if !errors.Is(msg.err, client.ErrClosed) {
			s.changes = s.changes[1:]
		}
		s.unsendable()
		s.say("The prompt didn’t go, since the session couldn’t switch to "+msg.failed.name+": "+errorText(msg.err), true)
	case msg.err == nil:
		s.unsent = nil
		if msg.queued {
			s.say("Queued until this turn ends.", false)
		}
	case isCode(msg.err, codeNeedsPerson):
		s.panel = &confirmation{
			question: "This prompt runs a command that changes plugins, MCP servers, settings, or permissions. Send it?",
			yes:      func() tea.Cmd { return s.deliver(msg.prompt, true) },
			no:       s.unsendable,
		}
	default:
		s.unsendable()
		if !errors.Is(msg.err, client.ErrClosed) {
			s.unsent = nil
		}
		s.say("The prompt didn’t go: "+errorText(msg.err)+s.loginHint(msg.err), true)
	}
}
