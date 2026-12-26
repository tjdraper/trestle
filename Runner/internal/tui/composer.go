package tui

import (
	"crypto/rand"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// composerRows is how tall the prompt box grows before it scrolls.
const composerRows = 10

// commandRows is how many slash commands show at once.
const commandRows = 6

// fileRows is how many attachments show at once.
const fileRows = 4

// composer is a session's prompt box, with its attachments and the slash commands a prompt can
// start with.
type composer struct {
	area     textarea.Model
	files    []string
	commands []slashCommand
	// cursor is the slash command Tab completes, and dismissed hides them until the text changes.
	cursor    int
	dismissed bool
	listed    scroller
	filed     scroller
	// filesSeen is how many attachments were last drawn, to scroll to one just added.
	filesSeen int
	// asideText and asideFiles are the prompt last cleared.
	asideText  string
	asideFiles []string
	// whole is the prompt in a box as tall as it is, which is how tall that is.
	whole textarea.Model
}

func newComposer() composer {
	area := textarea.New()
	area.Prompt, area.ShowLineNumbers, area.EndOfBufferCharacter = "", false, ' '
	area.Placeholder = "Write a prompt, or / for commands"
	area.DynamicHeight, area.MinHeight, area.MaxHeight = true, 1, composerRows
	area.MaxContentHeight = 100_000
	area.CharLimit = 0
	area.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("shift+enter", "alt+enter", "ctrl+j"))
	state := textarea.StyleState{Placeholder: dim, Selection: plain.Background(fillSelected.color())}
	area.SetStyles(textarea.Styles{Focused: state, Blurred: state, Cursor: textarea.CursorStyle{Color: lipgloss.NoColor{}}})
	area.Focus()
	whole := textarea.New()
	whole.Prompt, whole.ShowLineNumbers = "", false
	whole.DynamicHeight, whole.MinHeight, whole.MaxHeight, whole.MaxContentHeight, whole.CharLimit = true, 1, 100_000, 100_000, 0
	return composer{area: area, whole: whole}
}

func (c *composer) isEmpty() bool {
	return strings.TrimSpace(c.area.Value()) == "" && len(c.files) == 0
}

// matching are the commands that complete what's typed, while it's only the start of one.
func (c *composer) matching() []slashCommand {
	typed, ok := strings.CutPrefix(c.area.Value(), "/")
	if !ok || c.dismissed || strings.ContainsAny(typed, " \n") {
		return nil
	}
	typed = strings.ToLower(typed)
	var starts, holds []slashCommand
	for _, cmd := range c.commands {
		switch name := strings.ToLower(string(cmd.Name)); {
		case strings.HasPrefix(name, typed):
			starts = append(starts, cmd)
		case strings.Contains(name, typed):
			holds = append(holds, cmd)
		}
	}
	all := slices.Concat(starts, holds)
	if len(all) == 1 && strings.EqualFold(string(all[0].Name), typed) {
		return nil
	}
	return all
}

func (c *composer) complete(cmd slashCommand) {
	c.area.SetValue("/" + cmd.Name.line() + " ")
	c.area.MoveToEnd()
	c.cursor = 0
}

func (c *composer) key(msg tea.KeyPressMsg) tea.Cmd {
	if commands := c.matching(); len(commands) > 0 {
		c.cursor = min(c.cursor, len(commands)-1)
		switch msg.String() {
		case "up":
			c.cursor = max(c.cursor-1, 0)
			c.listed.reveal(c.cursor, c.cursor+1)
			return nil
		case "down":
			c.cursor = min(c.cursor+1, len(commands)-1)
			c.listed.reveal(c.cursor, c.cursor+1)
			return nil
		case "tab", "enter":
			c.complete(commands[c.cursor])
			return nil
		case "esc":
			c.dismissed = true
			return nil
		}
	}
	if msg.String() == "backspace" && c.area.Value() == "" && len(c.files) > 0 {
		c.files = c.files[:len(c.files)-1]
		return nil
	}
	return c.update(msg)
}

func (c *composer) update(msg tea.Msg) tea.Cmd {
	before := c.area.Value()
	var cmd tea.Cmd
	c.area, cmd = c.area.Update(msg)
	if c.area.Value() != before {
		c.dismissed, c.cursor, c.listed = false, 0, scroller{}
	}
	return cmd
}

