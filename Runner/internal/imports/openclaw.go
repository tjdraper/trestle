package imports

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	// The pure-Go driver keeps the Linux binary static, with no cgo.
	_ "modernc.org/sqlite"
)

// openClawVersion goes up when what's made of a session changes, as ampVersion does.
const openClawVersion = "1"

// OpenClaw reads OpenClaw's sessions out of its own databases, one for each agent. Its only
// export, export-trajectory, is redacted and limited in size.
type OpenClaw struct {
	Run Run
}

// openClawStore is one agent's database.
type openClawStore struct {
	Path string `json:"path"`
}

// ID names the source to the runner.
func (OpenClaw) ID() string { return "openclaw" }

// Name names the source to a person.
func (OpenClaw) Name() string { return "OpenClaw" }

// open opens the database for reading only, since OpenClaw may be running.
func (s openClawStore) open() (*sql.DB, error) {
	dsn := url.URL{Scheme: "file", Path: s.Path, RawQuery: "mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, fmt.Errorf("opening OpenClaw's database: %w", err)
	}
	return db, nil
}

// media is the folder that holds what was attached to messages, next to the agents' folder.
func (s openClawStore) media() string {
	return filepath.Join(filepath.Dir(s.Path), "..", "..", "..", "media", "inbound")
}

