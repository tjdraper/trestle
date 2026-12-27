package sessions

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

const importedAmp = "imported-amp:T-1"

func chunkOf(kind, id, text string) json.RawMessage {
	update, _ := json.Marshal(map[string]any{"sessionUpdate": kind, "messageId": id, "content": map[string]string{"type": "text", "text": text}})
	return update
}

// importThread imports T-1 from Amp with these updates, and returns its summary.
func importThread(t *testing.T, m *Coordinator, archived bool, updates ...json.RawMessage) map[string]any {
	t.Helper()
	ctx := t.Context()
	started, e := call(func(a Answer) {
		m.StartImport(ctx, ImportParams{
			Source: "amp", SourceName: "Amp", SourceID: "T-1", Revision: "r",
			Title: "Plan the app", Cwd: "/Users/example/app", UpdatedAt: "2026-11-20T09:30:00Z",
		}, a)
	})
	if e != nil {
		t.Fatal(e)
	}
	id := started.(map[string]any)["importId"].(string)
	for _, u := range updates {
		if _, e := call(func(a Answer) { m.AppendImport(ctx, AppendParams{ImportID: id, Updates: []json.RawMessage{u}}, a) }); e != nil {
			t.Fatal(e)
		}
	}
	finished, e := call(func(a Answer) { m.FinishImport(ctx, FinishParams{ImportID: id, Archived: archived}, a) })
	if e != nil {
		t.Fatal(e)
	}
	return finished.(map[string]any)["session"].(map[string]any)
}

func listedIDs(m *Coordinator, p ListParams) []string {
	matched, _ := m.Matching(context.Background(), p)
	var ids []string
	for _, s := range matched {
		ids = append(ids, s["sessionId"].(string))
	}
	return ids
}

func TestAnImportedSessionIsListedOpenedAndOnlyRead(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "idle.json")
	ctx := t.Context()
	mac := newFollower("mac", true)

	// Act
	summary := importThread(t, m, true, chunkOf("user_message_chunk", "u1", "What first?"), chunkOf("agent_message_chunk", "a1", "Save a note."))
	opened, openErr := call(func(a Answer) { m.Open(ctx, mac, OpenParams{SessionID: importedAmp}, a) })
	refused := map[string]*Error{}
	p := prompt("go on")
	p.SessionID = importedAmp
	for name, op := range map[string]func(Answer){
		"session/prompt":  func(a Answer) { m.Prompt(ctx, mac, p, a) },
		"session/cancel":  func(a Answer) { m.Cancel(ctx, importedAmp, a) },
		"session/setMode": func(a Answer) { m.SetMode(ctx, mac, SetModeParams{SessionID: importedAmp, ModeID: "plan"}, a) },
		"session/setOption": func(a Answer) {
			m.SetOption(ctx, mac, SetModeParams{SessionID: importedAmp, ConfigID: "model", Value: json.RawMessage(`"x"`)}, a)
		},
		"session/setTitle": func(a Answer) { m.SetTitle(ctx, importedAmp, "New", a) },
		"session/takeOver": func(a Answer) { m.TakeOver(ctx, importedAmp, a) },
	} {
		_, refused[name] = call(op)
	}
	_, missing := call(func(a Answer) { m.Open(ctx, mac, OpenParams{SessionID: "imported-amp:T-9"}, a) })

	// Assert
	want := map[string]any{"lineId": "imported-amp", "imported": true, "importedFrom": "Amp", "archived": true, "unread": false, "state": StateClosed, "title": "Plan the app"}
	for key, value := range want {
		if summary[key] != value {
			t.Errorf("the summary's %s is %v, want %v", key, summary[key], value)
		}
	}
	if openErr != nil || opened.(map[string]any)["replay"] != "full" {
		t.Fatalf("opening it got %v, %v", opened, openErr)
	}
	if got := mac.texts(importedAmp, "agent_message_chunk"); !slices.Equal(got, []string{"Save a note."}) {
		t.Errorf("the follower got the replies %q", got)
	}
	for name, e := range refused {
		if e != errImported {
			t.Errorf("%s got %v, want it refused as imported", name, e)
		}
	}
	if missing == nil || missing.Code != codeNotFound {
		t.Errorf("one that was never imported got %v, want notFound", missing)
	}
	for name, c := range map[string]struct {
		p    ListParams
		want bool
	}{"every line": {ListParams{}, true}, "its source": {ListParams{LineID: "imported-amp"}, true}, "another line": {ListParams{LineID: "claude"}, false}} {
		if got := slices.Contains(listedIDs(m, c.p), importedAmp); got != c.want {
			t.Errorf("listing %s has it: %v, want %v", name, got, c.want)
		}
	}
}

