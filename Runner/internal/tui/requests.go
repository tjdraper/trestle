package tui

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// request is a permission request or form a person answers here. Its method is called only from
// send, which only a y typed at the confirmation reaches (spec §5).
type request interface {
	id() string
	key(c *client.Client, msg tea.KeyPressMsg) tea.Cmd
	paste(text string)
	view(width, height int) block
	hints() string
}

// answered is what came of sending an answer.
type answered struct {
	id  string
	err error
}

func sendAnswer(c *client.Client, id, method string, params map[string]any) tea.Cmd {
	params["byPerson"] = true
	return call(c, method, params, func(_ json.RawMessage, err error) tea.Msg { return answered{id, err} })
}

// answerProblem says why an answer didn't go in, or nothing when another device answered first.
func answerProblem(err error) (text string, isProblem bool) {
	var e *client.Error
	if errors.As(err, &e) && e.Code == codeAlreadyAnswered {
		var data struct {
			AnsweredBy struct {
				Name cleanText `json:"name"`
			} `json:"answeredBy"`
		}
		_ = json.Unmarshal(e.Data, &data)
		by := data.AnsweredBy.Name.line()
		if by == "" {
			by = "Another device"
		}
		return by + " answered it first.", false
	}
	return "The answer didn’t go in: " + errorText(err), true
}

func errorText(err error) string { return clean(err.Error()).line() }

// sentence is an error said on its own.
func sentence(err error) string {
	text := errorText(err)
	r, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(r)) + text[size:] + "."
}

type permissionDetails struct {
	ToolCall struct {
		ToolCallID string          `json:"toolCallId"`
		Title      cleanText       `json:"title"`
		Kind       string          `json:"kind"`
		RawInput   json.RawMessage `json:"rawInput"`
		Locations  []location      `json:"locations"`
		Content    []toolContent   `json:"content"`
	} `json:"toolCall"`
	Options []struct {
		OptionID string    `json:"optionId"`
		Name     cleanText `json:"name"`
		Kind     string    `json:"kind"`
	} `json:"options"`
}

func readPermission(raw json.RawMessage) permissionDetails {
	var d permissionDetails
	_ = json.Unmarshal(raw, &d)
	return d
}

func (d permissionDetails) title() string {
	if t := d.ToolCall.Title.line(); t != "" {
		return t
	}
	return "a tool call"
}

// permissionRequest asks for one of the options a permission request offers.
type permissionRequest struct {
	permissionID string
	details      permissionDetails
	subagent     string
	// toolCall is the transcript's record of the call it asks about.
	toolCall   toolCall
	chosen     int
	confirming bool
	sent       bool
	// scrolled is how far what it asks about is scrolled, and overflow how many rows don't show.
	scrolled scroller
	overflow int
}

func (r *permissionRequest) id() string { return r.permissionID }

func (r *permissionRequest) paste(string) {}

func (r *permissionRequest) key(c *client.Client, msg tea.KeyPressMsg) tea.Cmd {
	options := r.details.Options
	if r.sent || len(options) == 0 {
		return nil
	}
	if r.confirming {
		switch msg.String() {
		case "y", "Y":
			r.sent = true
			return sendAnswer(c, r.permissionID, "permission/answer", map[string]any{
				"permissionId": r.permissionID,
				"outcome":      map[string]string{"outcome": "selected", "optionId": options[r.chosen].OptionID},
			})
		case "n", "N", "esc":
			r.confirming = false
		}
		return nil
	}
	switch key := msg.String(); key {
	case "up", "k", "left":
		r.chosen = max(r.chosen-1, 0)
	case "down", "j", "right":
		r.chosen = min(r.chosen+1, len(options)-1)
	case "enter":
		r.confirming = true
	case "pgdown", "space":
		r.scrolled.top += 5
	case "pgup":
		r.scrolled.top -= 5
	default:
		if n, err := strconv.Atoi(key); err == nil && n >= 1 && n <= len(options) {
			r.chosen, r.confirming = n-1, true
		}
	}
	return nil
}

func (r *permissionRequest) hints() string {
	if r.confirming {
		return "y send · n back"
	}
	return "↑↓ or 1–9 choose · ⏎ answer"
}

