package tui

import (
	"crypto/rand"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// composerRows is how tall the prompt box grows before it scrolls.
const composerRows = 10

// choiceRows is how many slash commands or files show at once.
const choiceRows = 6

// fileRows is how many attachments show at once.
const fileRows = 4

const promptHint = "Write a prompt, / for commands, or @ for files"

// composer is a session's prompt box, with its attachments and what completes a prompt.
type composer struct {
	completer
	area  textarea.Model
	files []*attachment
	// chosen is the attachment the keyboard is on, or -1 when it's in the prompt.
	chosen int
	filed  scroller
	// filesSeen is how many attachments were last drawn, to scroll to one just added.
	filesSeen int
	// asideText and asideFiles are the prompt last cleared.
	asideText  string
	asideFiles []*attachment
	// whole is the prompt in a box as tall as it is, which is how tall that is.
	whole textarea.Model
}

func newComposer() composer {
	area := textarea.New()
	area.Prompt, area.ShowLineNumbers, area.EndOfBufferCharacter = "", false, ' '
	area.Placeholder = promptHint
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
	return composer{area: area, whole: whole, chosen: -1}
}

func (c *composer) isEmpty() bool {
	return strings.TrimSpace(c.area.Value()) == "" && len(c.files) == 0
}

func (c *composer) key(msg tea.KeyPressMsg) tea.Cmd {
	name := msg.String()
	if used, cmd := c.listKey(name); used {
		return cmd
	}
	if c.attachmentKey(name) {
		return nil
	}
	if name == "backspace" && c.area.Value() == "" && len(c.files) > 0 {
		c.detach(len(c.files) - 1)
		return nil
	}
	return c.update(msg)
}

// takes is whether Tab, Return, and Escape are for the list or the attachments now.
func (c *composer) takes() bool { return len(c.completions()) > 0 || c.chosen >= 0 }

func (c *composer) update(msg tea.Msg) tea.Cmd {
	before := c.area.Value()
	var cmd tea.Cmd
	c.area, cmd = c.area.Update(msg)
	if c.area.Value() != before {
		c.hidden, c.cursor, c.listed = false, 0, scroller{}
	}
	return tea.Batch(cmd, c.followMention())
}

func (c *composer) insert(text string) tea.Cmd {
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
	c.files, c.chosen = nil, -1
	c.followMention()
}

func (c *composer) view(width int, focused bool) block {
	var out block
	if focused {
		out = c.drawChoices(width)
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
	inside.stack(c.box(width-boxWidth, focused && c.chosen < 0))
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
		if len(c.files) > c.filesSeen {
			c.filed.reveal(len(c.files)-1, len(c.files))
		}
		c.filesSeen = len(c.files)
	}
	out := blockOf(dim.Render(counted(len(c.files), "attachment", "attachments")))
	remove := button("✕")
	inside := width - barWidth
	var rows []row
	for i, f := range c.files {
		right := dim.Render(cut(f.detail(), inside/2)) + " " + remove
		rows = append(rows, listRow(clean(f.name).line(), right, inside, i == c.chosen))
	}
	list := c.filed.fitting("attachments", rows, width, fileRows)
	for i, f := range c.files {
		y := i - c.filed.top
		if y < 0 || y >= len(list.rows) {
			continue
		}
		x := inside - rowPadding - ansi.StringWidth(remove)
		list.presses = append(
			list.presses,
			press{y: y, width: x, height: 1, do: func() tea.Cmd { c.choose(i); return nil }},
			press{x: x, y: y, width: ansi.StringWidth(remove), height: 1, do: func() tea.Cmd {
				if at := slices.Index(c.files, f); at >= 0 {
					c.detach(at)
				}
				return nil
			}},
		)
	}
	out.stack(list)
	return out
}

// box is where the prompt is typed. Scrolling it moves its cursor, which it always keeps in view.
func (c *composer) box(width int, focused bool) block {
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
	for y, text := range c.drawPrompt(focused) {
		if y < p.height {
			out.add(withBar(text, bar, y, width))
		}
	}
	return out
}

// newKey is a prompt's idempotency key, which keeps a prompt sent again after a dropped connection
// from running twice (spec §9, Sending).
func newKey() string { return rand.Text() }
