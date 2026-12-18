package cli

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"strings"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// summary is a session as the session list has it (Protocol/spec.md §8).
type summary struct {
	SessionID string `json:"sessionId"`
	LineID    string `json:"lineId"`
	Cwd       string `json:"cwd"`
	Title     string `json:"title"`
	UpdatedAt string `json:"updatedAt"`
	State     string `json:"state"`
	Unread    bool   `json:"unread"`
	Archived  bool   `json:"archived"`
}

// resumeCommand is the command that continues a session in a terminal, or "" when there's none.
// Claude's own picker lists only sessions an interactive claude started, so it never shows the
// ones Trestle starts (§6 of the plan).
func resumeCommand(s summary) string {
	harnessID, ok := strings.CutPrefix(s.SessionID, "claude:")
	if s.LineID != "claude" || !ok || s.Cwd == "" {
		return ""
	}
	return "cd " + shellQuote(s.Cwd) + " && claude --resume " + harnessID
}

// shellQuote quotes s for bash, zsh, and fish alike.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// withResume is a session's summary as JSON output gives it: the runner's, with resume added.
func withResume(raw json.RawMessage) (map[string]any, summary, error) {
	var s summary
	var fields map[string]any
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, s, fmt.Errorf("decoding a session: %w", err)
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, s, fmt.Errorf("decoding a session: %w", err)
	}
	if cmd := resumeCommand(s); cmd != "" {
		fields["resume"] = cmd
	}
	return fields, s, nil
}

func runStatus(inv *invocation, args []string) error {
	if _, err := inv.parse(inv.flags(true), args, 0, 0); err != nil {
		return err
	}
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	var status struct {
		Runner json.RawMessage `json:"runner"`
	}
	var list struct {
		Lines []json.RawMessage `json:"lines"`
	}
	if err := c.Call(inv.ctx, "runner/status", nil, &status); err != nil {
		return err
	}
	if err := c.Call(inv.ctx, "lines/list", nil, &list); err != nil {
		return err
	}
	if inv.json {
		return inv.printJSON(map[string]any{"runner": status.Runner, "lines": list.Lines})
	}

	var r struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		OS      string `json:"os"`
		Arch    string `json:"arch"`
	}
	_ = json.Unmarshal(status.Runner, &r)
	inv.printf("%s: runner %s on %s %s\n", r.Name, r.Version, r.OS, r.Arch)
	for _, raw := range list.Lines {
		var l struct {
			LineID  string `json:"lineId"`
			Name    string `json:"name"`
			State   string `json:"state"`
			Harness *struct {
				Version          string `json:"version"`
				Latest           string `json:"latest"`
				LoginShell       string `json:"loginShell"`
				LoginShellFailed bool   `json:"loginShellFailed"`
			} `json:"harness"`
			Login struct {
				State string `json:"state"`
			} `json:"login"`
		}
		_ = json.Unmarshal(raw, &l)
		state := map[string]string{"harnessMissing": "harness not found", "harnessTooOld": "harness too old"}[l.State]
		if state == "" {
			state = l.State
		}
		if h := l.Harness; l.State == "harnessMissing" && h != nil && h.LoginShellFailed {
			state += " (the login shell couldn't be read; on a Mac, look for a privacy prompt for Trestle)"
		} else if l.State == "harnessMissing" && h != nil && h.LoginShell != "" {
			state += " on " + h.LoginShell + "'s login PATH"
		}
		if l.Harness != nil && l.Harness.Version != "" {
			state += ", harness " + l.Harness.Version
		}
		if l.Harness != nil && l.Harness.Latest != "" {
			state += " (" + l.Harness.Latest + " is out)"
		}
		login := map[string]string{
			"authenticated":   "logged in",
			"unauthenticated": "not logged in (trestle login " + l.LineID + ")",
			"not_required":    "no login needed",
		}[l.Login.State]
		if login == "" {
			login = "login unknown"
		}
		inv.printf("%s (%s): %s, %s\n", l.Name, l.LineID, state, login)
	}
	return nil
}

func runProjects(inv *invocation, args []string) error {
	pos, err := inv.parse(inv.flags(true), args, 0, 2)
	if err != nil {
		return err
	}
	if len(pos) > 0 && (len(pos) != 2 || pos[0] != "favorite" && pos[0] != "unfavorite") {
		return usageError("say favorite or unfavorite, and a project")
	}
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	if len(pos) == 2 {
		id, err := inv.projectID(c, pos[1])
		if err != nil {
			return err
		}
		return c.Call(inv.ctx, "projects/organize", map[string]any{"projectId": id, "favorite": pos[0] == "favorite"}, nil)
	}
	var list struct {
		Projects []json.RawMessage `json:"projects"`
	}
	if err := c.Call(inv.ctx, "projects/list", nil, &list); err != nil {
		return err
	}
	if inv.json {
		return inv.printJSON(list)
	}
	if len(list.Projects) == 0 {
		inv.printf("No projects yet.\n")
	}
	for _, raw := range list.Projects {
		var p struct {
			Path         string `json:"path"`
			SessionCount int    `json:"sessionCount"`
			Favorite     bool   `json:"favorite"`
		}
		_ = json.Unmarshal(raw, &p)
		favorite := ""
		if p.Favorite {
			favorite = ", favorite"
		}
		inv.printf("%s (%d sessions%s)\n", p.Path, p.SessionCount, favorite)
	}
	return nil
}

