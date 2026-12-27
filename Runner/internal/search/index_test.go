package search

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/acp/acptest"
	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/sessions"
	"github.com/tjdraper/trestle/Runner/internal/settings"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

func TestMain(m *testing.M) {
	acptest.Main()
	os.Exit(m.Run())
}

const (
	sessionA = "claude:aaaaaaaa-0000-4000-8000-000000000001"
	sessionB = "claude:bbbbbbbb-0000-4000-8000-000000000002"
)

// startIndex runs a runner's index of its one line, claude, which agent plays, over the store at
// dbPath, until stop is called.
func startIndex(t *testing.T, agent acptest.Agent, dbPath string) (x *Index, stop func()) {
	t.Helper()
	lineDir := t.TempDir()
	manifest, _ := json.Marshal(map[string]any{"id": "claude", "name": "Claude", "agent": map[string]any{"command": agent.Command, "env": agent.Env},
		"oversight": map[string]any{"modes": []string{"default"}},
	})
	if err := os.WriteFile(filepath.Join(lineDir, "manifest.json"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	mf, err := lines.ReadManifest(lineDir)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	ctx, cancel := context.WithCancel(context.Background())
	registry := lines.NewRegistry(ctx, []lines.Manifest{mf}, lines.Options{
		Version: "test", Log: log, RestartDelay: 10 * time.Millisecond,
		Environment: func(context.Context) ([]string, error) { return []string{"PATH=/usr/bin:/bin"}, nil },
	})
	db, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	keeper, err := settings.Load(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	coordinator := sessions.New(ctx, registry, db, keeper, log)
	return New(db, coordinator, log), func() {
		cancel()
		coordinator.Wait()
		registry.Close()
		_ = db.Close()
	}
}

type hit struct {
	Session struct {
		SessionID string `json:"sessionId"`
	} `json:"session"`
	MessageID *string `json:"messageId"`
	Role      string  `json:"role"`
	Snippet   []struct {
		Text  string `json:"text"`
		Match bool   `json:"match"`
	} `json:"snippet"`
}

func search(t *testing.T, x *Index, p Params) []hit {
	t.Helper()
	var result any
	var e *sessions.Error
	x.Search(context.Background(), p, func(r any, err *sessions.Error) { result, e = r, err })
	if e != nil {
		t.Fatalf("searching %q: %v", p.Query, e)
	}
	body, _ := json.Marshal(result)
	var answer struct {
		Hits []hit `json:"hits"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		t.Fatal(err)
	}
	return answer.Hits
}

func ids(hits []hit) []string {
	out := []string{}
	for _, h := range hits {
		out = append(out, h.Session.SessionID)
	}
	return out
}

func TestIndexFindsStoredSessionsAndReadsOnlyWhatChangedAfterARestart(t *testing.T) {
	// Arrange
	agent := acptest.New(t, filepath.Join("testdata", "index.json"))
	dbPath := filepath.Join(t.TempDir(), "trestle.db")
	ctx := context.Background()
	x, stop := startIndex(t, agent, dbPath)

	// Act
	x.indexStored(ctx)
	acrossChunks := search(t, x, Params{Query: "date format"})
	phrase := search(t, x, Params{Query: `"date picker"`})
	since := search(t, x, Params{Query: "date", Since: "2026-12-11T00:00:00Z"})
	prefix := search(t, x, Params{Query: "acces"})
	otherLine := search(t, x, Params{Query: "date", LineID: "other"})
	var empty *sessions.Error
	x.Search(ctx, Params{Query: "  "}, func(_ any, e *sessions.Error) { empty = e })
	stop()

	x, stop = startIndex(t, agent, dbPath)
	defer stop()
	x.indexStored(ctx)
	added := search(t, x, Params{Query: "ISO weeks"})
	kept := search(t, x, Params{Query: "date format"})

	// Assert
	if got := ids(acrossChunks); !slices.Equal(got, []string{sessionA}) {
		t.Fatalf(`"date format" found %v, want only A, whose reply came in two chunks`, got)
	}
	h := acrossChunks[0]
	if h.MessageID == nil || *h.MessageID != "a1" || h.Role != "agent" {
		t.Errorf("the hit names message %v by %q, want a1 by the agent", h.MessageID, h.Role)
	}
	var matched []string
	for _, part := range h.Snippet {
		if part.Match {
			matched = append(matched, part.Text)
		}
	}
	if !slices.Equal(matched, []string{"date", "format", "format"}) {
		t.Errorf("the snippet %+v marks %q as matching", h.Snippet, matched)
	}
	for name, c := range map[string]struct{ got, want []string }{
		"a phrase":           {ids(phrase), []string{sessionB}},
		"since a time":       {ids(since), []string{sessionB}},
		"a word's start":     {ids(prefix), []string{sessionB}},
		"another line":       {ids(otherLine), []string{}},
		"after the restart":  {ids(added), []string{sessionA}},
		"what was read once": {ids(kept), []string{sessionA}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("searching for %s found %v, want %v", name, c.got, c.want)
		}
	}
	if empty == nil || empty.Code != -32602 {
		t.Errorf("an empty query answered %v, want -32602", empty)
	}
}

func TestImportedSessionsAreFoundUntilTheyreDeleted(t *testing.T) {
	// Arrange
	agent := acptest.New(t, filepath.Join("testdata", "index.json"))
	x, stop := startIndex(t, agent, filepath.Join(t.TempDir(), "trestle.db"))
	defer stop()
	ctx := t.Context()
	const imported = "imported-amp:T-1"
	bringIn := func(revision, text string) {
		var id string
		x.sessions.StartImport(ctx, sessions.ImportParams{
			Source: "amp", SourceName: "Amp", SourceID: "T-1", Revision: revision, UpdatedAt: "2026-11-20T09:30:00Z",
		}, func(r any, _ *sessions.Error) { id = r.(map[string]any)["importId"].(string) })
		update, _ := json.Marshal(map[string]any{
			"sessionUpdate": "agent_message_chunk", "messageId": "m1", "content": map[string]string{"type": "text", "text": text},
		})
		x.sessions.AppendImport(ctx, sessions.AppendParams{ImportID: id, Updates: []json.RawMessage{update}}, func(any, *sessions.Error) {})
		x.sessions.FinishImport(ctx, sessions.FinishParams{ImportID: id}, func(_ any, e *sessions.Error) {
			if e != nil {
				t.Fatal(e)
			}
		})
		x.indexStored(ctx)
	}

	// Act
	bringIn("1", "Use a hexagonal grid.")
	first := search(t, x, Params{Query: "hexagonal"})
	bringIn("2", "Use a triangular grid.")
	replaced, second := search(t, x, Params{Query: "hexagonal"}), search(t, x, Params{Query: "triangular"})
	x.sessions.Delete(ctx, imported, func(any, *sessions.Error) {})
	x.indexStored(ctx)
	deleted := search(t, x, Params{Query: "triangular"})

	// Assert
	if !slices.Equal(ids(first), []string{imported}) || *first[0].MessageID != "m1" {
		t.Errorf("the import is found as %+v", first)
	}
	if len(replaced) != 0 || !slices.Equal(ids(second), []string{imported}) {
		t.Errorf("after importing again, the old text finds %v and the new %v", ids(replaced), ids(second))
	}
	if len(deleted) != 0 {
		t.Errorf("once deleted, it's still found: %v", ids(deleted))
	}
}