// describe is what's asked, in full. The title and the options' names are the agent's words, so the
// command and the paths show beside them.
func (r *permissionRequest) describe(width int) []row {
	out := words(bold, r.details.title(), width)
	call := r.details.ToolCall
	command := commandOf(call.RawInput)
	if command != "" && command != string(call.Title) {
		out = append(out, drawCommand(command, width)...)
	}
	// The Claude adapter leaves an edit's diff out of the request, and sends it with the tool call.
	if len(call.Content) == 0 {
		call.Content = r.toolCall.content
	}
	for _, c := range call.Content {
		if c.Type == "diff" {
			rows, _, _ := drawDiff(c, width, "")
			out = append(out, rows...)
		}
	}
	if rest := otherInput(call.RawInput, command); rest != "" {
		out = append(out, words(dim, rest, width)...)
	}
	if len(call.Locations) == 0 {
		call.Locations = r.toolCall.locations
	}
	for _, l := range call.Locations {
		if l.Path == call.Title || strings.Contains(string(call.RawInput), strconv.Quote(string(l.Path))) {
			continue
		}
		out = append(out, words(dim, "Path: "+l.Path.line(), width)...)
	}
	return out
}

// otherInput is a tool's input besides its command, as JSON.
func otherInput(raw json.RawMessage, command string) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		if len(raw) == 0 || string(raw) == "null" {
			return ""
		}
		return string(clean(prettyJSON(raw)))
	}
	if command != "" {
		delete(fields, "command")
	}
	if len(fields) == 0 {
		return ""
	}
	rest, _ := json.Marshal(fields)
	return string(clean(prettyJSON(rest)))
}

func (r *permissionRequest) view(width, height int) block {
	var choices []string
	switch {
	case r.sent:
		choices = []string{dim.Render("Sending your answer…")}
	case r.confirming:
		name := r.details.Options[r.chosen].Name.line()
		choices = []string{confirm("Answer " + bold.Render("“"+cut(name, width-30)+"”") + "?")}
	default:
		for i, o := range r.details.Options {
			choices = append(choices, buttonFor(strconv.Itoa(i+1)+"  "+cut(o.Name.line(), width-8), i == r.chosen))
		}
	}
	details := r.describe(width - barWidth)
	room := max(height-len(choices)-1, 1)
	if len(details) > room {
		room = max(room-1, 1)
	}
	r.overflow = max(len(details)-room, 0)
	out := r.scrolled.fitting("request", details, width, room)
	if r.overflow > 0 {
		// The bar alone is easy to miss, and what's approved should have been seen.
		more := "PgUp and PgDn show the rest"
		if below := r.overflow - r.scrolled.top; below > 0 {
			more = "↓ " + counted(below, "more line", "more lines") + ", PgDn"
		}
		out.add(yellow.Render(more))
	}
	out.add("")
	out.add(choices...)
	return out
}

// confirm asks a question only y and n answer.
func confirm(question string) string {
	return question + "  " + yesOrNo()
}

func yesOrNo() string { return chosenButton("y  Yes") + " " + button("n  No") }

// formRequestPanel asks a form's questions one at a time.
type formRequestPanel struct {
	formID    string
	request   formRequest
	questions []question
	at        int
	cursor    int
	picked    map[string][]string
	typed     map[string]*textinput.Model
	// action is the answer waiting on a confirmation, or empty while questions are being answered.
	action string
	sent   bool
	notice string
	// scrolled follows the cursor through a question's choices.
	scrolled scroller
}

func newFormPanel(id string, raw json.RawMessage) *formRequestPanel {
	f := &formRequestPanel{formID: id, picked: map[string][]string{}, typed: map[string]*textinput.Model{}}
	_ = json.Unmarshal(raw, &f.request)
	if f.request.Mode != "url" {
		f.questions = f.request.questions()
	}
	for _, q := range f.questions {
		for _, id := range []string{q.id, q.otherID} {
			if id == "" || id == q.id && len(q.choices) > 0 {
				continue
			}
			input := newInput("")
			f.typed[id] = &input
		}
	}
	return f
}

func (f *formRequestPanel) id() string { return f.formID }

// rows are how many choices the question has, its own-answer row included.
func (q question) rows() int {
	n := len(q.choices)
	if q.otherID != "" {
		n++
	}
	if q.kind == "boolean" && n == 0 {
		n = 2
	}
	return n
}

// input is the text field the cursor is in, or nil.
func (f *formRequestPanel) input() *textinput.Model {
	if f.at >= len(f.questions) {
		return nil
	}
	q := f.questions[f.at]
	switch {
	case q.rows() == 0:
		return f.typed[q.id]
	case q.otherID != "" && f.cursor == len(q.choices):
		return f.typed[q.otherID]
	}
	return nil
}

func (f *formRequestPanel) paste(text string) {
	if input := f.input(); input != nil && f.action == "" {
		updated, _ := input.Update(tea.PasteMsg{Content: text})
		*input = updated
	}
}

