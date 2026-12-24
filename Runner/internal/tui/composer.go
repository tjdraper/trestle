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

// composer is a session's prompt box, with its attachments and the slash commands a prompt can
// start with.
type composer struct {
	area     textarea.Model
	files    []string
	commands []slashCommand
	// cursor is the slash command Tab completes, and dismissed hides them until the text changes.
	cursor    int
	dismissed bool
}

func newComposer() composer {
	area := textarea.New()
	area.Prompt, area.ShowLineNumbers, area.EndOfBufferCharacter = "", false, ' '
	area.Placeholder = "Write a prompt, or / for commands"
	area.DynamicHeight, area.MinHeight, area.MaxHeight = true, 1, composerRows
	area.MaxContentHeight = 100_000
	area.CharLimit = 0
	area.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("shift+enter", "alt+enter", "ctrl+j"))
	state := textarea.StyleState{Placeholder: faint, Selection: plain.Reverse(true)}
	area.SetStyles(textarea.Styles{Focused: state, Blurred: state, Cursor: textarea.CursorStyle{Color: lipgloss.NoColor{}}})
	area.Focus()
	return composer{area: area}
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
			return nil
		case "down":
			c.cursor = min(c.cursor+1, len(commands)-1)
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
		c.dismissed, c.cursor = false, 0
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

func (c *composer) clear() {
	c.area.Reset()
	c.files = nil
}

func (c *composer) view(width int, focused bool) string {
	var out []string
	if commands := c.matching(); focused && len(commands) > 0 {
		at := min(c.cursor, len(commands)-1)
		start := max(at-commandRows+1, 0)
		for i := start; i < len(commands) && i < start+commandRows; i++ {
			name, detail := " /"+commands[i].Name.line(), commands[i].Description.line()
			if i == at {
				out = append(out, chosenRow(name, detail+" ", width))
			} else {
				out = append(out, spread(name, faint.Render(cut(detail, width*3/5))+" ", width))
			}
		}
	}
	if focused {
		c.area.Focus()
	} else {
		c.area.Blur()
	}
	c.area.SetWidth(max(width-4, 10))
	inside := c.area.View()
	if len(c.files) > 0 {
		var chips []string
		for _, f := range c.files {
			chips = append(chips, button.Render("⎘ "+cut(clean(filepath.Base(f)).line(), 40)))
		}
		inside = wrapped(strings.Join(chips, " "), width-4) + "\n" + inside
	}
	border := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).Width(width)
	if focused {
		border = border.BorderForeground(lipgloss.Blue)
	} else {
		border = border.BorderForeground(lipgloss.BrightBlack)
	}
	return strings.Join(append(out, border.Render(inside)), "\n")
}

// newKey is a prompt's idempotency key, which keeps a prompt sent again after a dropped connection
// from running twice (spec §9, Sending).
func newKey() string { return rand.Text() }
