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
	folder   string
	markdown markdown
}

// failedOutput is how many lines of a failed tool's output show without expanding it.
const failedOutput = 8

var toolKinds = map[string]string{
	"read": "Read", "edit": "Edit", "delete": "Delete", "move": "Move", "search": "Search",
	"execute": "Run", "think": "Think", "fetch": "Fetch", "switch_mode": "Mode",
}

// draw is an item's text at a width, with more of it when expanded.
func (e *elements) draw(it *item, width int, expanded bool) string {
	if it.subagent != "" {
		return indented(e.drawKind(it, width-2, expanded), faint.Render("┊")+" ")
	}
	return e.drawKind(it, width, expanded)
}

func (e *elements) drawKind(it *item, width int, expanded bool) string {
	switch it.kind {
	case itemMessage:
		if it.fromUser {
			return indented(e.message(it, width-2), blue.Render("┃")+" ")
		}
		return e.message(it, width)
	case itemThought:
		if expanded {
			return faint.Render("∴ Thinking") + "\n" + indented(faint.Render(wrapped(it.plainText(), width-2)), "  ")
		}
		return faint.Render(cut("∴ "+cleanText(it.plainText()).line(), width))
	case itemTool:
		return e.toolCall(it, width, expanded)
	case itemPlan:
		return e.planEntries(it, width)
	case itemNote:
		style := map[string]lipgloss.Style{"warning": yellow, "error": red}
		if s, ok := style[it.tone]; ok {
			return s.Render(wrapped("! "+string(it.title), width))
		}
		return faint.Render(wrapped("· "+string(it.title), width))
	case itemCompaction:
		return e.compaction(it, width, expanded)
	case itemSubagent:
		title := it.title.line()
		if title != "" {
			title = "“" + title + "” "
		}
		return faint.Render(cut("↳ Subagent "+title+strings.ReplaceAll(it.status, "_", " "), width))
	case itemPermission:
		return permissionRecord(it, width)
	case itemForm:
		return formRecord(it, width)
	case itemUnknown:
		return e.unknown(it.title, it.unknown, width)
	}
	return ""
}

func (e *elements) message(it *item, width int) string {
	var out []string
	for i := range it.parts {
		p := &it.parts[i]
		if p.block == nil {
			out = append(out, e.markdown.renderAs(string(p.text), rendererKey{max(width, 20), it.fromUser}))
		} else {
			out = append(out, e.block(p.block, width))
		}
	}
	return strings.Join(out, "\n")
}

func (e *elements) block(b *contentBlock, width int) string {
	switch b.Type {
	case "text":
		return wrapped(string(b.Text), width)
	case "image":
		facts := []string{"Image"}
		if t := b.Meta.Trestle; t.Size > 0 {
			if t.Width > 0 {
				facts = append(facts, fmt.Sprintf("%d × %d", t.Width, t.Height))
			}
			facts = append(facts, fileSize(t.Size))
		}
		return faint.Render("▣ " + strings.Join(facts, ", "))
	case "resource_link":
		name := b.Name.line()
		if name == "" {
			name = b.URI.line()
		}
		return faint.Render(cut("⎘ "+name, width))
	case "resource":
		if b.Resource != nil {
			return faint.Render(cut("⎘ "+b.Resource.URI.line(), width))
		}
	}
	return e.unknown(clean(b.Type), b.raw, width)
}

// unknown is the plain element for content this version doesn't know: its kind and its JSON.
func (e *elements) unknown(kind cleanText, raw json.RawMessage, width int) string {
	name := strings.ReplaceAll(kind.line(), "`", "'")
	return e.markdown.render("Unknown content: `"+name+"`\n\n"+fenced("json", string(clean(prettyJSON(raw)))), width)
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
		return green.Render("✓")
	case "failed":
		return red.Render("✗")
	case "in_progress":
		return blue.Render("●")
	}
	return faint.Render("○")
}

