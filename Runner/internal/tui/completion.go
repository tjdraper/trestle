package tui

import (
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// mentionAfter is how long typing rests before the session's runner is asked for files.
const mentionAfter = 60 * time.Millisecond

// completion is a slash command, or a file to mention, in the list above the prompt.
type completion struct {
	title, detail string
	// insert goes in the prompt.
	insert string
	// path is the file's, from the session's folder, or empty for a command.
	path string
}

// completer is what the prompt can be completed with.
type completer struct {
	commands []slashCommand
	// mention is what's typed after an @, while the cursor is on it.
	mention *mention
	found   []completion
	// searches counts the searches, so an answer to an earlier one is told apart.
	searches int
	// find asks for the files matching a query.
	find func(query string, search int) tea.Cmd
	// mentions are the paths chosen from the list. Only these are sent as links to their files.
	mentions map[string]bool

	cursor int
	// hidden hides the commands until the text changes, and hiddenAt the files for one mention.
	hidden   bool
	hiddenAt *spot
	listed   scroller
}

type mention struct {
	at    spot
	query string
}

type foundFile struct {
	Path   string `json:"path"`
	Folder bool   `json:"folder"`
}

type mentionDue struct {
	session *session
	query   string
	search  int
}

type filesFound struct {
	session *session
	search  int
	files   []foundFile
}

// findFiles asks the session's runner, whose files they are, for those matching a mention.
func (s *session) findFiles(query string, search int) tea.Cmd {
	return tea.Tick(mentionAfter, func(time.Time) tea.Msg { return mentionDue{s, query, search} })
}

func (s *session) askForFiles(msg mentionDue) tea.Cmd {
	folder := string(s.summary.Cwd)
	if msg.search != s.prompt.searches || s.link.client == nil || folder == "" {
		return nil
	}
	type answer struct {
		Files []foundFile `json:"files"`
	}
	params := map[string]any{"path": folder, "query": msg.query}
	return call(s.link.client, "files/search", params, func(a answer, err error) tea.Msg {
		if err != nil {
			return nil
		}
		return filesFound{s, msg.search, a.Files}
	})
}

func (c *completer) tookFiles(msg filesFound) {
	if msg.search != c.searches || c.mention == nil {
		return
	}
	c.found, c.cursor, c.listed = nil, 0, scroller{}
	for _, f := range msg.files {
		// A name that would print as something else can't be put in the prompt as it is.
		if f.Path == "" || string(clean(f.Path)) != f.Path {
			continue
		}
		one := completion{title: f.Path, insert: "@" + f.Path + " ", path: f.Path}
		if f.Folder {
			one.title, one.insert, one.detail = f.Path+"/", "@"+f.Path+"/", "folder"
		}
		c.found = append(c.found, one)
	}
}

// completions are what completes the prompt now.
func (c *composer) completions() []completion {
	if c.mention != nil {
		return c.found
	}
	var out []completion
	for _, cmd := range c.matching() {
		name := "/" + cmd.Name.line()
		out = append(out, completion{title: name, detail: cmd.Description.line(), insert: name + " "})
	}
	return out
}

// matching are the commands that complete what's typed, while it's only the start of one.
func (c *composer) matching() []slashCommand {
	typed, ok := strings.CutPrefix(c.area.Value(), "/")
	if !ok || c.hidden || strings.ContainsAny(typed, " \n") {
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

// followMention finds the @ the cursor is on, after a space or at the start of a line, and searches
// when what follows it has changed.
func (c *composer) followMention() tea.Cmd {
	var now *mention
	row, col := c.area.Line(), c.area.Column()
	lines := strings.Split(c.area.Value(), "\n")
	if row < len(lines) {
		before := []rune(lines[row])
		before = before[:min(col, len(before))]
		start := len(before)
		for start > 0 && !unicode.IsSpace(before[start-1]) {
			start--
		}
		if start < len(before) && before[start] == '@' {
			now = &mention{spot{row: row, col: start}, string(before[start+1:])}
		}
	}
	if now == nil {
		c.hiddenAt = nil
	} else if c.hiddenAt != nil && *c.hiddenAt == now.at {
		now = nil
	}
	was := c.mention
	c.mention = now
	switch {
	case now == nil:
		c.found = nil
		c.searches++
		return nil
	case was != nil && *was == *now:
		return nil
	case was == nil || was.at != now.at:
		c.found = nil
	}
	// The files found for the letters before stay until the new ones come, so the list doesn't blink.
	c.searches++
	if c.find == nil {
		return nil
	}
	return c.find(now.query, c.searches)
}

func (c *composer) complete(chosen completion) tea.Cmd {
	c.cursor, c.listed = 0, scroller{}
	if chosen.path == "" {
		c.area.SetValue(chosen.insert)
		c.area.MoveToEnd()
		return nil
	}
	if c.mentions == nil {
		c.mentions = map[string]bool{}
	}
	c.mentions[chosen.path] = true
	c.area.ClearSelection()
	for c.area.Line() == c.mention.at.row && c.area.Column() > c.mention.at.col {
		c.area, _ = c.area.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	return c.insert(chosen.insert)
}

// listKey chooses from the list, and reports whether the key was for it.
func (c *composer) listKey(name string) (bool, tea.Cmd) {
	all := c.completions()
	if len(all) == 0 {
		return false, nil
	}
	c.cursor = min(c.cursor, len(all)-1)
	switch name {
	case "up":
		c.cursor = max(c.cursor-1, 0)
		c.listed.reveal(c.cursor, c.cursor+1)
	case "down":
		c.cursor = min(c.cursor+1, len(all)-1)
		c.listed.reveal(c.cursor, c.cursor+1)
	case "tab", "enter":
		return true, c.complete(all[c.cursor])
	case "esc":
		if c.mention == nil {
			c.hidden = true
			break
		}
		at := c.mention.at
		c.hiddenAt = &at
		return true, c.followMention()
	default:
		return false, nil
	}
	return true, nil
}

func (c *composer) drawChoices(width int) block {
	all := c.completions()
	if len(all) == 0 {
		return block{}
	}
	inside := width - boxWidth
	c.cursor = min(c.cursor, len(all)-1)
	var rows []row
	for i, one := range all {
		title, detail := one.title, dim.Render(cut(one.detail, inside/2))
		if over := ansi.StringWidth(title) + ansi.StringWidth(detail) + 8 - inside; one.path != "" && over > 0 {
			// The end of a path says which file it is.
			title = ansi.TruncateLeft(title, over, "…")
		}
		rows = append(rows, listRow(title, detail, inside-barWidth, i == c.cursor))
	}
	out := c.listed.fitting("completions", rows, inside, choiceRows)
	for i, one := range all {
		if y := i - c.listed.top; y >= 0 && y < len(out.rows) {
			out.presses = append(out.presses, press{y: y, width: inside - barWidth, height: 1, do: func() tea.Cmd { return c.complete(one) }})
		}
	}
	return out.movedRight(2)
}

// promptBlocks is a prompt as ACP content. Each file chosen from the list becomes a link to it
// between the text around it, which the Claude adapter passes on as a mention of its own.
func promptBlocks(text string, mentions map[string]bool, folder string) []map[string]any {
	var blocks []map[string]any
	var pending strings.Builder
	flush := func() {
		if pending.Len() > 0 {
			blocks = append(blocks, map[string]any{"type": "text", "text": pending.String()})
			pending.Reset()
		}
	}
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		found, length := mentionAt(runes, i, mentions)
		if found == "" || folder == "" {
			pending.WriteRune(runes[i])
			continue
		}
		flush()
		address := url.URL{Scheme: "file", Path: path.Join(folder, found)}
		blocks = append(blocks, map[string]any{"type": "resource_link", "uri": address.String(), "name": found})
		i += length - 1
	}
	flush()
	return blocks
}

// mentionAt is the chosen file mentioned at a place in a text, and how many characters mention it. A
// folder's can end in a slash.
func mentionAt(text []rune, at int, mentions map[string]bool) (found string, length int) {
	if text[at] != '@' || at > 0 && !unicode.IsSpace(text[at-1]) {
		return "", 0
	}
	for m := range mentions {
		end := at + 1 + len([]rune(m))
		if len(m) <= len(found) || end > len(text) || string(text[at+1:end]) != m {
			continue
		}
		if end < len(text) && text[end] == '/' {
			end++
		}
		if end == len(text) || unicode.IsSpace(text[end]) {
			found, length = m, end-at
		}
	}
	return found, length
}
