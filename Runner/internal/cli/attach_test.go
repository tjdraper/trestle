package cli

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAttachedImageGoesInlineAndCSVIsSavedUntilTheSessionIsDeleted(t *testing.T) {
	// Arrange
	path := startRunner(t, "attachment.json")
	sessionDir := filepath.Join(filepath.Dir(path), "attachments", "claude", "aaaaaaaa-0000-4000-8000-000000000001")
	files := t.TempDir()
	square := image.NewRGBA(image.Rect(0, 0, 2, 2))
	square.Set(0, 0, color.RGBA{R: 255, A: 255})
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, square); err != nil {
		t.Fatal(err)
	}
	csv := "month,total\nJan,12\nFeb,15\n"
	imagePath, csvPath := filepath.Join(files, "square.png"), filepath.Join(files, "sales.csv")
	if err := os.WriteFile(imagePath, pngBytes.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(csvPath, []byte(csv), 0o600); err != nil {
		t.Fatal(err)
	}

	// Act
	started := trestle(t, path, false, "", "new", "--json", "--follow", "--cwd", t.TempDir(),
		"--attach", imagePath, "--attach", csvPath, "Describe the image, and say which month sold more.")
	keptAfterTurn, _ := os.ReadDir(sessionDir)
	var savedCSV []byte
	if len(keptAfterTurn) == 1 {
		savedCSV, _ = os.ReadFile(filepath.Join(sessionDir, keptAfterTurn[0].Name())) //nolint:gosec // G304: the test's own runner's folder.
	}
	deleted := trestle(t, path, false, "", "delete", "--yes", sessionA)

	// Assert
	if started.code != 0 {
		t.Fatalf("new exited %d: %s", started.code, started.stderr)
	}
	echoed := echoedPrompt(t, started.stdout)
	if len(echoed) != 3 || echoed[0]["type"] != "text" {
		t.Fatalf("the line got the prompt %v, want its text and two attachments", echoed)
	}
	if img := echoed[1]; img["type"] != "image" || img["mimeType"] != "image/png" || img["data"] != base64.StdEncoding.EncodeToString(pngBytes.Bytes()) {
		t.Errorf("the image reached the line as %v, want the PNG itself", img)
	}
	link := echoed[2]
	u, err := url.Parse(link["uri"].(string))
	if link["type"] != "resource_link" || err != nil || u.Scheme != "file" || filepath.Dir(u.Path) != sessionDir {
		t.Fatalf("the CSV reached the line as %v, want a link to a file in %s", link, sessionDir)
	}
	// The harness keeps the image in its transcript, so only the CSV stays.
	if len(keptAfterTurn) != 1 || filepath.Join(sessionDir, keptAfterTurn[0].Name()) != u.Path || string(savedCSV) != csv {
		t.Errorf("the session's folder held %v with %q after the turn, want only the linked CSV", keptAfterTurn, savedCSV)
	}
	if deleted.code != 0 {
		t.Fatalf("delete exited %d: %s", deleted.code, deleted.stderr)
	}
	if _, err := os.Stat(sessionDir); !os.IsNotExist(err) {
		t.Errorf("the session's folder is still there after deleting it (%v)", err)
	}
}

// echoedPrompt is the content of the prompt the runner echoed, from new --json's output.
func echoedPrompt(t *testing.T, out string) []map[string]any {
	t.Helper()
	var blocks []map[string]any
	lines := bufio.NewScanner(strings.NewReader(out))
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var n struct {
			Method string `json:"method"`
			Params struct {
				Update struct {
					SessionUpdate string         `json:"sessionUpdate"`
					Content       map[string]any `json:"content"`
				} `json:"update"`
			} `json:"params"`
		}
		if json.Unmarshal(lines.Bytes(), &n) == nil && n.Method == "session/event" && n.Params.Update.SessionUpdate == "user_message_chunk" {
			blocks = append(blocks, n.Params.Update.Content)
		}
	}
	return blocks
}