// listSessions returns every session the list has, through all its pages.
func (inv *invocation) listSessions(c *client.Client, filters map[string]any) ([]json.RawMessage, error) {
	var all []json.RawMessage
	var cursor *string
	for {
		params := map[string]any{}
		for k, v := range filters {
			params[k] = v
		}
		if cursor != nil {
			params["cursor"] = *cursor
		}
		var page struct {
			Sessions   []json.RawMessage `json:"sessions"`
			NextCursor *string           `json:"nextCursor"`
		}
		if err := c.Call(inv.ctx, "sessions/list", params, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Sessions...)
		if page.NextCursor == nil {
			return all, nil
		}
		cursor = page.NextCursor
	}
}

func runSessions(inv *invocation, args []string) error {
	fs := inv.flags(true)
	state := fs.String("state", "", "")
	line := fs.String("line", "", "")
	archived := fs.Bool("archived", false, "")
	if _, err := inv.parse(fs, args, 0, 0); err != nil {
		return err
	}
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	filters := map[string]any{"archived": *archived}
	if *state != "" {
		filters["state"] = *state
	}
	if *line != "" {
		filters["lineId"] = *line
	}
	raws, err := inv.listSessions(c, filters)
	if err != nil {
		return err
	}

	out := make([]map[string]any, 0, len(raws))
	for _, raw := range raws {
		fields, s, err := withResume(raw)
		if err != nil {
			return err
		}
		if inv.json {
			out = append(out, fields)
			continue
		}
		title := s.Title
		if title == "" {
			title = "(no title)"
		}
		status := s.State
		if s.Unread {
			status += ", unread"
		}
		inv.printf("%s  %s  %s  %s\n", s.SessionID, status, localTime(s.UpdatedAt), title)
		if cmd := resumeCommand(s); cmd != "" {
			inv.printf("    %s\n", cmd)
		} else if s.Cwd != "" {
			inv.printf("    in %s\n", s.Cwd)
		}
	}
	if inv.json {
		return inv.printJSON(map[string]any{"sessions": out})
	}
	if len(raws) == 0 {
		inv.printf("No sessions.\n")
	}
	return nil
}

func localTime(rfc3339 string) string {
	t, err := time.Parse(time.RFC3339Nano, rfc3339)
	if err != nil {
		return rfc3339
	}
	return t.Local().Format("2006-01-02 15:04")
}

// resolve turns a session the person named into its full ID. A full ID has the line's ID before
// a colon. Anything else is the start of a harness's session ID, which has to match exactly one.
func (inv *invocation) resolve(c *client.Client, name string) (string, error) {
	if strings.Contains(name, ":") {
		return name, nil
	}
	raws, err := inv.listSessions(c, nil)
	if err != nil {
		return "", err
	}
	var matches []string
	for _, raw := range raws {
		var s summary
		_ = json.Unmarshal(raw, &s)
		if _, harnessID, _ := strings.Cut(s.SessionID, ":"); strings.HasPrefix(harnessID, name) {
			matches = append(matches, s.SessionID)
		}
	}
	switch len(matches) {
	case 0:
		return "", &client.Error{Code: codeNotFound, Message: "There's no session whose ID starts with " + name + "."}
	case 1:
		return matches[0], nil
	default:
		return "", usageError(fmt.Sprintf("%d sessions start with %s, so give more of the ID", len(matches), name))
	}
}

func runNew(inv *invocation, args []string) error {
	fs := inv.flags(true)
	line := fs.String("line", "claude", "")
	cwd := fs.String("cwd", ".", "")
	follow := fs.Bool("follow", false, "")
	model := fs.String("model", "", "")
	effort := fs.String("effort", "", "")
	mode := fs.String("mode", "", "")
	var attach attachFlag
	fs.Var(&attach, "attach", "")
	words, err := inv.parse(fs, args, 0, -1)
	if err != nil {
		return err
	}
	dir, err := filepath.Abs(*cwd)
	if err != nil {
		return fmt.Errorf("finding the folder: %w", err)
	}
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()

	var opened struct {
		Session json.RawMessage `json:"session"`
	}
	if err := c.Call(inv.ctx, "session/new", map[string]any{"lineId": *line, "cwd": dir}, &opened); err != nil {
		return err
	}
	fields, s, err := withResume(opened.Session)
	if err != nil {
		return err
	}
	if err := inv.startAs(c, s.SessionID, *model, *effort, *mode); err != nil {
		return err
	}
	link := sessionLink(c.Runner().KeyHash, s.SessionID)
	if inv.json {
		answer := map[string]any{"session": fields}
		if link != "" {
			answer["link"] = link
		}
		if err := inv.printJSON(answer); err != nil {
			return err
		}
	} else {
		inv.printf("Started %s in %s.\n", s.SessionID, s.Cwd)
		if link != "" {
			inv.printf("Open it in Trestle: %s\n", link)
		}
		if cmd := resumeCommand(s); cmd != "" {
			inv.printf("Once it's idle and Trestle has closed it, continue it in a terminal with:\n    %s\n", cmd)
		}
	}
	text := strings.Join(words, " ")
	if text == "" && len(attach) == 0 {
		return nil
	}
	blocks, err := inv.promptBlocks(c, s.SessionID, text, attach)
	if err != nil {
		return err
	}
	// session/new already made this connection follow the session.
	w := inv.watch(c, s.SessionID, false)
	return w.prompt(blocks, *follow)
}