func (f *formRequestPanel) key(c *client.Client, msg tea.KeyPressMsg) tea.Cmd {
	if f.sent {
		return nil
	}
	f.notice = ""
	key := msg.String()
	if f.action != "" {
		switch key {
		case "y", "Y":
			f.sent = true
			response := map[string]any{"action": f.action}
			if f.action == "accept" && f.request.Mode != "url" {
				response["content"] = f.content()
			}
			return sendAnswer(c, f.formID, "form/answer", map[string]any{"formId": f.formID, "response": response})
		case "n", "N", "esc", "left":
			f.action = ""
			f.at = max(min(f.at, len(f.questions)-1), 0)
		}
		return nil
	}
	if key == "ctrl+d" {
		f.action = "decline"
		return nil
	}
	if len(f.questions) == 0 {
		switch key {
		case "enter":
			f.action = [...]string{"accept", "decline"}[f.cursor]
		case "up", "down", "left", "right", "j", "k":
			f.cursor = 1 - f.cursor
		}
		return nil
	}

	q, input := f.questions[f.at], f.input()
	switch key {
	case "enter":
		f.next(q)
		return nil
	case "shift+tab":
		f.move(max(f.at-1, 0))
		return nil
	case "up":
		f.cursor = max(f.cursor-1, 0)
		return nil
	case "down":
		f.cursor = min(f.cursor+1, max(q.rows()-1, 0))
		return nil
	}
	if input != nil {
		updated, cmd := input.Update(msg)
		*input = updated
		return cmd
	}
	switch key {
	case "k":
		f.cursor = max(f.cursor-1, 0)
	case "j":
		f.cursor = min(f.cursor+1, max(q.rows()-1, 0))
	case "space":
		if q.multiple {
			f.toggle(q)
		}
	default:
		if n, err := strconv.Atoi(key); err == nil && n >= 1 && n <= q.rows() {
			f.cursor = n - 1
			switch {
			case q.multiple && n <= len(q.choices):
				f.toggle(q)
			case f.input() == nil:
				f.next(q)
			}
		}
	}
	return nil
}

func (f *formRequestPanel) toggle(q question) {
	if f.cursor >= len(q.choices) {
		return
	}
	value := q.choices[f.cursor].value
	if i := slices.Index(f.picked[q.id], value); i >= 0 {
		f.picked[q.id] = slices.Delete(f.picked[q.id], i, i+1)
	} else {
		f.picked[q.id] = append(f.picked[q.id], value)
	}
}

// next takes the answer under the cursor and goes to the next question, or to the confirmation.
func (f *formRequestPanel) next(q question) {
	onOther := q.otherID != "" && f.cursor == len(q.choices)
	switch {
	case q.kind == "boolean" && len(q.choices) == 0:
		f.picked[q.id] = []string{[...]string{"true", "false"}[f.cursor]}
	case !q.multiple && len(q.choices) > 0 && !onOther:
		f.picked[q.id] = []string{q.choices[f.cursor].value}
		if q.otherID != "" {
			f.typed[q.otherID].SetValue("")
		}
	case !q.multiple && onOther:
		delete(f.picked, q.id)
	case q.multiple && len(f.picked[q.id]) == 0 && !onOther:
		f.toggle(q)
	}
	value, ok := f.value(q)
	own := q.otherID != "" && strings.TrimSpace(f.typed[q.otherID].Value()) != ""
	switch {
	case !ok:
		f.notice = "That isn’t a number."
		return
	case value == nil && !own && q.required:
		f.notice = "This one needs an answer."
		return
	}
	if f.at == len(f.questions)-1 {
		f.action = "accept"
		return
	}
	f.move(f.at + 1)
}

func (f *formRequestPanel) move(at int) {
	f.at, f.cursor, f.scrolled = at, 0, scroller{}
}

// value is a question's answer as the form takes it, or nil when it has none. It reports false for
// text that isn't the number asked for.
func (f *formRequestPanel) value(q question) (any, bool) {
	picked := f.picked[q.id]
	switch {
	case q.multiple:
		if len(picked) == 0 {
			return nil, true
		}
		return picked, true
	case len(q.choices) > 0:
		if len(picked) == 0 {
			return nil, true
		}
		return picked[0], true
	case q.kind == "boolean":
		if len(picked) == 0 {
			return nil, true
		}
		return picked[0] == "true", true
	}
	text := strings.TrimSpace(f.typed[q.id].Value())
	if text == "" {
		return nil, true
	}
	switch q.kind {
	case "integer":
		n, err := strconv.ParseInt(text, 10, 64)
		return n, err == nil
	case "number":
		n, err := strconv.ParseFloat(text, 64)
		return n, err == nil
	}
	return text, true
}