// List returns every session with a message, those a session was reset from included.
func (o OpenClaw) List(ctx context.Context) ([]Listed, error) {
	out, err := o.Run(ctx, "openclaw", "sessions", "--json", "--limit", "all", "--all-agents")
	if err != nil {
		return nil, err
	}
	var answer struct {
		Stores []openClawStore `json:"stores"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		return nil, fmt.Errorf("reading OpenClaw's list of sessions: %w", err)
	}
	var all []Listed
	for _, s := range answer.Stores {
		listed, err := s.list(ctx)
		if err != nil {
			return nil, err
		}
		all = append(all, listed...)
	}
	return all, nil
}

func (s openClawStore) list(ctx context.Context) ([]Listed, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	rows, err := db.QueryContext(ctx, `SELECT w.session_id, count(*), max(e.seq), max(e.created_at),
			coalesce(nullif(n.label, ''), nullif(n.display_name, ''), ''), coalesce(json_extract(n.entry_json, '$.spawnedCwd'), '')
		FROM session_windows w
		JOIN session_nodes n ON n.session_key = w.session_key
		JOIN transcript_events e ON e.session_id = w.session_id
		WHERE e.message_role IS NOT NULL
		GROUP BY w.session_id ORDER BY max(e.created_at) DESC`)
	if err != nil {
		return nil, fmt.Errorf("listing OpenClaw's sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var all []Listed
	for rows.Next() {
		l := Listed{store: s}
		var count, last, at int64
		if err := rows.Scan(&l.ID, &count, &last, &at, &l.Title, &l.Cwd); err != nil {
			return nil, fmt.Errorf("listing OpenClaw's sessions: %w", err)
		}
		l.Title = headline(l.Title)
		l.Revision = fmt.Sprintf("%s:%d:%d:%d", openClawVersion, count, last, at)
		all = append(all, l)
	}
	return all, rows.Err()
}

type openClawEvent struct {
	Type      string    `json:"type"`
	ID        string    `json:"id"`
	Cwd       string    `json:"cwd"`
	Timestamp time.Time `json:"timestamp"`
	Message   *struct {
		Role     string          `json:"role"`
		Kind     string          `json:"kind"`
		Content  json.RawMessage `json:"content"`
		OpenClaw struct {
			Media []openClawMedia `json:"media"`
		} `json:"__openclaw"`
		ErrorMessage string `json:"errorMessage"`
	} `json:"message"`
}

type openClawMedia struct {
	URL         string `json:"url"`
	ContentType string `json:"contentType"`
	Kind        string `json:"kind"`
	FileName    string `json:"fileName"`
	SizeBytes   int64  `json:"sizeBytes"`
}

// Read reads a session's messages. OpenClaw keeps only those: when it runs Claude Code, the tool
// calls are in Claude's own transcript.
func (o OpenClaw) Read(ctx context.Context, l Listed) (Session, error) {
	db, err := l.store.open()
	if err != nil {
		return Session{}, err
	}
	defer func() { _ = db.Close() }()
	session := Session{Title: l.Title, Cwd: l.Cwd}
	if err := db.QueryRowContext(ctx, `SELECT n.archived_at IS NOT NULL FROM session_windows w
		JOIN session_nodes n ON n.session_key = w.session_key WHERE w.session_id = ?`, l.ID).Scan(&session.Archived); err != nil {
		return Session{}, fmt.Errorf("reading an OpenClaw session: %w", err)
	}
	// A message that was edited or taken back stays in the table, outside the active ones. The
	// session's first event isn't a message, and is never among them.
	rows, err := db.QueryContext(ctx, `SELECT e.event_json, e.event_zstd FROM transcript_events e
		LEFT JOIN session_transcript_active_events a ON a.session_id = e.session_id AND a.event_seq = e.seq
		WHERE e.session_id = ?1 AND (a.event_seq IS NOT NULL OR e.message_role IS NULL
			OR NOT EXISTS (SELECT 1 FROM session_transcript_active_events WHERE session_id = ?1))
		ORDER BY coalesce(a.active_position, -1), e.seq`, l.ID)
	if err != nil {
		return Session{}, fmt.Errorf("reading an OpenClaw session: %w", err)
	}
	defer func() { _ = rows.Close() }()
	decoder, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1))
	if err != nil {
		return Session{}, fmt.Errorf("reading an OpenClaw session: %w", err)
	}
	defer decoder.Close()

	var t transcript
	for rows.Next() {
		var plain sql.NullString
		var packed []byte
		if err := rows.Scan(&plain, &packed); err != nil {
			return Session{}, fmt.Errorf("reading an OpenClaw session: %w", err)
		}
		event := []byte(plain.String)
		if !plain.Valid {
			if event, err = decoder.DecodeAll(packed, nil); err != nil || len(event) == 0 {
				// OpenClaw moved it out of the table.
				t.missing++
				t.notice("warning", "A message couldn’t be imported.")
				continue
			}
		}
		var e openClawEvent
		if err := json.Unmarshal(event, &e); err != nil {
			return Session{}, fmt.Errorf("reading an OpenClaw message: %w", err)
		}
		if session.Cwd == "" {
			session.Cwd = e.Cwd
		}
		if e.Timestamp.After(session.UpdatedAt) {
			session.UpdatedAt = e.Timestamp
		}
		if e.Message != nil {
			t.addOpenClaw(e, l.store.media())
		}
	}
	session.Updates, session.Missing = t.updates, t.missing
	return session, rows.Err()
}

func (t *transcript) addOpenClaw(e openClawEvent, mediaFolder string) {
	m := e.Message
	var blocks []map[string]any
	var whole string
	if json.Unmarshal(m.Content, &whole) == nil {
		blocks = []map[string]any{text(whole)}
	} else {
		_ = json.Unmarshal(m.Content, &blocks)
	}
	if m.Kind == "exec" {
		// OpenClaw tells the agent how a background command ended as if the person had written it.
		title, output, _ := strings.Cut(whole, "\n")
		c := tool{id: e.ID, title: headline(title), kind: "execute"}
		if strings.TrimSpace(output) != "" {
			c.content = append(c.content, content(text(output)))
		}
		t.tool(c)
		return
	}
	kind := fromUser
	if m.Role != "user" {
		kind = fromAgent
	}
	for i, b := range blocks {
		switch b["type"] {
		case "text":
			if s, _ := b["text"].(string); strings.TrimSpace(s) != "" {
				t.message(kind, e.ID, text(s))
			}
		case "thinking":
			if s, _ := b["thinking"].(string); strings.TrimSpace(s) != "" {
				t.message(thought, e.ID, text(s))
			}
		default:
			t.add("openclaw_"+fmt.Sprint(b["type"]), map[string]any{"messageId": e.ID + "-" + strconv.Itoa(i), "block": b})
		}
	}
	for _, a := range m.OpenClaw.Media {
		t.message(kind, e.ID, t.media(a, mediaFolder))
	}
	if m.ErrorMessage != "" {
		t.notice("error", m.ErrorMessage)
	}
}

func (t *transcript) media(a openClawMedia, mediaFolder string) map[string]any {
	name, inbound := strings.CutPrefix(a.URL, "media://inbound/")
	if decoded, err := url.PathUnescape(name); err == nil {
		name = decoded
	}
	// Only a name in OpenClaw's own folder, never a path out of it.
	if !inbound || name != filepath.Base(name) || name == ".." {
		t.missing++
		return text("(The file " + a.FileName + " couldn’t be imported.)")
	}
	file := filepath.Join(mediaFolder, name)
	if a.Kind != "image" {
		link := url.URL{Scheme: "file", Path: file}
		return map[string]any{"type": "resource_link", "uri": link.String(), "name": a.FileName, "mimeType": a.ContentType, "size": a.SizeBytes}
	}
	data, err := os.ReadFile(file) //nolint:gosec // G304: a file in OpenClaw's media folder, by its name alone.
	if err != nil {
		data = nil
	}
	return t.image(data, a.FileName)
}