func (e *elements) toolCall(it *item, width int, expanded bool) string {
	if it.tool.name == askUserQuestion {
		return askedRecord(it, width)
	}
	title := it.title.line()
	title = withoutFolder(title, e.folder)
	if title == "" {
		title = "Tool call"
	}
	// Claude's titles often start with the kind already, as "Edit main.go" does.
	kind := toolKinds[it.tool.kind]
	if kind != "" && !strings.HasPrefix(strings.ToLower(title), strings.ToLower(kind)) {
		title = bold.Render(kind) + " " + title
	}
	added, removed, diffs := 0, 0, 0
	var body []string
	for _, c := range it.tool.content {
		switch c.Type {
		case "diff":
			text, plus, minus := drawDiff(c, width-2)
			added, removed, diffs = added+plus, removed+minus, diffs+1
			body = append(body, text)
		case "content":
			switch {
			case c.Content == nil:
			case c.Content.Type == "text":
				body = append(body, wrapped(withoutFence(string(c.Content.Text)), width-2))
			default:
				body = append(body, e.block(c.Content, width-2))
			}
		case "terminal":
			body = append(body, faint.Render("The harness shows this terminal's output."))
		}
	}
	change := ""
	if diffs > 0 {
		change = green.Render(fmt.Sprintf("+%d", added)) + " " + red.Render(fmt.Sprintf("−%d", removed))
	}
	head := toolMark(it.status) + " " + spread(title, change, width-2)
	head = strings.TrimRight(head, " ")

	if !expanded && it.status != "failed" {
		return head
	}
	if expanded {
		var facts []string
		if command := commandOf(it.tool.rawInput); command != "" && command != string(it.title) {
			facts = append(facts, yellow.Render(wrapped("$ "+command, width-2)))
		}
		if diffs == 0 {
			for _, l := range it.tool.locations {
				where := l.Path.line()
				if l.Line != nil {
					where += fmt.Sprintf(":%d", *l.Line)
				}
				facts = append(facts, faint.Render(wrapped(where, width-2)))
			}
		}
		body = append(facts, body...)
	}
	text := strings.Join(body, "\n")
	if text == "" {
		return head
	}
	if lines := strings.Split(text, "\n"); !expanded && len(lines) > failedOutput {
		text = strings.Join(lines[:failedOutput], "\n") + "\n" + faint.Render("… "+counted(len(lines)-failedOutput, "more line", "more lines"))
	}
	return head + "\n" + indented(text, "  ")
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

func drawDiff(c toolContent, width int) (text string, added, removed int) {
	before, name := "", c.Path.line()
	if c.OldText != nil {
		before = string(*c.OldText)
	} else {
		name += " (new file)"
	}
	lines, added, removed := diffLines(before, string(c.NewText))
	out := []string{faint.Render(cut(name, width))}
	for _, l := range lines {
		switch l.sign {
		case '+':
			out = append(out, green.Render(cut("+ "+l.text, width)))
		case '-':
			out = append(out, red.Render(cut("- "+l.text, width)))
		case ' ':
			out = append(out, cut("  "+l.text, width))
		default:
			out = append(out, faint.Render("  ⋯"))
		}
	}
	return strings.Join(out, "\n"), added, removed
}

func (e *elements) planEntries(it *item, width int) string {
	if it.planText != "" {
		return bold.Render("Plan") + "\n" + e.markdown.render(string(it.planText), width)
	}
	out := []string{bold.Render("Plan")}
	for _, entry := range it.plan {
		mark, style := faint.Render("○"), plain
		switch entry.Status {
		case "completed":
			mark, style = green.Render("✓"), faint
		case "in_progress":
			mark = blue.Render("◐")
		}
		out = append(out, mark+" "+strings.TrimPrefix(indented(style.Render(wrapped(entry.Content.line(), width-2)), "  "), "  "))
	}
	return strings.Join(out, "\n")
}

func (e *elements) compaction(it *item, width int, expanded bool) string {
	head := faint.Render("· The conversation was compacted")
	switch it.status {
	case "in_progress", "pending", "":
		head = faint.Render("· Compacting the conversation…")
	case "failed":
		return red.Render(wrapped("! Compacting the conversation failed. "+it.title.line(), width))
	}
	if !expanded || len(it.parts) == 0 {
		return head
	}
	return head + "\n" + indented(e.message(it, width-2), "  ")
}

func record(mark, asked, answer, by string, width int) string {
	if by != "" {
		answer += " (" + by + ")"
	}
	return mark + " " + strings.TrimPrefix(indented(wrapped(asked, width-2), "  "), "  ") + "\n" + indented(faint.Render(wrapped(answer, width-2)), "  ")
}

func permissionRecord(it *item, width int) string {
	r := readPermission(it.request)
	asked := "Permission for " + r.title()
	if !it.resolved {
		return record(yellow.Render("?"), asked, "Waiting for an answer", "", width)
	}
	for _, o := range r.Options {
		if o.OptionID == it.optionID && it.optionID != "" {
			mark := green.Render("✓")
			if strings.HasPrefix(o.Kind, "reject") {
				mark = red.Render("✗")
			}
			return record(mark, asked, o.Name.line(), it.answeredBy, width)
		}
	}
	return record(faint.Render("–"), asked, "Cancelled", "", width)
}

func formRecord(it *item, width int) string {
	var r formRequest
	_ = json.Unmarshal(it.request, &r)
	message := r.Message.line()
	switch {
	case it.response == nil && !it.resolved:
		return record(yellow.Render("?"), message, "Waiting for an answer", "", width)
	case it.response == nil || it.response.Action == "cancel":
		return record(faint.Render("–"), message, "Cancelled", it.answeredBy, width)
	case it.response.Action != "accept":
		return record(red.Render("✗"), message, "Declined", it.answeredBy, width)
	}
	out := []string{}
	for _, q := range r.questions() {
		answer := q.answer(it.response.Content)
		if answer == "" {
			answer = "No answer"
		}
		out = append(out, record(green.Render("✓"), q.text.line(), answer, it.answeredBy, width))
	}
	if len(out) == 0 {
		return record(green.Render("✓"), message, "Accepted", it.answeredBy, width)
	}
	return strings.Join(out, "\n")
}

func askedRecord(it *item, width int) string {
	result := ""
	for _, c := range it.tool.content {
		if c.Content != nil {
			result += string(c.Content.Text)
		}
	}
	questions, answers := askedAndAnswered(it.tool.rawInput, result)
	var out []string
	for i, q := range questions {
		switch {
		case answers[i] != "":
			out = append(out, record(green.Render("✓"), q, answers[i], "", width))
		case it.status == "completed" || it.status == "failed":
			out = append(out, record(faint.Render("–"), q, "No answer", "", width))
		default:
			out = append(out, record(yellow.Render("?"), q, "Waiting for an answer", "", width))
		}
	}
	if len(out) == 0 {
		return toolMark(it.status) + " " + cut(it.title.line(), width-2)
	}
	return strings.Join(out, "\n")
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
