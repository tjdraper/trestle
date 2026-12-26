package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

// elements draws a transcript's items as text.
type elements struct {
	// folder is where the session runs, left out of the paths in its tool calls' titles.
	folder string
	// around is the app's part of drawing, or nil before it's open there.
	around *around
	// pictures are those met so far, by what they are.
	pictures map[string]*picture
	// watching is what the item being drawn depends on besides itself.
	watching []func() string
}

// failedOutput is how many lines of a failed tool's output show without expanding it.
const failedOutput = 8

var toolKinds = map[string]string{
	"read": "Read", "edit": "Edit", "delete": "Delete", "move": "Move", "search": "Search",
	"execute": "Run", "think": "Think", "fetch": "Fetch", "switch_mode": "Mode",
}

// draw is an item's rows at a width, with more of them when expanded.
func (e *elements) draw(it *item, width int, expanded bool) []row {
	if it.subagent != "" {
		bar := hairline.Render("┊") + " "
		return prefixed(e.drawKind(it, width-2, expanded), bar, bar)
	}
	return e.drawKind(it, width, expanded)
}

func (e *elements) drawKind(it *item, width int, expanded bool) []row {
	switch it.kind {
	case itemMessage:
		return e.message(it, width)
	case itemThought:
		if expanded {
			return append([]row{decoration(dim.Render("∴ Thinking"))}, marked("  ", words(dim, it.plainText(), width-2))...)
		}
		return []row{textRow(dim.Render(cut("∴ "+cleanText(it.plainText()).line(), width)))}
	case itemTool:
		return e.toolCall(it, width, expanded)
	case itemPlan:
		return e.planEntries(it, width)
	case itemNote:
		style := map[string]lipgloss.Style{"warning": yellow, "error": red}
		if s, ok := style[it.tone]; ok {
			return marked(s.Render("!")+" ", words(s, string(it.title), width-2))
		}
		return marked(dim.Render("·")+" ", words(dim, string(it.title), width-2))
	case itemCompaction:
		return e.compaction(it, width, expanded)
	case itemSubagent:
		title := it.title.line()
		if title != "" {
			title = "“" + title + "” "
		}
		return marked(dim.Render("↳")+" ", words(dim, "Subagent "+title+strings.ReplaceAll(it.status, "_", " "), width-2))
	case itemPermission:
		return permissionRecord(it, width)
	case itemForm:
		return formRecord(it, width)
	case itemUnknown:
		return e.unknown(it.title, it.unknown, width)
	}
	return nil
}

func (e *elements) message(it *item, width int) []row {
	var out []row
	for i := range it.parts {
		if p := &it.parts[i]; p.block == nil {
			out = append(out, e.markdown(string(p.text), width, it.fromUser)...)
		} else {
			out = append(out, e.block(p.block, width)...)
		}
	}
	return out
}

func (e *elements) block(b *contentBlock, width int) []row {
	quiet := func(text string) []row { return []row{textRow(dim.Render(cut(text, width)))} }
	switch b.Type {
	case "text":
		return words(plain, string(b.Text), width)
	case "image":
		if p := e.pictureOf(b); p != nil {
			return e.picture(p, width)
		}
		facts := []string{"Image"}
		if t := b.Meta.Trestle; t.Size > 0 {
			if t.Width > 0 {
				facts = append(facts, fmt.Sprintf("%d × %d", t.Width, t.Height))
			}
			facts = append(facts, fileSize(t.Size))
		}
		return quiet("▣ " + strings.Join(facts, ", "))
	case "resource_link":
		name := b.Name.line()
		if name == "" {
			name = b.URI.line()
		}
		if to := targetOf([]byte(b.URI)); to != nil {
			r := textRow(button(cut("⎘ "+name, width-2)))
			r.targets = []placedTarget{{0, r.to, to}}
			return []row{r}
		}
		return quiet("⎘ " + name)
	case "resource":
		if b.Resource != nil {
			return quiet("⎘ " + b.Resource.URI.line())
		}
	}
	return e.unknown(clean(b.Type), b.raw, width)
}

// unknown is the plain element for content this version doesn't know: its kind and its JSON.
func (e *elements) unknown(kind cleanText, raw json.RawMessage, width int) []row {
	name := strings.ReplaceAll(kind.line(), "`", "'")
	return (*elements)(nil).markdown("Unknown content: `"+name+"`\n\n"+fenced("json", string(clean(prettyJSON(raw)))), width, false)
}

// fenced is a code block whose fence is longer than any in the code, so the code can't end it.
func fenced(language, code string) string {
	fence := "```"
	for strings.Contains(code, fence) {
		fence += "`"
	}
	return fence + language + "\n" + code + "\n" + fence
}

func prettyJSON(raw json.RawMessage) string {
	var out bytes.Buffer
	if json.Indent(&out, raw, "", "  ") != nil {
		return string(raw)
	}
	return out.String()
}

func toolMark(status string) string {
	switch status {
	case "completed":
		return dim.Render("✓")
	case "failed":
		return red.Render("✗")
	case "in_progress":
		return "◐"
	}
	return dim.Render("○")
}

