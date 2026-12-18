package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// errNoTerminal refuses what only a person can answer, before anything reaches the runner
// (Protocol/spec.md §5).
var errNoTerminal = &client.Error{Code: codeNeedsPerson, Message: "A person has to answer this, at an interactive terminal. Without one, or with --json, trestle refuses."}

// readLine reads one line a person typed, without the spaces around it, and gives up when the
// command is interrupted.
func (inv *invocation) readLine() (string, error) {
	line, err := inv.readRawLine()
	return strings.TrimSpace(line), err
}

// readRawLine reads one line as it was typed. Every read of standard input goes through it, since
// the goroutine it starts keeps reading, and any other reader would miss the lines it takes.
func (inv *invocation) readRawLine() (string, error) {
	if inv.input == nil {
		lines := make(chan string, 16)
		inv.input = lines
		go func() {
			in := bufio.NewScanner(inv.env.Stdin)
			for in.Scan() {
				lines <- in.Text()
			}
			close(lines)
		}()
	}
	select {
	case line, ok := <-inv.input:
		if !ok {
			return "", io.EOF
		}
		return strings.TrimSuffix(line, "\r"), nil
	case <-inv.ctx.Done():
		return "", inv.ctx.Err()
	}
}

func (inv *invocation) ask(question string) (string, error) {
	inv.printf("%s ", question)
	return inv.readLine()
}

func (inv *invocation) confirm(question string) (bool, error) {
	answer, err := inv.ask(question + " [y/N]")
	if err != nil {
		return false, err
	}
	answer = strings.ToLower(answer)
	return answer == "y" || answer == "yes", nil
}

// choose asks for one of options by its number, and returns its index, or -1 when the person
// answered nothing.
func (inv *invocation) choose(options []string) (int, error) {
	for i, o := range options {
		inv.printf("  %d. %s\n", i+1, o)
	}
	for {
		answer, err := inv.ask(fmt.Sprintf("Choose 1–%d, or press Return to skip:", len(options)))
		if err != nil || answer == "" {
			return -1, err
		}
		if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= len(options) {
			return n - 1, nil
		}
	}
}