// startAs sets a new session's model, effort, and mode before its first prompt. A mode with less
// oversight needs a person, as switching to it later does.
func (inv *invocation) startAs(c *client.Client, id, model, effort, mode string) error {
	for _, option := range []struct{ id, value string }{{"model", model}, {"effort", effort}} {
		if option.value == "" {
			continue
		}
		params := map[string]any{"sessionId": id, "configId": option.id, "value": option.value}
		if _, err := inv.setOversight(c, "session/setOption", params, option.id+" "+option.value); err != nil {
			return fmt.Errorf("started %s, but couldn't set its %s to %s: %w", id, option.id, option.value, err)
		}
	}
	if mode == "" {
		return nil
	}
	switched, err := inv.setOversight(c, "session/setMode", map[string]any{"sessionId": id, "modeId": mode}, "the "+mode+" mode")
	if err != nil {
		return fmt.Errorf("started %s, but couldn't switch it to the %s mode: %w", id, mode, err)
	}
	if !switched {
		return failure("Started " + id + ", but left it in its own mode.")
	}
	return nil
}

func runSend(inv *invocation, args []string) error {
	fs := inv.flags(true)
	follow := fs.Bool("follow", false, "")
	var attach attachFlag
	fs.Var(&attach, "attach", "")
	words, err := inv.parse(fs, args, 1, -1)
	if err != nil {
		return err
	}
	text := strings.Join(words[1:], " ")
	if text == "-" || text == "" && len(attach) == 0 {
		in, err := io.ReadAll(inv.env.Stdin)
		if err != nil {
			return fmt.Errorf("reading the prompt: %w", err)
		}
		text = string(in)
	}
	if strings.TrimSpace(text) == "" && len(attach) == 0 {
		return usageError("the prompt is empty")
	}
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	id, err := inv.resolve(c, words[0])
	if err != nil {
		return err
	}
	blocks, err := inv.promptBlocks(c, id, text, attach)
	if err != nil {
		return err
	}
	w := inv.watch(c, id, false)
	if *follow {
		if err := w.open(false); err != nil {
			return err
		}
	}
	return w.prompt(blocks, *follow)
}

func randomKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// sessionCommand connects and runs one request about the session named in its one argument.
func sessionCommand(inv *invocation, args []string, method string) error {
	pos, err := inv.parse(inv.flags(true), args, 1, 1)
	if err != nil {
		return err
	}
	return inv.onSession(pos[0], method, nil)
}

func (inv *invocation) onSession(name, method string, params map[string]any) error {
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	id, err := inv.resolve(c, name)
	if err != nil {
		return err
	}
	if params == nil {
		params = map[string]any{}
	}
	params["sessionId"] = id
	return c.Call(inv.ctx, method, params, nil)
}

// marks are what trestle mark can say about a session, as session/organize takes them.
var marks = map[string]map[string]any{
	"read": {"read": true}, "unread": {"read": false},
	"pinned": {"pinned": true}, "unpinned": {"pinned": false},
	"archived": {"archived": true}, "unarchived": {"archived": false},
}

func runMark(inv *invocation, args []string) error {
	pos, err := inv.parse(inv.flags(true), args, 2, 2)
	if err != nil {
		return err
	}
	params, ok := marks[pos[1]]
	if !ok {
		return usageError("a session can be marked read, unread, pinned, unpinned, archived, or unarchived")
	}
	return inv.onSession(pos[0], "session/organize", maps.Clone(params))
}

func runCancel(inv *invocation, args []string) error {
	return sessionCommand(inv, args, "session/cancel")
}

func runDelete(inv *invocation, args []string) error {
	fs := inv.flags(true)
	yes := fs.Bool("yes", false, "")
	pos, err := inv.parse(fs, args, 1, 1)
	if err != nil {
		return err
	}
	if !*yes {
		if !inv.canAsk() {
			return usageError("without a terminal to confirm at, deleting needs --yes")
		}
		ok, err := inv.confirm("Delete " + pos[0] + "? This deletes it in its harness too, and can't be undone.")
		if err != nil || !ok {
			return err
		}
	}
	return inv.onSession(pos[0], "session/delete", nil)
}