// paste takes pasted text, or attaches the file when the text is only a file's path, as a terminal
// pastes a file dropped on it.
func (c *composer) paste(text string) tea.Cmd {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(strings.TrimLeft(trimmed, `'"`), "/") && !strings.Contains(trimmed, "\n") {
		if path, ok := attachable(trimmed); ok {
			c.files = append(c.files, path)
			return nil
		}
	}
	return c.update(tea.PasteMsg{Content: strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")})
}

// putAside clears the prompt for the person, keeping it to bring back.
func (c *composer) putAside() {
	c.asideText, c.asideFiles = c.area.Value(), c.files
	c.clear()
}

func (c *composer) bringBack() bool {
	if !c.isEmpty() || c.asideText == "" && len(c.asideFiles) == 0 {
		return false
	}
	c.area.SetValue(c.asideText)
	c.area.MoveToEnd()
	c.files = c.asideFiles
	c.asideText, c.asideFiles = "", nil
	return true
}

func (c *composer) clear() {
	c.area.Reset()
	c.files = nil
}

func (c *composer) view(width int, focused bool) block {
	var out block
	if commands := c.matching(); focused && len(commands) > 0 {
		inside := width - boxWidth
		var rows []row
		for i, cmd := range commands {
			detail := dim.Render(cut(cmd.Description.line(), inside/2))
			rows = append(rows, listRow("/"+cmd.Name.line(), detail, inside-barWidth, i == min(c.cursor, len(commands)-1)))
		}
		out = c.listed.fitting("commands", rows, inside, commandRows).movedRight(2)
	}
	if focused {
		c.area.Focus()
	} else {
		c.area.Blur()
	}
	var inside block
	if len(c.files) > 0 {
		inside.stack(c.attached(width - boxWidth))
		inside.add("")
	}
	inside.stack(c.box(width - boxWidth))
	border := roleLine
	if focused {
		border = roleAccent
	}
	out.stack(inside.boxed(width, border))
	return out
}

// attached lists the attachments, each on a row of its own, after how many there are.
func (c *composer) attached(width int) block {
	if len(c.files) != c.filesSeen {
		c.filesSeen = len(c.files)
		c.filed.reveal(len(c.files)-1, len(c.files))
	}
	out := blockOf(dim.Render(counted(len(c.files), "attachment", "attachments")))
	var rows []row
	for _, f := range c.files {
		rows = append(rows, marked(dim.Render("⎘")+" ", []row{textRow(cut(clean(filepath.Base(f)).line(), width-barWidth-2))})...)
	}
	out.stack(c.filed.fitting("attachments", rows, width, fileRows))
	return out
}

// box is where the prompt is typed. Scrolling it moves its cursor, which it always keeps in view.
func (c *composer) box(width int) block {
	c.area.SetWidth(width - barWidth)
	if text := c.area.Value(); c.whole.Value() != text || c.whole.Width() != c.area.Width() {
		c.whole.SetWidth(width - barWidth)
		c.whole.SetValue(text)
	}
	p := &pane{
		name: "prompt", width: width - barWidth, height: c.area.Height(), barX: width - 1,
		top: c.area.ScrollYOffset(), total: c.whole.Height(), box: c,
	}
	p.scrollTo = func(top int) tea.Cmd {
		from := c.area.ScrollYOffset()
		to := top - from
		if top > from {
			to += c.area.Height() - 1
		}
		// A drag past the edge moves the cursor itself, along with what it selects.
		if !c.area.HasSelection() {
			c.area.BeginSelection(0, to)
			c.area.ClearSelection()
		}
		c.area, _ = c.area.Update(nil)
		return nil
	}
	out := block{panes: []*pane{p}}
	bar := p.bar()
	for y, text := range strings.Split(c.area.View(), "\n") {
		if y < p.height {
			out.add(withBar(text, bar, y, width))
		}
	}
	return out
}

// newKey is a prompt's idempotency key, which keeps a prompt sent again after a dropped connection
// from running twice (spec §9, Sending).
func newKey() string { return rand.Text() }
