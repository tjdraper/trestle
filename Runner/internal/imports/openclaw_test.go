package imports

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// openClawTables are the parts of OpenClaw's own schema the import reads, as OpenClaw 2026.12.8
// makes them.
const openClawTables = `
	CREATE TABLE session_nodes (session_key TEXT PRIMARY KEY, entry_json TEXT NOT NULL, label TEXT, display_name TEXT, archived_at INTEGER);
	CREATE TABLE session_windows (session_id TEXT PRIMARY KEY, session_key TEXT NOT NULL);
	CREATE TABLE transcript_events (session_id TEXT NOT NULL, seq INTEGER NOT NULL, event_json TEXT, created_at INTEGER NOT NULL,
		event_zstd BLOB, message_role TEXT, PRIMARY KEY (session_id, seq));
	CREATE TABLE session_transcript_active_events (session_id TEXT NOT NULL, active_position INTEGER NOT NULL, event_seq INTEGER NOT NULL);
	INSERT INTO session_nodes VALUES
		('chat', '{"spawnedCwd":"/sermons"}', '', 'Sermon 14', 1797907509918), ('cron', '{}', 'Nightly', NULL, NULL);
	INSERT INTO session_windows VALUES ('s1', 'chat'), ('s2', 'cron');`

func openClawHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	folder := filepath.Join(home, "agents", "main", "agent")
	inbound := filepath.Join(home, "media", "inbound")
	for _, dir := range []string{folder, inbound} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(inbound, "a b---1.png"), []byte(png), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "openclaw-agent.sqlite")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(t.Context(), openClawTables); err != nil {
		t.Fatal(err)
	}
	encoder, _ := zstd.NewWriter(nil)
	for seq, e := range []struct {
		role, json     string
		packed, active bool
	}{
		{"", `{"type":"session","id":"s1","cwd":"/elsewhere","timestamp":"2026-12-07T16:50:00Z"}`, false, false},
		{"user", `{"type":"message","id":"m1","timestamp":"2026-12-07T16:51:00Z","message":{"role":"user","content":"Look at these","__openclaw":{"media":[
			{"url":"media://inbound/a b---1.png","contentType":"image/png","kind":"image","fileName":"a b.png"},
			{"url":"media://inbound/plan---2.pdf","contentType":"application/pdf","kind":"document","fileName":"plan.pdf","sizeBytes":9},
			{"url":"media://inbound/../../openclaw.json","contentType":"image/png","kind":"image","fileName":"sneaky.png"}]}}}`, false, true},
		{"assistant", `{"type":"message","id":"taken-back","timestamp":"2026-12-07T16:52:00Z","message":{"role":"assistant","content":[{"type":"text","text":"Taken back."}]}}`, false, false},
		{"assistant", `{"type":"message","id":"m2","timestamp":"2026-12-07T16:53:00Z","message":{"role":"assistant","content":[{"type":"text","text":"I see."}]}}`, true, true},
		{"user", `{"type":"message","id":"m3","timestamp":"2026-12-07T16:54:00Z","message":{"role":"user","kind":"exec","content":"Exec completed (tide-pin, code 0):\ndone"}}`, false, true},
	} {
		var plain, packed, role any
		if e.packed {
			packed = encoder.EncodeAll([]byte(e.json), nil)
		} else {
			plain = e.json
		}
		if e.role != "" {
			role = e.role
		}
		if _, err := db.ExecContext(t.Context(), "INSERT INTO transcript_events VALUES ('s1', ?, ?, ?, ?, ?)", seq, plain, 1000+seq, packed, role); err != nil {
			t.Fatal(err)
		}
		if e.active {
			if _, err := db.ExecContext(t.Context(), "INSERT INTO session_transcript_active_events VALUES ('s1', ?, ?)", seq, seq); err != nil {
				t.Fatal(err)
			}
		}
	}
	return path
}

func TestOpenClawsSessionsComeFromItsDatabase(t *testing.T) {
	// Arrange
	path := openClawHome(t)
	claw := OpenClaw{Run: func(context.Context, string, ...string) ([]byte, error) {
		return json.Marshal(map[string]any{"stores": []any{map[string]string{"agentId": "main", "path": path}}})
	}}

	// Act
	listed, err := claw.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 {
		t.Fatalf("listed %+v, want only the session with messages", listed)
	}
	s, err := claw.Read(t.Context(), listed[0])
	if err != nil {
		t.Fatal(err)
	}

	// Assert
	if listed[0].ID != "s1" || s.Title != "Sermon 14" || s.Cwd != "/sermons" || !s.Archived || s.UpdatedAt.Format("15:04") != "16:54" {
		t.Errorf("read %+v as %q in %q, archived %v, updated %v", listed[0], s.Title, s.Cwd, s.Archived, s.UpdatedAt)
	}
	want := strings.Join([]string{
		"user_message_chunk | m1 | text(Look at these)",
		"user_message_chunk | m1 | image(image/png)",
		"user_message_chunk | m1 | resource_link(application/pdfplan.pdf)",
		"user_message_chunk | m1 | text((The file sneaky.png couldn’t be imported.))",
		"agent_message_chunk | m2 | text(I see.)",
		"tool_call | execute | Exec completed (tide-pin, code 0): | completed | text(done)",
	}, "\n")
	if got := shapes(t, s); got != want {
		t.Errorf("got:\n%s\n\nwant:\n%s", got, want)
	}
}
