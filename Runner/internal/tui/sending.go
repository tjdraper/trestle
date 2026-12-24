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
	key    string
	text   string
	files  []string
	blocks []map[string]any
}

type promptSent struct {
	session *session
	prompt  *outgoing
	queued  bool
	err     error
}

// unsendable gives a prompt that couldn't go back to the box.
func (s *session) unsendable() {
	if s.unsent != nil && s.prompt.isEmpty() {
		s.prompt.area.SetValue(s.unsent.text)
		s.prompt.files = s.unsent.files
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
	}
	p := &outgoing{key: newKey(), text: s.prompt.area.Value(), files: s.prompt.files}
	// The connection dropped before the same prompt's answer came, so the runner may have it.
	if u := s.unsent; u != nil && u.text == p.text && slices.Equal(u.files, p.files) {
		p = u
	}
	s.unsent = p
	s.prompt.clear()
	s.view.toEnd()
	s.notice = ""
	return s.inLine(func() tea.Cmd { return s.deliver(p, false) })
}

func (s *session) deliver(p *outgoing, byPerson bool) tea.Cmd {
	c := s.link.client
	if c == nil {
		s.unsendable()
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*callTimeout)
		defer cancel()
		if p.blocks == nil {
			var blocks []map[string]any
			if strings.TrimSpace(p.text) != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": p.text})
			}
			for _, f := range p.files {
				block, err := c.Upload(ctx, s.id, f)
				if err != nil {
					return promptSent{session: s, prompt: p, err: err}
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
		return promptSent{s, p, answer.Queued, err}
	}
}

func (s *session) sent(msg promptSent) {
	switch {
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
		text := "The prompt didn’t go: " + errorText(msg.err)
		if isCode(msg.err, codeLoginRequired) {
			text += " Log in with: " + s.link.loginCommand(s.summary.LineID)
		}
		s.say(text, true)
	}
}
