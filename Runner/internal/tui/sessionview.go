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
		state = red.Render("○ Reconnecting to " + s.link.name + "…")
	case s.opening && !s.loaded:
		state = dim.Render("Opening…")
	case s.state == "running":
		state = "◐ Working" + dim.Render(elapsed(s.turnStartedAt))
	case s.state == "waitingOnPerson" && len(s.requests) > 0:
		// The box below says so.
	case s.state == "waitingOnPerson":
		state = yellow.Render("◆ Needs you") + dim.Render(elapsed(s.turnStartedAt))
	case s.state == "heldByTerminal":
		state = dim.Render("In a terminal." + s.takeOverHint())
	case s.failure != nil:
		state = red.Render("✗ The turn failed: " + s.failure.Message.line())
	}
	if s.loading {
		state = strings.TrimSpace(state + dim.Render("  Loading earlier messages…"))
	}
	if s.queued > 0 {
		state += dim.Render("  " + counted(s.queued, "prompt", "prompts") + " queued")
	}
	if s.background > 0 {
		state += dim.Render("  " + counted(s.background, "background task", "background tasks"))
	}
	right := ""
	if s.notice != "" {
		right = dim.Render(cut(s.notice, width))
		if s.isProblem {
			right = red.Render(cut(s.notice, width))
		}
	} else if !s.view.following {
		right = dim.Render("↓ more below")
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
	for i := range left {
		left[i] = dim.Render(left[i])
	}
	if s.size > 0 {
		percent := s.used * 100 / s.size
		style := dim
		if percent >= 80 {
			style = yellow
		}
		left = append(left, style.Render(fmt.Sprintf("%d%% of context used", percent)))
	}
	place := s.link.name + " " + shortPath(s.summary.Cwd.line())
	return spread(strings.Join(left, dim.Render(" · ")), dim.Render(cut(place, width/2)), width)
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
		return "↑↓ move · ⏎ expand · y copy · Tab prompt · ^G help"
	case len(s.prompt.matching()) > 0:
		return "↑↓ choose · Tab complete · Esc hide"
	case len(s.requests) > 0:
		return "Tab answer · ⏎ send · ^N next tab · ^G help"
	}
	if !s.prompt.isEmpty() {
		return "⏎ send · ^J new line · ^C clear · ^Y copy · ^S model · ^G help"
	}
	return "⏎ send · ⇧Tab mode · ^S model · Tab transcript · ^N next tab · ^G help"
}

// widestText keeps lines short enough to read in a wide terminal. The rest is left as margin on
// both sides.
const widestText = 100

func (s *session) draw(width, height int) block {
	column := min(width, widestText+boxWidth)
	margin := (width - column) / 2

	var bottom block
	if s.panel != nil {
		bottom = s.panel.view(column-boxWidth, max(height/2, 6)).boxed(column, roleAccent)
	} else {
		if len(s.requests) > 0 {
			bottom = s.drawRequest(column, height)
		}
		if s.focus != onRequest || len(s.requests) == 0 {
			bottom.stack(s.prompt.view(column, s.focus == onComposer))
		}
	}
	bottom.add("  " + s.footer(column-boxWidth))

	v := s.view
	// The bar has the terminal's last column, which the text only comes near in a narrow one.
	v.width, v.height = column-boxWidth, max(height-len(bottom.rows)-2, 1)
	rows := v.view()
	above, _, total := v.extent(v.shown())
	if s.seeking != nil {
		above = int(*s.seeking * float64(total))
	}
	if !v.isWhole() {
		above = max(above, 1)
	}
	p := &pane{
		name: "transcript", x: margin, width: column - barWidth, height: v.height, content: v,
		barX: width - 1, top: above, total: total, scrollTo: s.scrollTo, scroll: s.scroll,
	}
	bar := p.bar()
	out := block{panes: []*pane{p}}
	for y, text := range rows {
		out.add(withBar(strings.Repeat(" ", margin)+text, bar, y, width))
	}
	out.add("", strings.Repeat(" ", margin+gutter)+s.status(column-boxWidth))
	out.stack(bottom.movedRight(margin))
	return out
}

func (s *session) drawRequest(width, height int) block {
	title := "Needs you"
	if n := len(s.requests); n > 1 {
		title = fmt.Sprintf("Needs you, 1 of %d", n)
	}
	out := blockOf(yellow.Bold(true).Render("◆ "+title) + dim.Render(elapsed(s.turnStartedAt)))
	if r, ok := s.requests[0].(*permissionRequest); ok {
		if tool := s.view.toolCallOf(r.subagent, r.details.ToolCall.ToolCallID); tool != nil {
			r.toolCall = tool.tool
		}
	}
	if s.focus == onRequest {
		out.stack(s.requests[0].view(width-boxWidth, max(height*3/5, 8)))
	} else {
		out.add(dim.Render("Press Tab to answer."))
	}
	return out.boxed(width, roleNeedsYou)
}
