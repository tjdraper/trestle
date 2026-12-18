package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// watcher follows one session on a connection: it prints what the session streams, as plain
// text with Markdown left as it is, or as JSON lines, and keeps track of its state and of what
// it's waiting on a person to answer.
type watcher struct {
	inv *invocation
	c   *client.Client
	id  string
	// quiet is set when only the state and the waiting requests matter, not the transcript.
	quiet bool
	live  bool

	state   string
	pending []waiting
	// queued is set once the prompt it sent waits behind the session's turn, so the turn that
	// ends the follow is the last one queued.
	queued bool

	// lastKind is the kind of the last thing printed, and atLineStart whether it ended a line,
	// so a new kind of content starts on a line of its own.
	lastKind    string
	atLineStart bool
}

// waiting is a permission request or form the session is waiting on.
type waiting struct {
	form    bool
	id      string
	request json.RawMessage
}

func (inv *invocation) watch(c *client.Client, id string, live bool) *watcher {
	return &watcher{inv: inv, c: c, id: id, live: live, atLineStart: true}
}

// open follows the session and handles its replay, up to session/caughtUp.
func (w *watcher) open(readOnly bool) error {
	var opened struct {
		Session summary `json:"session"`
	}
	if err := w.c.Call(w.inv.ctx, "session/open", map[string]any{"sessionId": w.id, "readOnly": readOnly}, &opened); err != nil {
		return err
	}
	w.state = opened.Session.State
	for {
		n, err := w.c.Next(w.inv.ctx)
		if err != nil {
			return w.closed(err)
		}
		if _, err := w.handle(n); err != nil {
			return err
		}
		if n.Method == "session/caughtUp" && w.ours(n) {
			return nil
		}
	}
}

// busy is whether the session is in a turn.
func (w *watcher) busy() bool {
	return w.state == "running" || w.state == "waitingOnPerson"
}

// untilTurnEnds handles what the session sends until its turn ends, or forever when live.
func (w *watcher) untilTurnEnds() error {
	for {
		n, err := w.c.Next(w.inv.ctx)
		if err != nil {
			return w.closed(err)
		}
		ended, err := w.handle(n)
		if err != nil || ended && !w.live {
			w.endLine()
			return err
		}
	}
}

func (w *watcher) closed(err error) error {
	if errors.Is(err, client.ErrClosed) {
		switch w.c.ClosingReason() {
		case "revoked":
			return failure("The runner revoked this device. Pair with it again to use it.")
		case "runnerStopping":
			return failure("The runner stopped.")
		case "runnersNotAllowed":
			return failure(w.c.Runner().Name + " stopped letting other runners drive it.")
		}
		return failure("The runner closed the connection.")
	}
	return err
}

func (w *watcher) ours(n client.Notification) bool {
	var p struct {
		SessionID string `json:"sessionId"`
	}
	_ = json.Unmarshal(n.Params, &p)
	return p.SessionID == w.id
}