func (f *formRequestPanel) content() map[string]any {
	content := map[string]any{}
	for _, q := range f.questions {
		if v, ok := f.value(q); ok && v != nil {
			content[q.id] = v
		}
		if q.otherID != "" {
			if own := strings.TrimSpace(f.typed[q.otherID].Value()); own != "" {
				content[q.otherID] = own
			}
		}
	}
	return content
}

func (f *formRequestPanel) hints() string {
	switch {
	case f.action != "":
		return "y send · n back"
	case len(f.questions) == 0:
		return "←→ choose · ⏎ answer"
	case f.questions[f.at].multiple:
		return "↑↓ move · Space pick · ⏎ next · ⇧Tab back · Ctrl+D decline"
	}
	return "↑↓ choose · ⏎ next · ⇧Tab back · Ctrl+D decline"
}

func (f *formRequestPanel) view(width, height int) block {
	if f.sent {
		return blockOf(dim.Render("Sending your answer…"))
	}
	inside := width - barWidth
	// over is a pane of rows with what's asked for under it.
	over := func(rows []row, under ...string) block {
		out := f.scrolled.fitting("form", rows, width, height-len(under))
		out.add(under...)
		return out
	}
	switch {
	case f.action == "decline":
		return over(words(plain, string(f.request.Message), inside), "", confirm("Decline to answer?"))
	case len(f.questions) == 0:
		rows := words(bold, string(f.request.Message), inside)
		if f.request.URL != "" {
			// The whole URL shows, and nothing opens it but the person.
			rows = append(rows, textRow("It asks you to open this in your browser:"))
			rows = append(rows, words(plain.Underline(true), string(f.request.URL), inside)...)
		}
		if f.action == "accept" {
			return over(rows, "", confirm("Accept?"))
		}
		return over(rows, "", buttonFor("Accept", f.cursor == 0)+" "+buttonFor("Decline", f.cursor == 1))
	case f.action == "accept":
		content := map[string]any{}
		data, _ := json.Marshal(f.content())
		_ = json.Unmarshal(data, &content)
		var rows []row
		for _, q := range f.questions {
			answer := q.answer(content)
			if answer == "" {
				answer = "No answer"
			}
			rows = append(rows, words(dim, q.text.line(), inside)...)
			rows = append(rows, marked("  ", words(plain, answer, inside-2))...)
		}
		return over(rows, "", confirm("Send these answers?"))
	}

	q := f.questions[f.at]
	head := ""
	if len(f.questions) > 1 {
		head = "Question " + strconv.Itoa(f.at+1) + " of " + strconv.Itoa(len(f.questions))
	}
	if q.header != "" && q.header != q.text.line() {
		head = strings.TrimPrefix(head+" · "+q.header, " · ")
	}
	var rows []row
	if head != "" {
		rows = append(rows, textRow(dim.Render(cut(head, inside))))
	}
	rows = append(rows, words(bold, string(q.text), inside)...)
	rows = append(rows, row{})

	choose := func(i int, text string, more ...row) {
		start := len(rows)
		rows = append(append(rows, textRow(text)), more...)
		if i == f.cursor {
			// The question stays in view with its first choice.
			if i == 0 {
				start = 0
			}
			f.scrolled.reveal(start, len(rows))
		}
	}
	for i, c := range q.choices {
		mark := ""
		if q.multiple {
			mark = "☐ "
			if slices.Contains(f.picked[q.id], c.value) {
				mark = "☑ "
			}
		}
		var detail []row
		if c.detail != "" {
			detail = marked("    ", words(dim, c.detail, inside-4))
		}
		choose(i, buttonFor(strconv.Itoa(i+1)+"  "+mark+cut(c.title, inside-12), i == f.cursor), detail...)
	}
	switch {
	case q.kind == "boolean" && len(q.choices) == 0:
		for i, name := range []string{"Yes", "No"} {
			choose(i, buttonFor(strconv.Itoa(i+1)+"  "+name, i == f.cursor))
		}
	case q.otherID != "":
		i := len(q.choices)
		choose(i, buttonFor(strconv.Itoa(i+1)+"  Other", i == f.cursor)+" "+f.field(f.typed[q.otherID], inside-14, i == f.cursor))
	case len(q.choices) == 0:
		choose(0, f.field(f.typed[q.id], inside-2, true))
	}
	if f.notice != "" {
		return over(rows, yellow.Render(f.notice))
	}
	return over(rows)
}

func (f *formRequestPanel) field(input *textinput.Model, width int, focused bool) string {
	input.SetWidth(max(width, 10))
	if focused {
		input.Focus()
	} else {
		input.Blur()
	}
	return input.View()
}
