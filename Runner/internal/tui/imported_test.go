package tui

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/socket/sockettest"
)

func TestAnImportedSessionHasNoPromptBox(t *testing.T) {
	// Arrange
	path := sockettest.Start(t, "Ivy", filepath.Join("..", "sessions", "testdata", "idle.json"))
	c, err := client.Dial(t.Context(), path, client.Hello{Name: "importer", Version: "test", Platform: "macOS"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	var started struct {
		ImportID string `json:"importId"`
	}
	ask := func(method string, params map[string]any, into any) {
		t.Helper()
		if err := c.Call(t.Context(), method, params, into); err != nil {
			t.Fatal(err)
		}
	}
	ask("import/start", map[string]any{
		"source": "amp", "sourceName": "Amp", "sourceId": "T-1", "revision": "1", "title": "Fix the clock",
		"cwd": "/a/app", "updatedAt": "2026-11-20T09:30:00Z",
	}, &started)
	ask("import/append", map[string]any{"importId": started.ImportID, "updates": []json.RawMessage{
		json.RawMessage(`{"sessionUpdate":"agent_message_chunk","messageId":"m1","content":{"type":"text","text":"It runs on time now."}}`),
	}}, nil)
	ask("import/finish", map[string]any{"importId": started.ImportID}, nil)

	// Act
	term := newTerminal(t, path)
	term.waitFor("Fix the clock")
	listed := term.text()
	term.press("enter")
	term.waitFor("It runs on time now.")
	term.press("tab", "i", "h")
	screen := term.text()

	// Assert
	if !strings.Contains(listed, "Imported from Amp") {
		t.Errorf("the list doesn't say it was imported:\n%s", listed)
	}
	if !strings.Contains(screen, "Imported from Amp, to read and search.") {
		t.Errorf("the session doesn't say it was imported:\n%s", screen)
	}
	if strings.Contains(screen, strings.TrimSpace(promptHint)) {
		t.Errorf("it has a prompt box:\n%s", screen)
	}
}