// handle handles one notification, and reports whether it ended the session's turn. A turn that
// failed comes back as its error.
func (w *watcher) handle(n client.Notification) (bool, error) {
	if !w.ours(n) {
		return false, nil
	}
	if w.inv.json && !w.quiet {
		if err := w.inv.printJSON(map[string]any{"method": n.Method, "params": n.Params}); err != nil {
			return false, err
		}
	}
	var p struct {
		State        string          `json:"state"`
		StopReason   string          `json:"stopReason"`
		Error        *client.Error   `json:"error"`
		Deleted      bool            `json:"deleted"`
		Reason       string          `json:"reason"`
		PermissionID string          `json:"permissionId"`
		FormID       string          `json:"formId"`
		Request      json.RawMessage `json:"request"`
		Outcome      json.RawMessage `json:"outcome"`
		Response     json.RawMessage `json:"response"`
		AnsweredBy   *struct {
			Name string `json:"name"`
		} `json:"answeredBy"`
		Update  json.RawMessage `json:"update"`
		Session summary         `json:"session"`
		Queued  int             `json:"queued"`
	}
	if err := json.Unmarshal(n.Params, &p); err != nil {
		return false, fmt.Errorf("decoding %s: %w", n.Method, err)
	}

	switch n.Method {
	case "session/event":
		w.printUpdate(p.Update)
	case "session/reset":
		w.pending, w.state = nil, p.Session.State
		w.line("reset", "[The session starts again from the beginning: "+p.Reason+"]")
	case "permission/requested", "form/requested":
		form := n.Method == "form/requested"
		id := p.PermissionID
		if form {
			id = p.FormID
		}
		w.pending = append(w.pending, waiting{form: form, id: id, request: p.Request})
		w.line("waiting", "[Waiting on a person: "+describeRequest(form, p.Request)+". Answer with: trestle answer "+w.id+"]")
	case "permission/resolved", "form/resolved":
		id := p.PermissionID
		if n.Method == "form/resolved" {
			id = p.FormID
		}
		w.pending = slices.DeleteFunc(w.pending, func(r waiting) bool { return r.id == id })
		by := "cancelled"
		if p.AnsweredBy != nil {
			by = "answered by " + p.AnsweredBy.Name
		}
		w.line("resolved", "["+by+"]")
	case "session/state":
		was := w.state
		w.state = p.State
		switch {
		case w.queued && p.Queued > 0 && !p.Deleted:
			// A turn ahead of the prompt this sent ended, and the next starts at once.
		case p.Deleted:
			w.line("state", "[The session was deleted]")
			return true, nil
		case p.Error != nil:
			return true, p.Error
		case p.StopReason != "":
			if p.StopReason != "end_turn" {
				w.line("state", "[The turn ended: "+p.StopReason+"]")
			}
			return true, nil
		case (was == "running" || was == "waitingOnPerson") && !w.busy():
			return true, nil
		}
	}
	return false, nil
}

// describeRequest is one line naming what a permission request or form asks.
func describeRequest(form bool, request json.RawMessage) string {
	var r struct {
		Message  string `json:"message"`
		ToolCall struct {
			Title string `json:"title"`
		} `json:"toolCall"`
	}
	_ = json.Unmarshal(request, &r)
	if form {
		return "a form, " + r.Message
	}
	return "permission for " + r.ToolCall.Title
}

// printUpdate prints one ACP update. Text passes through unchanged, so Markdown stays Markdown.
func (w *watcher) printUpdate(raw json.RawMessage) {
	var u struct {
		SessionUpdate string          `json:"sessionUpdate"`
		Content       json.RawMessage `json:"content"`
		Title         string          `json:"title"`
		Status        string          `json:"status"`
		Kind          string          `json:"kind"`
		Size          int             `json:"size"`
		Entries       []struct {
			Content string `json:"content"`
			Status  string `json:"status"`
		} `json:"entries"`
	}
	if json.Unmarshal(raw, &u) != nil {
		return
	}
	switch u.SessionUpdate {
	case "agent_message_chunk":
		w.text("agent", contentText(u.Content))
	case "user_message_chunk":
		w.endLine()
		w.line("user", "> "+strings.ReplaceAll(strings.TrimRight(contentText(u.Content), "\n"), "\n", "\n> "))
	case "tool_call":
		w.line("tool", "["+u.Title+"]")
	case "tool_call_update":
		if u.Status == "failed" {
			w.line("tool", "[The tool call failed]")
		}
	case "plan":
		lines := []string{"[Plan]"}
		for _, e := range u.Entries {
			lines = append(lines, "- ["+e.Status+"] "+e.Content)
		}
		w.line("plan", strings.Join(lines, "\n"))
	case "_trestle_too_large":
		w.line("tooLarge", fmt.Sprintf("[%s too large to show: %d bytes]", u.Kind, u.Size))
	case "agent_thought_chunk", "available_commands_update", "current_mode_update", "config_option_update",
		"usage_update", "session_info_update", "subagent_update", "prompt_suggestions_update",
		"async_task_spawned", "async_task_progress", "async_task_state_update":
		// The CLI prints the conversation itself. The TUI shows the rest (H1).
	default:
		w.line("unknown", "["+u.SessionUpdate+"]")
	}
}

