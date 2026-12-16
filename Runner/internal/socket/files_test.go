package socket

import (
	"encoding/base64"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/downloads"
)

const fileSession = "claude:4f9d2c1e-0000-4000-8000-000000000001"

func withDownloads(s *Server) { s.Downloads = downloads.New(slog.New(slog.DiscardHandler), time.Now) }

func TestAClientReadsAFileTheAgentSaved(t *testing.T) {
	// Arrange
	path := startWithLines(t, withDownloads)
	saved := filepath.Join(t.TempDir(), "screenshot.png")
	if err := os.WriteFile(saved, []byte("\x89PNG\r\n\x1a\nbytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := dial(t, path)
	send(t, c, hello)
	receive(t, c)

	// Act
	started := result(t, call(t, c, 2, "files/read", map[string]any{"sessionId": fileSession, "path": saved}))
	chunk := result(t, call(t, c, 3, "files/readChunk", map[string]any{"readId": started["readId"], "offset": 0}))
	again := call(t, c, 4, "files/readChunk", map[string]any{"readId": started["readId"], "offset": 0})

	// Assert
	if started["name"] != "screenshot.png" || started["mimeType"] != "image/png" || started["size"] != float64(13) {
		t.Errorf("got %v, want screenshot.png, image/png, and 13 bytes", started)
	}
	if data, _ := base64.StdEncoding.DecodeString(chunk["data"].(string)); string(data) != "\x89PNG\r\n\x1a\nbytes" {
		t.Errorf("got %q, want the file's bytes", data)
	}
	if errorCode(again) != 1010 {
		t.Errorf("got %v after the last chunk, want notFound", again)
	}
}

func TestAFolderIsRefusedWithItsReason(t *testing.T) {
	// Arrange
	path := startWithLines(t, withDownloads)
	c := dial(t, path)
	send(t, c, hello)
	receive(t, c)

	// Act
	answer := call(t, c, 2, "files/read", map[string]any{"sessionId": fileSession, "path": t.TempDir()})

	// Assert
	data, _ := answer["error"].(map[string]any)["data"].(map[string]any)
	if errorCode(answer) != 1031 || data["reason"] != "folder" {
		t.Errorf("got %v, want fileUnreadable for a folder", answer)
	}
}

func TestAReadForASessionOnNoLineIsRefused(t *testing.T) {
	// Arrange
	path := startWithLines(t, withDownloads)
	c := dial(t, path)
	send(t, c, hello)
	receive(t, c)

	// Act
	answer := call(t, c, 2, "files/read", map[string]any{"sessionId": "nobody:1", "path": "/etc/hosts"})

	// Assert
	if errorCode(answer) != 1010 {
		t.Errorf("got %v, want notFound", answer)
	}
}