// runAnswer answers what a session is waiting on. A person has to type each choice and then
// confirm it, so it refuses without a terminal and with --json.
func runAnswer(inv *invocation, args []string) error {
	pos, err := inv.parse(inv.flags(true), args, 1, 1)
	if err != nil {
		return err
	}
	if !inv.canAsk() {
		return errNoTerminal
	}
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	id, err := inv.resolve(c, pos[0])
	if err != nil {
		return err
	}
	w := inv.watch(c, id, false)
	w.quiet = true
	if err := w.open(true); err != nil {
		return err
	}
	if len(w.pending) == 0 && w.busy() {
		inv.printf("Waiting for %s to ask something. Press Control-C to stop.\n", id)
	}
	for len(w.pending) == 0 && w.busy() {
		n, err := c.Next(inv.ctx)
		if err != nil {
			return w.closed(err)
		}
		if _, err := w.handle(n); err != nil {
			return err
		}
	}
	if len(w.pending) == 0 {
		inv.printf("Nothing in %s is waiting on an answer.\n", id)
		return nil
	}
	for _, r := range slices.Clone(w.pending) {
		if r.form {
			err = inv.answerForm(c, r)
		} else {
			err = inv.answerPermission(c, r)
		}
		var e *client.Error
		if errors.As(err, &e) && e.Code == codeAlreadyAnswered {
			var data struct {
				AnsweredBy struct {
					Name string `json:"name"`
				} `json:"answeredBy"`
			}
			_ = json.Unmarshal(e.Data, &data)
			inv.printf("%s answered it first.\n", data.AnsweredBy.Name)
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (inv *invocation) answerPermission(c *client.Client, r waiting) error {
	var req struct {
		ToolCall struct {
			Title     string          `json:"title"`
			Kind      string          `json:"kind"`
			RawInput  json.RawMessage `json:"rawInput"`
			Locations []struct {
				Path string `json:"path"`
			} `json:"locations"`
		} `json:"toolCall"`
		Options []struct {
			OptionID string `json:"optionId"`
			Name     string `json:"name"`
			Kind     string `json:"kind"`
		} `json:"options"`
	}
	if err := json.Unmarshal(r.request, &req); err != nil {
		return fmt.Errorf("decoding a permission request: %w", err)
	}
	// The title and the options' names are the agent's words, so the command and paths are
	// shown in full beside them.
	inv.printf("\nThe agent asks permission for: %s\n", req.ToolCall.Title)
	if req.ToolCall.Kind != "" {
		inv.printf("Kind: %s\n", req.ToolCall.Kind)
	}
	if len(req.ToolCall.RawInput) > 0 && string(req.ToolCall.RawInput) != "null" {
		input, _ := json.MarshalIndent(req.ToolCall.RawInput, "", "  ")
		inv.printf("Input:\n%s\n", input)
	}
	for _, l := range req.ToolCall.Locations {
		inv.printf("Path: %s\n", l.Path)
	}
	names := make([]string, len(req.Options))
	for i, o := range req.Options {
		names[i] = o.Name + " (" + o.Kind + ")"
	}
	i, err := inv.choose(names)
	if err != nil || i < 0 {
		return err
	}
	ok, err := inv.confirm("Answer " + req.Options[i].Name + "?")
	if err != nil || !ok {
		return err
	}
	return c.Call(inv.ctx, "permission/answer", map[string]any{
		"permissionId": r.id,
		"outcome":      map[string]string{"outcome": "selected", "optionId": req.Options[i].OptionID},
		"byPerson":     true,
	}, nil)
}

func (inv *invocation) answerForm(c *client.Client, r waiting) error {
	var req struct {
		Mode            string `json:"mode"`
		Message         string `json:"message"`
		URL             string `json:"url"`
		RequestedSchema struct {
			Properties map[string]formField `json:"properties"`
			Required   []string             `json:"required"`
		} `json:"requestedSchema"`
	}
	if err := json.Unmarshal(r.request, &req); err != nil {
		return fmt.Errorf("decoding a form: %w", err)
	}
	inv.printf("\nThe agent asks: %s\n", req.Message)
	if req.Mode == "url" {
		// The URL is shown whole, and never opened for the person.
		inv.printf("It wants you to open this in your browser:\n    %s\n", req.URL)
	}
	i, err := inv.choose([]string{"Accept", "Decline", "Cancel"})
	if err != nil || i < 0 {
		return err
	}
	response := map[string]any{"action": [...]string{"accept", "decline", "cancel"}[i]}
	if i == 0 && req.Mode != "url" {
		content, err := inv.fillForm(req.RequestedSchema.Properties, req.RequestedSchema.Required)
		if err != nil {
			return err
		}
		response["content"] = content
	}
	ok, err := inv.confirm("Send this answer?")
	if err != nil || !ok {
		return err
	}
	return c.Call(inv.ctx, "form/answer", map[string]any{"formId": r.id, "response": response, "byPerson": true}, nil)
}

// formField is one field of an ACP form's schema.
type formField struct {
	Type        string   `json:"type"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Enum        []string `json:"enum"`
}

// fillForm asks for each field, the required ones first.
func (inv *invocation) fillForm(fields map[string]formField, required []string) (map[string]any, error) {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		ra, rb := slices.Contains(required, a), slices.Contains(required, b)
		switch {
		case ra && !rb:
			return -1
		case rb && !ra:
			return 1
		}
		return strings.Compare(a, b)
	})
	content := map[string]any{}
	for _, name := range names {
		f := fields[name]
		label := f.Title
		if label == "" {
			label = name
		}
		if f.Description != "" {
			label += " (" + f.Description + ")"
		}
		mustAnswer := slices.Contains(required, name)
		for {
			inv.printf("%s\n", label)
			var value any
			var answered bool
			var err error
			if len(f.Enum) > 0 {
				var i int
				i, err = inv.choose(f.Enum)
				if i >= 0 {
					value, answered = f.Enum[i], true
				}
			} else {
				var text string
				text, err = inv.ask(f.Type + ":")
				value, answered = parseField(f.Type, text)
			}
			if err != nil {
				return nil, err
			}
			if answered {
				content[name] = value
				break
			}
			if !mustAnswer {
				break
			}
			inv.printf("This one needs an answer.\n")
		}
	}
	return content, nil
}

// parseField turns what a person typed into a value of the field's type, and reports whether
// it's one.
func parseField(kind, text string) (any, bool) {
	if text == "" {
		return nil, false
	}
	switch kind {
	case "boolean":
		switch strings.ToLower(text) {
		case "y", "yes", "true":
			return true, true
		case "n", "no", "false":
			return false, true
		}
		return nil, false
	case "integer":
		n, err := strconv.ParseInt(text, 10, 64)
		return n, err == nil
	case "number":
		n, err := strconv.ParseFloat(text, 64)
		return n, err == nil
	default:
		return text, true
	}
}

// runMode lists a session's modes, or switches it to one. Switching to less oversight needs a
// person, who confirms it at a terminal.
func runMode(inv *invocation, args []string) error {
	pos, err := inv.parse(inv.flags(true), args, 1, 2)
	if err != nil {
		return err
	}
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	id, err := inv.resolve(c, pos[0])
	if err != nil {
		return err
	}
	if len(pos) == 2 {
		return inv.switchMode(c, id, pos[1])
	}

	var opened struct {
		ACP struct {
			Modes json.RawMessage `json:"modes"`
		} `json:"acp"`
	}
	if err := c.Call(inv.ctx, "session/open", map[string]any{"sessionId": id}, &opened); err != nil {
		return err
	}
	if inv.json {
		return inv.printJSON(map[string]any{"modes": opened.ACP.Modes})
	}
	var modes struct {
		CurrentModeID  string `json:"currentModeId"`
		AvailableModes []struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"availableModes"`
	}
	_ = json.Unmarshal(opened.ACP.Modes, &modes)
	if len(modes.AvailableModes) == 0 {
		inv.printf("The line offers no modes for this session.\n")
	}
	for _, m := range modes.AvailableModes {
		mark := " "
		if m.ID == modes.CurrentModeID {
			mark = "*"
		}
		inv.printf("%s %s  %s", mark, m.ID, m.Name)
		if m.Description != "" {
			inv.printf(": %s", m.Description)
		}
		inv.printf("\n")
	}
	return nil
}

func (inv *invocation) switchMode(c *client.Client, id, mode string) error {
	switched, err := inv.setOversight(c, "session/setMode", map[string]any{"sessionId": id, "modeId": mode}, "the "+mode+" mode")
	if err != nil || !switched {
		return err
	}
	if inv.json {
		return inv.printJSON(map[string]any{"sessionId": id, "modeId": mode})
	}
	inv.printf("Switched %s to %s.\n", id, mode)
	return nil
}

// setOversight sends a change that may lower a session's oversight, such as a mode, and when the
// runner says it needs a person, asks the one at this terminal to confirm, naming what changes. It
// reports false when the person declined.
func (inv *invocation) setOversight(c *client.Client, method string, params map[string]any, what string) (bool, error) {
	err := c.Call(inv.ctx, method, params, nil)
	if isCode(err, codeNeedsPerson) && inv.canAsk() {
		ok, askErr := inv.confirm(capitalized(what) + " gives the agent less oversight. Switch to it?")
		if askErr != nil || !ok {
			return false, askErr
		}
		params["byPerson"] = true
		err = c.Call(inv.ctx, method, params, nil)
	}
	return err == nil, err
}

func capitalized(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// runLogin logs a line in by relaying its login command, such as claude auth login, which runs
// on the runner's computer.
func runLogin(inv *invocation, args []string) error {
	pos, err := inv.parse(inv.flags(false), args, 0, 1)
	if err != nil {
		return err
	}
	lineID := "claude"
	if len(pos) == 1 {
		lineID = pos[0]
	}
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	var started struct {
		LoginID string `json:"loginId"`
	}
	if err := c.Call(inv.ctx, "line/login/start", map[string]any{"lineId": lineID}, &started); err != nil {
		return err
	}
	for {
		n, err := c.Next(inv.ctx)
		if err != nil {
			return err
		}
		var p struct {
			LoginID      string        `json:"loginId"`
			Text         string        `json:"text"`
			URL          string        `json:"url"`
			ExpectsInput bool          `json:"expectsInput"`
			Outcome      string        `json:"outcome"`
			Error        *client.Error `json:"error"`
		}
		if json.Unmarshal(n.Params, &p) != nil || p.LoginID != started.LoginID {
			continue
		}
		switch n.Method {
		case "line/login/prompt":
			inv.printf("%s\n", strings.TrimRight(p.Text, "\n"))
			if p.URL != "" {
				inv.printf("Open this in your browser:\n    %s\n", p.URL)
			}
			if p.ExpectsInput {
				text, err := inv.readLine()
				if err != nil {
					return err
				}
				if err := c.Call(inv.ctx, "line/login/input", map[string]any{"loginId": started.LoginID, "text": text}, nil); err != nil {
					return err
				}
			}
		case "line/login/finished":
			switch {
			case p.Outcome == "succeeded":
				inv.printf("Logged in.\n")
				return nil
			case p.Error != nil:
				return p.Error
			default:
				return failure("The login was " + p.Outcome + ".")
			}
		}
	}
}
