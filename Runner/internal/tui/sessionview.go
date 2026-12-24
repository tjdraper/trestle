package tui

import (
	"fmt"
	"strings"
	"time"
)

func elapsed(since *time.Time) string {
	if since == nil {
		return ""
	}
	d := max(time.Since(*since), 0)
	if d >= time.Hour {
		return fmt.Sprintf(" %d:%02d:%02d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
	}
	return fmt.Sprintf(" %d:%02d", int(d.Minutes()), int(d.Seconds())%60)
}

// status is the row between the transcript and the prompt box.
func (s *session) status(width int) string {
	state := ""
	switch {
	case s.link.client == nil:
		state = yellow.Render("Reconnecting to " + s.link.name + "…")
	case s.opening && !s.loaded:
		state = faint.Render("Opening…")
	case s.state == "running":
		state = blue.Render("● Working" + elapsed(s.turnStartedAt))
	case s.state == "waitingOnPerson":
		state = yellow.Render("● Needs you" + elapsed(s.turnStartedAt))
	case s.state == "heldByTerminal":
		state = faint.Render("In a terminal." + s.takeOverHint())
	case s.failure != nil:
		state = red.Render("✗ The turn failed: " + s.failure.Message.line())
	}
	if s.loading {
		state = strings.TrimSpace(state + faint.Render("  Loading earlier messages…"))
	}
	if s.queued > 0 {
		state += faint.Render("  " + counted(s.queued, "prompt", "prompts") + " queued")
	}
	if s.background > 0 {
		state += faint.Render("  " + counted(s.background, "background task", "background tasks"))
	}
	right := ""
	if s.notice != "" {
		right = faint.Render(cut(s.notice, width))
		if s.isProblem {
			right = red.Render(cut(s.notice, width))
		}
	} else if !s.view.following {
		right = faint.Render("↓ more below")
	}
	if state == "" {
		return padded(right, width)
	}
	return spread(state, right, width)
}

// footer names the session's options, with where it runs.
func (s *session) footer(width int) string {
	var left []string
	if m := s.modeName(); m != "" {
		left = append(left, m)
	}
	for _, o := range s.options() {
		if o.ID == "model" || o.ID == "effort" {
			left = append(left, o.currentName())
		}
	}
	if s.size > 0 {
		percent := s.used * 100 / s.size
		text := fmt.Sprintf("%d%% context", percent)
		if percent >= 80 {
			text = yellow.Render(text)
		}
		left = append(left, text)
	}
	place := s.link.name + " " + shortPath(s.summary.Cwd.line())
	return spread(" "+strings.Join(left, faint.Render(" · ")), faint.Render(cut(place, width/2))+" ", width)
}

func shortPath(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) > 3 {
		return "…/" + strings.Join(parts[len(parts)-2:], "/")
	}
	return path
}

func (s *session) hints() string {
	switch {
	case s.panel != nil:
		return s.panel.hints()
	case s.focus == onRequest && len(s.requests) > 0:
		return s.requests[0].hints() + " · Tab transcript"
	case s.focus == onTranscript:
		return "↑↓ move · ⏎ expand · y copy · g start · G end · Tab prompt · ^X close"
	case len(s.prompt.matching()) > 0:
		return "↑↓ choose · Tab complete · Esc hide"
	case len(s.requests) > 0:
		return "Tab answer · ⏎ send · ^J newline"
	}
	return "⏎ send · ^J newline · ⇧Tab mode · ^S options · ^F attach · Tab transcript · ^O sessions · ^X close · ^G help"
}

func (s *session) render(width, height int) []string {
	var bottom []string
	rows := func(text string) { bottom = append(bottom, strings.Split(text, "\n")...) }
	switch {
	case s.panel != nil:
		rows(boxed(s.panel.view(width-4, max(height/2, 6)), width, false))
	default:
		if len(s.requests) > 0 {
			title := "Needs you"
			if n := len(s.requests); n > 1 {
				title = fmt.Sprintf("Needs you, 1 of %d", n)
			}
			text := yellow.Bold(true).Render(title) + "\n"
			if r, ok := s.requests[0].(*permissionRequest); ok {
				if tool := s.view.toolCallOf(r.subagent, r.details.ToolCall.ToolCallID); tool != nil {
					r.toolCall = tool.tool
				}
			}
			if s.focus == onRequest {
				text += s.requests[0].view(width-4, max(height*3/5, 8))
			} else {
				text += faint.Render("Press Tab to answer.")
			}
			rows(boxed(text, width, true))
		}
		if s.focus != onRequest || len(s.requests) == 0 {
			rows(s.prompt.view(width, s.focus == onComposer))
		}
	}
	rows(s.footer(width))

	s.view.width, s.view.height = width, max(height-len(bottom)-1, 1)
	out := append(s.view.view(), s.status(width))
	return append(out, bottom...)
}
