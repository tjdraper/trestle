// Package imports reads sessions out of harnesses Trestle has no line for, as ACP updates the
// transcript draws, for trestle import (§14 of the plan).
package imports

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

// Source is a harness sessions are imported from.
type Source interface {
	// ID names the source to the runner, such as amp, and Name to a person.
	ID() string
	Name() string
	// List returns every session it has, which Read then reads one at a time.
	List(ctx context.Context) ([]Listed, error)
	Read(ctx context.Context, l Listed) (Session, error)
}

// Listed is a session as its source lists it.
type Listed struct {
	ID string
	// Revision changes whenever the session does.
	Revision string
	Title    string
	Cwd      string

	store openClawStore
}

// Session is a whole session, ready for the runner.
type Session struct {
	Title     string
	Cwd       string
	UpdatedAt time.Time
	Archived  bool
	Updates   []json.RawMessage
	// Missing counts what the source couldn't give, such as an image that wouldn't download.
	Missing int
}

// Run runs a harness's own command and returns what it printed.
type Run func(ctx context.Context, name string, args ...string) ([]byte, error)

// RunCommand is Run for the harness installed on this computer. dir is where it runs, so that a
// harness that reads the current folder's settings finds none.
func RunCommand(dir string) Run {
	return func(ctx context.Context, name string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: the harness the person asked to import from.
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("running %s: %w", name, err)
		}
		return out, nil
	}
}

// maxImage leaves room for an image, as base64, in one protocol message.
const maxImage = 11 << 20

// transcript builds a session's ACP updates.
type transcript struct {
	updates []json.RawMessage
	missing int
}

func (t *transcript) add(kind string, fields map[string]any) {
	fields["sessionUpdate"] = kind
	if update, err := json.Marshal(fields); err == nil {
		t.updates = append(t.updates, update)
	}
}

// message adds part of a message. Parts with the same messageID show as one message.
func (t *transcript) message(kind, messageID string, block map[string]any) {
	t.add(kind, map[string]any{"messageId": messageID, "content": block})
}

func (t *transcript) notice(severity, title string) {
	t.add("notice", map[string]any{"severity": severity, "title": title})
}

const (
	fromUser  = "user_message_chunk"
	fromAgent = "agent_message_chunk"
	thought   = "agent_thought_chunk"
)

func text(s string) map[string]any {
	return map[string]any{"type": "text", "text": s}
}

// image is an image block, or a line saying there was one when data isn't an image that fits.
func (t *transcript) image(data []byte, name string) map[string]any {
	mimeType := http.DetectContentType(data)
	if len(data) == 0 || len(data) > maxImage || !strings.HasPrefix(mimeType, "image/") {
		t.missing++
		return text("(The image " + name + " couldn’t be imported.)")
	}
	return map[string]any{"type": "image", "mimeType": mimeType, "data": base64.StdEncoding.EncodeToString(data)}
}

func content(block map[string]any) map[string]any {
	return map[string]any{"type": "content", "content": block}
}

// tool is a tool call that has finished.
type tool struct {
	id, title, kind string
	failed          bool
	command, path   string
	content         []map[string]any
}

func (t *transcript) tool(c tool) {
	status := "completed"
	if c.failed {
		status = "failed"
	}
	fields := map[string]any{"toolCallId": c.id, "title": c.title, "kind": c.kind, "status": status}
	if c.command != "" {
		fields["rawInput"] = map[string]any{"command": c.command}
	}
	if c.path != "" {
		fields["locations"] = []map[string]any{{"path": c.path}}
	}
	if len(c.content) > 0 {
		fields["content"] = c.content
	}
	t.add("tool_call", fields)
}

// headline is the first line of s, cut to fit a title.
func headline(s string) string {
	line, _, more := strings.Cut(strings.TrimSpace(s), "\n")
	runes := []rune(line)
	if len(runes) > 120 {
		return string(runes[:120]) + "…"
	}
	if more {
		return line + " …"
	}
	return line
}

// folder is the path a file URL names, or empty.
func folder(fileURL string) string {
	u, err := url.Parse(fileURL)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	return u.Path
}