func (e *elements) toolCall(it *item, width int, expanded bool) []row {
	if it.tool.name == askUserQuestion {
		return askedRecord(it, width)
	}
	title := withoutFolder(it.title.line(), e.folder)
	if title == "" {
		title = "Tool call"
	}
	// Claude's titles often start with the kind already, as "Edit main.go" does.
	kind := toolKinds[it.tool.kind]
	if rest, ok := strings.CutPrefix(title, kind+" "); ok && kind != "" {
		title = rest
	}
	head := dim.Render(title)
	if kind != "" {
		head = kind + " " + head
	}

	inside := width - 2
	added, removed, diffs := 0, 0, 0
	var body []row
	for _, c := range it.tool.content {
		switch c.Type {
		case "diff":
			rows, plus, minus := drawDiff(c, inside, e.folder)
			added, removed, diffs = added+plus, removed+minus, diffs+1
			body = append(body, rows...)
		case "content":
			switch {
			case c.Content == nil:
			case c.Content.Type == "text":
				if output := withoutFence(string(c.Content.Text)); strings.TrimSpace(output) != "" {
					body = append(body, onCode(flow([]span{{text: output, style: plain}}, inside-2, anywhere), "", inside)...)
				}
			default:
				body = append(body, e.block(c.Content, inside)...)
			}
		case "terminal":
			body = append(body, decoration(dim.Render("The harness shows this terminal's output.")))
		}
	}
	change := ""
	if diffs > 0 {
		change = "  " + green.Render(fmt.Sprintf("+%d", added)) + " " + red.Render(fmt.Sprintf("−%d", removed))
	}
	first := textRow(cut(head, width-2-lipgloss.Width(change)) + change)
	out := marked(toolMark(it.status)+" ", []row{first})

	if !expanded && it.status != "failed" {
		return out
	}
	if !expanded && len(body) > failedOutput {
		left := counted(len(body)-failedOutput, "more line", "more lines")
		body = append(body[:failedOutput:failedOutput], decoration(dim.Render("… "+left)))
	}
	if expanded {
		var facts []row
		if command := commandOf(it.tool.rawInput); command != "" && command != string(it.title) {
			facts = append(facts, drawCommand(command, inside)...)
		}
		if diffs == 0 {
			for _, l := range it.tool.locations {
				path := l.Path.line()
				where := path
				if l.Line != nil {
					where += fmt.Sprintf(":%d", *l.Line)
				}
				to := &target{kind: toFile, where: path}
				facts = append(facts, flow([]span{{where, dim.Underline(true), to}}, inside, atWords)...)
			}
		}
		body = append(facts, body...)
	}
	return append(out, marked("  ", body)...)
}

// drawCommand is a shell command in full.
func drawCommand(command string, width int) []row {
	rows := flow(highlighted(command, "bash"), width-4, anywhere)
	return onCode(marked(dim.Render("$")+" ", rows), "", width)
}

// withoutFolder shortens the paths in a title that are inside a folder. A Mac's /tmp and /var are
// links into /private, which tools name paths with.
func withoutFolder(title, folder string) string {
	if folder == "" {
		return title
	}
	for _, start := range []string{"/private" + folder + "/", folder + "/"} {
		title = strings.ReplaceAll(strings.TrimPrefix(title, start), " "+start, " ")
	}
	return title
}

// withoutFence takes off the code fence the Claude adapter puts around a tool's output.
func withoutFence(output string) string {
	output = strings.TrimRight(output, "\n")
	if first, rest, ok := strings.Cut(output, "\n"); ok && strings.HasPrefix(first, "```") {
		if inside, ok := strings.CutSuffix(rest, "```"); ok {
			return strings.TrimRight(inside, "\n")
		}
	}
	return output
}

func commandOf(rawInput json.RawMessage) string {
	var input struct {
		Command cleanText `json:"command"`
	}
	_ = json.Unmarshal(rawInput, &input)
	return string(input.Command)
}

func drawDiff(c toolContent, width int, folder string) (rows []row, added, removed int) {
	before, name := "", withoutFolder(c.Path.line(), folder)
	if c.OldText != nil {
		before = string(*c.OldText)
	} else {
		name += " (new file)"
	}
	lines, added, removed := diffLines(before, string(c.NewText))
	for _, l := range lines {
		style := dim
		switch l.sign {
		case '+':
			style = green
		case '-':
			style = red
		case 0:
			rows = append(rows, decoration("  "+dim.Render("⋯")))
			continue
		}
		rows = append(rows, prefixed(flow([]span{{text: l.text, style: style}}, width-4, anywhere), style.Render(string(l.sign))+" ", "  ")...)
	}
	return onCode(rows, name, width), added, removed
}

func (e *elements) planEntries(it *item, width int) []row {
	out := []row{textRow(bold.Render("Plan"))}
	if it.planText != "" {
		return append(out, e.markdown(string(it.planText), width, false)...)
	}
	for _, entry := range it.plan {
		mark, style := dim.Render("○"), plain
		switch entry.Status {
		case "completed":
			mark, style = dim.Render("✓"), dim
		case "in_progress":
			mark = "◐"
		}
		out = append(out, marked(mark+" ", words(style, entry.Content.line(), width-2))...)
	}
	return out
}