// contentText is an ACP content block as text: its own text, or a note naming what it is.
func contentText(raw json.RawMessage) string {
	var b struct {
		Type string `json:"type"`
		Text string `json:"text"`
		Name string `json:"name"`
		URI  string `json:"uri"`
	}
	_ = json.Unmarshal(raw, &b)
	switch b.Type {
	case "text":
		return b.Text
	case "resource_link":
		return "[" + b.Name + ": " + b.URI + "]"
	default:
		return "[" + b.Type + "]"
	}
}

// text prints streamed text as it comes, starting a new line when the kind of content changes.
func (w *watcher) text(kind, s string) {
	if w.quiet || w.inv.json || s == "" {
		return
	}
	if kind != w.lastKind {
		w.endLine()
		if w.lastKind != "" {
			w.inv.printf("\n")
		}
	}
	w.inv.printf("%s", s)
	w.lastKind, w.atLineStart = kind, strings.HasSuffix(s, "\n")
}

// line prints a whole line of its own.
func (w *watcher) line(kind, s string) {
	w.text(kind, s+"\n")
}

func (w *watcher) endLine() {
	if !w.atLineStart && !w.quiet && !w.inv.json {
		w.inv.printf("\n")
		w.atLineStart = true
	}
}

// prompt sends ACP content as a prompt, and follows the turn it starts when asked.
func (w *watcher) prompt(blocks []map[string]any, follow bool) error {
	params := map[string]any{
		"sessionId":      w.id,
		"prompt":         blocks,
		"idempotencyKey": randomKey(),
	}
	var sent struct {
		Queued bool `json:"queued"`
	}
	err := w.c.Call(w.inv.ctx, "session/prompt", params, &sent)
	if isCode(err, codeNeedsPerson) && w.inv.canAsk() {
		// A refused prompt's key is released, so the same one is sent again.
		ok, askErr := w.inv.confirm("This prompt runs a command that changes plugins, MCP servers, settings, or permissions. Send it?")
		if askErr != nil || !ok {
			return askErr
		}
		params["byPerson"] = true
		err = w.c.Call(w.inv.ctx, "session/prompt", params, &sent)
	}
	if err != nil {
		return err
	}
	if !follow {
		switch {
		case w.inv.json:
			return w.inv.printJSON(map[string]any{"sent": true, "queued": sent.Queued, "sessionId": w.id})
		case sent.Queued:
			w.inv.printf("Queued. The session is in a turn, and gets it once the turn ends. Follow it with: trestle follow %s\n", w.id)
		default:
			w.inv.printf("Sent. Follow it with: trestle follow %s\n", w.id)
		}
		return nil
	}
	w.state, w.queued = "running", sent.Queued
	return w.untilTurnEnds()
}

func isCode(err error, code int) bool {
	var e *client.Error
	return errors.As(err, &e) && e.Code == code
}

func runFollow(inv *invocation, args []string) error {
	fs := inv.flags(true)
	live := fs.Bool("live", false, "")
	pos, err := inv.parse(fs, args, 1, 1)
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
	w := inv.watch(c, id, *live)
	// Read only, so following never opens a session in its line, and a terminal can still
	// resume it.
	if err := w.open(true); err != nil {
		return err
	}
	switch {
	case *live, w.busy():
		return w.untilTurnEnds()
	case w.state == "heldByTerminal":
		w.line("state", "[A terminal has this session open. Follow what it adds with --live]")
	}
	w.endLine()
	return nil
}
