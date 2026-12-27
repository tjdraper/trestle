package tui

import (
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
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

// status is what's between the transcript and the prompt box: one row, unless there's more to say than
// fits in it.
func (s *session) status(width int) block {
	var out block
	state := ""
	switch {
	case s.draft != nil && s.draft.starting:
		state = "◐ Starting…"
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
	case s.isImported():
		state = dim.Render("Imported from " + s.summary.ImportedFrom.line() + ", to read and search. It can’t go on here.")
	case s.failure != nil:
		state = red.Render("✗ The turn failed: " + s.failure.Message.line())
	}
	if s.busy() && s.link.client != nil {
		if state != "" {
			state += "  "
		}
		stop := button("Stop (Esc Esc)")
		out.presses = []press{{x: ansi.StringWidth(state), width: ansi.StringWidth(stop), height: 1, do: s.stop}}
		state += stop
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
		style := dim
		if s.isProblem {
			style = red
		}
		if room := width - ansi.StringWidth(state); ansi.StringWidth(s.notice)+4 > room {
			if state != "" {
				out.add(padded(state, width))
			}
			out.add(rowTexts(words(style, s.notice, width))...)
			return out
		}
		right = style.Render(s.notice)
	} else if !s.view.following {
		right = dim.Render("↓ more below")
	}
	if state == "" {
		out.add(padded(right, width))
		return out
	}
	out.add(spread(state, right, width))
	return out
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
	case s.isImported():
		return strings.Replace(s.transcriptHints(), "Tab prompt · ", "", 1)
	case s.focus == onRequest && len(s.requests) > 0:
		return s.requests[0].hints() + " · Tab transcript"
	case s.focus == onTranscript && s.draft != nil:
		return "↑↓ move · ⏎ change · Tab prompt · ^G help"
	case s.focus == onTranscript:
		return s.transcriptHints()
	case len(s.prompt.completions()) > 0:
		return "↑↓ choose · Tab complete · Esc hide"
	case s.prompt.chosen >= 0:
		return "↑↓ choose · ⌫ remove · Esc prompt"
	case len(s.requests) > 0:
		return "Tab answer · ⏎ send · ^N next tab · ^G help"
	}
	if s.prompt.isInFence() {
		return "⏎ new line · ``` end the code, then ⏎ sends · ^C clear · ^G help"
	}
	if s.suggested() != "" {
		return "Tab use the suggestion · ⇧Tab mode · ^S model · ^N next tab · ^G help"
	}
	if s.draft != nil {
		return "⏎ start · Tab choices · ⇧Tab mode · ^S model · ^N next tab · ^G help"
	}
	if !s.prompt.isEmpty() {
		return "⏎ send · ^J new line · ^C clear · ^Y copy · ^S model · ^G help"
	}
	return "⏎ send · ⇧Tab mode · ^S model · Tab transcript · ^N next tab · ^G help"
}

func (s *session) transcriptHints() string {
	does := "⏎ expand · o open"
	if it := s.view.selectedItem(); it != nil && !it.expands() {
		does = "⏎ open"
	}
	return "↑↓ move · " + does + " · y copy · Tab prompt · ^G help"
}

// widestText keeps lines short enough to read in a wide terminal. The rest is left as margin on
// both sides.
const widestText = 100

func (s *session) draw(width, height int) block {
	column := min(width, widestText+boxWidth)
	margin := (width - column) / 2

	s.prompt.area.Placeholder = promptHint
	if text := s.suggested(); text != "" {
		s.prompt.area.Placeholder = cut(clean(text).line(), column-boxWidth-barWidth)
	}
	var bottom block
	if s.panel != nil {
		bottom = s.panel.view(column-boxWidth, max(height/2, 6)).boxed(column, roleAccent)
	} else {
		if len(s.requests) > 0 {
			bottom = s.drawRequest(column, height)
		}
		if !s.isImported() && (s.focus != onRequest || len(s.requests) == 0) {
			bottom.stack(s.prompt.view(column, s.focus == onComposer))
		}
	}
	bottom.add("  " + s.footer(column-boxWidth))

	status := s.status(column - boxWidth).movedRight(gutter)
	downloads := s.drawDownloads(column - boxWidth).movedRight(gutter)
	above := max(height-len(bottom.rows)-1-len(status.rows)-len(downloads.rows), 1)
	if s.draft != nil {
		out := s.drawDraft(column-boxWidth, above).movedRight(gutter)
		out.add("")
		out.stack(status)
		out.stack(bottom)
		return out.movedRight(margin)
	}

	v := s.view
	// The bar has the terminal's last column, which the text only comes near in a narrow one.
	v.width, v.height = column-boxWidth, above
	rows := v.view()
	hidden, _, total := v.extent(v.shown())
	if s.seeking != nil {
		hidden = int(*s.seeking * float64(total))
	}
	if !v.isWhole() {
		hidden = max(hidden, 1)
	}
	p := &pane{
		name: "transcript", x: margin, width: column - barWidth, height: v.height, content: v,
		barX: width - 1, top: hidden, total: total, scrollTo: s.scrollTo, scroll: s.scroll,
	}
	bar := p.bar()
	out := block{panes: []*pane{p}}
	for y, text := range rows {
		out.add(withBar(strings.Repeat(" ", margin)+text, bar, y, width))
	}
	for _, placed := range v.placed {
		placed.x += margin
		placed.clip = image.Rect(0, 0, width, v.height)
		out.pictures = append(out.pictures, placed)
	}
	out.add("")
	out.stack(downloads.movedRight(margin))
	out.stack(status.movedRight(margin))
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