func (e *elements) compaction(it *item, width int, expanded bool) []row {
	note := func(style lipgloss.Style, mark, text string) []row {
		return marked(style.Render(mark)+" ", words(style, text, width-2))
	}
	switch it.status {
	case "in_progress", "pending", "":
		return note(dim, "·", "Compacting the conversation…")
	case "failed":
		return note(red, "!", "Compacting the conversation failed. "+it.title.line())
	}
	head := note(dim, "·", "The conversation was compacted")
	if !expanded || len(it.parts) == 0 {
		return head
	}
	return append(head, marked("  ", e.message(it, width-2))...)
}

func record(mark, asked, answer, by string, width int) []row {
	if by != "" {
		answer += " (" + by + ")"
	}
	return append(marked(mark+" ", words(plain, asked, width-2)), marked("  ", words(dim, answer, width-2))...)
}

func permissionRecord(it *item, width int) []row {
	r := readPermission(it.request)
	asked := "Permission for " + r.title()
	if !it.resolved {
		return record(yellow.Render("?"), asked, "Waiting for an answer", "", width)
	}
	for _, o := range r.Options {
		if o.OptionID == it.optionID && it.optionID != "" {
			mark := dim.Render("✓")
			if strings.HasPrefix(o.Kind, "reject") {
				mark = dim.Render("✗")
			}
			return record(mark, asked, o.Name.line(), it.answeredBy, width)
		}
	}
	return record(dim.Render("–"), asked, "Cancelled", "", width)
}

func formRecord(it *item, width int) []row {
	var r formRequest
	_ = json.Unmarshal(it.request, &r)
	message := r.Message.line()
	switch {
	case it.response == nil && !it.resolved:
		return record(yellow.Render("?"), message, "Waiting for an answer", "", width)
	case it.response == nil || it.response.Action == "cancel":
		return record(dim.Render("–"), message, "Cancelled", it.answeredBy, width)
	case it.response.Action != "accept":
		return record(dim.Render("✗"), message, "Declined", it.answeredBy, width)
	}
	var out []row
	for _, q := range r.questions() {
		answer := q.answer(it.response.Content)
		if answer == "" {
			answer = "No answer"
		}
		out = append(out, record(dim.Render("✓"), q.text.line(), answer, it.answeredBy, width)...)
	}
	if len(out) == 0 {
		return record(dim.Render("✓"), message, "Accepted", it.answeredBy, width)
	}
	return out
}

func askedRecord(it *item, width int) []row {
	result := ""
	for _, c := range it.tool.content {
		if c.Content != nil {
			result += string(c.Content.Text)
		}
	}
	questions, answers := askedAndAnswered(it.tool.rawInput, result)
	var out []row
	for i, q := range questions {
		switch {
		case answers[i] != "":
			out = append(out, record(dim.Render("✓"), q, answers[i], "", width)...)
		case it.status == "completed" || it.status == "failed":
			out = append(out, record(dim.Render("–"), q, "No answer", "", width)...)
		default:
			out = append(out, record(yellow.Render("?"), q, "Waiting for an answer", "", width)...)
		}
	}
	if len(out) == 0 {
		return marked(toolMark(it.status)+" ", words(plain, it.title.line(), width-2))
	}
	return out
}

// plainText is a message's or thought's text, without styling.
func (it *item) plainText() string {
	var out []string
	for i := range it.parts {
		if it.parts[i].block == nil {
			out = append(out, string(it.parts[i].text))
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n\n"))
}

// copyText is what copying an item puts on the clipboard.
func (it *item) copyText() string {
	switch it.kind {
	case itemMessage, itemThought, itemCompaction:
		return it.plainText()
	case itemTool:
		out := []string{string(it.title)}
		if command := commandOf(it.tool.rawInput); command != "" {
			out = []string{command}
		}
		for _, c := range it.tool.content {
			switch {
			case c.Type == "diff":
				diff := []string{c.Path.line()}
				before := ""
				if c.OldText != nil {
					before = string(*c.OldText)
				}
				lines, _, _ := diffLines(before, string(c.NewText))
				for _, l := range lines {
					if l.sign == 0 {
						diff = append(diff, "…")
					} else {
						diff = append(diff, string(l.sign)+l.text)
					}
				}
				out = append(out, strings.Join(diff, "\n"))
			case c.Content != nil && c.Content.Type == "text":
				out = append(out, withoutFence(string(c.Content.Text)))
			}
		}
		return strings.Join(out, "\n\n")
	case itemPlan:
		out := []string{string(it.planText)}
		for _, entry := range it.plan {
			out = append(out, "- "+entry.Content.line())
		}
		return strings.TrimSpace(strings.Join(out, "\n"))
	case itemUnknown:
		return string(clean(prettyJSON(it.unknown)))
	}
	return string(it.title)
}