func TestImportingAgainReplacesWhatAFollowerSees(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "idle.json")
	mac := newFollower("mac", true)
	importThread(t, m, false, chunkOf("agent_message_chunk", "a1", "First."))
	if _, e := call(func(a Answer) { m.Open(t.Context(), mac, OpenParams{SessionID: importedAmp}, a) }); e != nil {
		t.Fatal(e)
	}

	// Act
	importThread(t, m, false, chunkOf("agent_message_chunk", "a1", "First."), chunkOf("agent_message_chunk", "a2", "Second."))

	// Assert
	mac.waitFor(t, "a reset", func(m message) bool { return m.Method == "session/reset" && m.Params["reason"] == "rewritten" })
	if got := mac.texts(importedAmp, "agent_message_chunk"); !slices.Equal(got, []string{"First.", "First.", "Second."}) {
		t.Errorf("the follower got %q, want the first import and then all of the second", got)
	}
	if ids := listedIDs(m, ListParams{LineID: "imported-amp"}); len(ids) != 1 {
		t.Errorf("importing it twice lists %v", ids)
	}
}

func TestDeletingAnImportedSessionIsRemembered(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "idle.json")
	mac := newFollower("mac", true)
	importThread(t, m, false, chunkOf("agent_message_chunk", "a1", "First."))
	if _, e := call(func(a Answer) { m.Open(t.Context(), mac, OpenParams{SessionID: importedAmp}, a) }); e != nil {
		t.Fatal(e)
	}

	// Act
	_, e := call(func(a Answer) { m.Delete(t.Context(), importedAmp, a) })
	kept, _ := call(func(a Answer) { m.ListImports(t.Context(), "amp", a) })

	// Assert
	if e != nil {
		t.Fatal(e)
	}
	mac.waitFor(t, "that it's deleted", func(m message) bool { return m.Method == "session/state" && m.Params["deleted"] == true })
	if ids := listedIDs(m, ListParams{LineID: "imported-amp"}); ids != nil {
		t.Errorf("it's still listed: %v", ids)
	}
	imports := kept.(map[string]any)["imports"].([]map[string]any)
	if len(imports) != 1 || imports[0]["deleted"] != true {
		t.Errorf("an importer is told %v, want that it was deleted", imports)
	}
	left := 0
	_ = m.store.ImportedUpdates(t.Context(), importedAmp, func(json.RawMessage) { left++ })
	if left != 0 {
		t.Errorf("the store still holds %d of its updates", left)
	}
}

func TestAnImportShowsNothingUntilItsWhole(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "idle.json")
	ctx, disconnect := context.WithCancel(t.Context())
	start := ImportParams{Source: "amp", SourceName: "Amp", SourceID: "T-1", Revision: "r", UpdatedAt: "2026-11-20T09:30:00Z"}
	started, e := call(func(a Answer) { m.StartImport(ctx, start, a) })
	if e != nil {
		t.Fatal(e)
	}
	id := started.(map[string]any)["importId"].(string)

	// Act
	_, notAnUpdate := call(func(a Answer) {
		m.AppendImport(ctx, AppendParams{ImportID: id, Updates: []json.RawMessage{json.RawMessage(`{"text":"hi"}`)}}, a)
	})
	_, appended := call(func(a Answer) {
		m.AppendImport(ctx, AppendParams{ImportID: id, Updates: []json.RawMessage{chunkOf("agent_message_chunk", "a1", "Hi.")}}, a)
	})
	during := listedIDs(m, ListParams{LineID: "imported-amp"})
	disconnect()
	deadline := time.Now().Add(5 * time.Second)
	var afterward *Error
	for afterward == nil && time.Now().Before(deadline) {
		_, afterward = call(func(a Answer) { m.AppendImport(t.Context(), AppendParams{ImportID: id}, a) })
		time.Sleep(5 * time.Millisecond)
	}

	// Assert
	if notAnUpdate == nil || notAnUpdate.Code != codeInvalidParams {
		t.Errorf("something that isn't an ACP update got %v", notAnUpdate)
	}
	if appended != nil || during != nil {
		t.Errorf("appending got %v, and it's listed before it's whole: %v", appended, during)
	}
	if afterward == nil || afterward.Code != codeNotFound {
		t.Errorf("going on after its connection closed got %v, want notFound", afterward)
	}
}

func TestAnImportNeedsWhatNamesItsSession(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "idle.json")
	good := ImportParams{Source: "amp", SourceName: "Amp", SourceID: "T-1", Revision: "r", Cwd: "/a", UpdatedAt: "2026-11-20T09:30:00Z"}

	for name, change := range map[string]func(*ImportParams){
		"a source with a colon": func(p *ImportParams) { p.Source = "amp:x" },
		"no source ID":          func(p *ImportParams) { p.SourceID = "" },
		"no name":               func(p *ImportParams) { p.SourceName = " " },
		"no revision":           func(p *ImportParams) { p.Revision = "" },
		"a relative folder":     func(p *ImportParams) { p.Cwd = "app" },
		"a time that isn't one": func(p *ImportParams) { p.UpdatedAt = strings.Repeat("9", 4) },
	} {
		// Act
		p := good
		change(&p)
		_, e := call(func(a Answer) { m.StartImport(t.Context(), p, a) })

		// Assert
		if e == nil || e.Code != codeInvalidParams {
			t.Errorf("%s got %v, want invalid params", name, e)
		}
	}
}
