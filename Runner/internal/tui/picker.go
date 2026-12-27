package tui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// panel takes the keys while it's open at the bottom of the screen.
type panel interface {
	// key handles a key, and reports whether the panel is finished with.
	key(msg tea.KeyPressMsg) (done bool, cmd tea.Cmd)
	paste(text string) tea.Cmd
	view(width, height int) block
	hints() string
}

// newInput is a one-line text field in the terminal's own colors, with a steady cursor.
func newInput(placeholder string) textinput.Model {
	input := textinput.New()
	input.Prompt, input.Placeholder = "", placeholder
	state := textinput.StyleState{Text: plain, Placeholder: dim, Suggestion: dim, Prompt: plain}
	input.SetStyles(textinput.Styles{Focused: state, Blurred: state, Cursor: textinput.CursorStyle{Color: lipgloss.NoColor{}}})
	input.Focus()
	return input
}

type pickerRow struct {
	title  string
	detail string
	marked bool
	pick   func() tea.Cmd
	// fill is text the row puts in the box instead of being picked, such as a folder's path to go on
	// from.
	fill string
}

// picker chooses one of a list's rows, narrowed by typing.
type picker struct {
	title string
	// about is said under the title, such as the whole of a link's address.
	about  string
	input  textinput.Model
	rows   []pickerRow
	cursor int
	// extra are rows for what's typed, such as a folder's path, shown whether or not they match it.
	extra []pickerRow
	// live gives the rows afresh each time, for a picker that stays open while they change.
	live func() []pickerRow
	// says replaces the usual hints.
	says string
	// typed runs after each change to what's typed.
	typed func(text string) tea.Cmd
	// hidesRows is whether what's typed leaves only the extra rows.
	hidesRows func(text string) bool
	scrolled  scroller
}

func newPicker(title, placeholder string, rows []pickerRow) *picker {
	p := &picker{title: title, input: newInput(placeholder), rows: rows}
	for i, r := range rows {
		if r.marked {
			p.cursor = i
		}
	}
	p.reveal()
	return p
}

func (p *picker) reveal() { p.scrolled.reveal(p.cursor, p.cursor+1) }

func (p *picker) matching() []pickerRow {
	if p.hidesRows != nil && p.hidesRows(p.input.Value()) {
		return p.extra
	}
	if p.live != nil {
		p.rows = p.live()
	}
	words := strings.Fields(strings.ToLower(p.input.Value()))
	var out []pickerRow
	for _, r := range p.rows {
		text, all := strings.ToLower(r.title+" "+r.detail), true
		for _, w := range words {
			all = all && strings.Contains(text, w)
		}
		if all {
			out = append(out, r)
		}
	}
	return append(out, p.extra...)
}

func (p *picker) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	rows := p.matching()
	switch msg.String() {
	case "esc":
		return true, nil
	case "enter", "tab":
		switch {
		case p.cursor >= len(rows):
		case rows[p.cursor].fill != "":
			return false, p.fill(rows[p.cursor].fill)
		case msg.String() == "enter":
			return true, rows[p.cursor].pick()
		}
		return false, nil
	case "up", "ctrl+p":
		p.cursor = max(p.cursor-1, 0)
		p.reveal()
		return false, nil
	case "down", "ctrl+n":
		p.cursor = min(p.cursor+1, max(len(rows)-1, 0))
		p.reveal()
		return false, nil
	}
	return false, p.edit(msg)
}

func (p *picker) paste(text string) tea.Cmd { return p.edit(tea.PasteMsg{Content: text}) }

func (p *picker) edit(msg tea.Msg) tea.Cmd {
	before := p.input.Value()
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	if p.input.Value() == before {
		return cmd
	}
	return tea.Batch(cmd, p.changed())
}

func (p *picker) changed() tea.Cmd {
	p.cursor = 0
	p.reveal()
	if p.typed == nil {
		return nil
	}
	return p.typed(p.input.Value())
}

// fill puts text in the box, as if it had been typed.
func (p *picker) fill(text string) tea.Cmd {
	p.input.SetValue(text)
	p.input.CursorEnd()
	return p.changed()
}

func (p *picker) hints() string {
	if p.says != "" {
		return p.says
	}
	if rows := p.matching(); p.cursor < len(rows) && rows[p.cursor].fill != "" {
		return "type a path · ↑↓ choose · ⏎ fill in · Esc back"
	}
	return "type to narrow · ↑↓ choose · ⏎ pick · Esc back"
}

func (p *picker) view(width, height int) block {
	p.input.SetWidth(max(width-lipgloss.Width(p.title)-4, 10))
	out := blockOf(bold.Render(p.title) + "  " + p.input.View())
	if p.about != "" {
		out.add(rowTexts(words(dim, p.about, width))...)
	}
	out.add("")
	inside := width - barWidth
	var rows []row
	for i, r := range p.matching() {
		mark := "  "
		if r.marked {
			mark = "✓ "
		}
		rows = append(rows, listRow(mark+r.title, dim.Render(cut(r.detail, inside/2)), inside, i == p.cursor))
	}
	if len(rows) == 0 {
		rows = []row{textRow(dim.Render("  Nothing matches."))}
	}
	out.stack(p.scrolled.fitting("picker", rows, width, height-len(out.rows)))
	return out
}

// rowPadding is the space at each end of a list's rows.
const rowPadding = 2

// listRow is a row of a list, on a fill when it's the one chosen.
func listRow(left, right string, width int, chosen bool) row {
	inside := width - 2*rowPadding
	r := prefixed([]row{textRow(spread(left, right, inside))}, "  ", "")[0]
	if chosen {
		// The fill starts and ends halfway into a cell, in line with the tabs' and filters'.
		edge := textIn(fillChosen)
		r.text = edge.Render(edgeStart) + onFill(" "+r.text[rowPadding:]+" ", fillChosen, width-2) + edge.Render(edgeEnd)
	}
	return r
}

// confirmation asks a yes-or-no question, answered only by typing y or n.
type confirmation struct {
	question string
	yes      func() tea.Cmd
	no       func()
}

func (c *confirmation) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		return true, c.yes()
	case "n", "N", "esc":
		if c.no != nil {
			c.no()
		}
		return true, nil
	}
	return false, nil
}

func (c *confirmation) paste(string) tea.Cmd { return nil }
func (c *confirmation) hints() string        { return "y yes · n no" }

func (c *confirmation) view(width, _ int) block {
	out := blockOf(rowTexts(words(plain, c.question, width))...)
	out.add("", yesOrNo())
	return out
}

// textPrompt asks for a line of text.
type textPrompt struct {
	title string
	input textinput.Model
	enter func(text string) tea.Cmd
	// allowsEmpty is for an answer that can be nothing at all.
	allowsEmpty bool
}

func (t *textPrompt) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return true, nil
	case "enter":
		text := strings.TrimSpace(t.input.Value())
		if text == "" && !t.allowsEmpty {
			return false, nil
		}
		return true, t.enter(text)
	}
	var cmd tea.Cmd
	t.input, cmd = t.input.Update(msg)
	return false, cmd
}

func (t *textPrompt) paste(text string) tea.Cmd {
	t.input, _ = t.input.Update(tea.PasteMsg{Content: text})
	return nil
}

func (t *textPrompt) hints() string { return "⏎ done · Esc back" }

func (t *textPrompt) view(width, _ int) block {
	t.input.SetWidth(max(width-1, 10))
	out := blockOf(rowTexts(words(bold, t.title, width))...)
	out.add("", t.input.View())
	return out
}
