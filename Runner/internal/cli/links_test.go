package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSessionLinksMatchTheSharedExamples(t *testing.T) {
	// Arrange
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "Protocol", "session-links.json"))
	if err != nil {
		t.Fatal(err)
	}
	var examples struct {
		Valid []struct {
			Link      string `json:"link"`
			KeyHash   string `json:"keyHash"`
			SessionID string `json:"sessionId"`
		} `json:"valid"`
	}
	if err := json.Unmarshal(data, &examples); err != nil || len(examples.Valid) == 0 {
		t.Fatalf("reading the examples: %v", err)
	}

	for _, example := range examples.Valid {
		// Act
		link := sessionLink(example.KeyHash, example.SessionID)

		// Assert
		if link != example.Link {
			t.Errorf("the link for %q is %q, want %q", example.SessionID, link, example.Link)
		}
	}
}

func TestNoSessionLinkWithoutAKeyHash(t *testing.T) {
	// Arrange
	hashes := []string{"", "not base64", "AAAA"}

	for _, hash := range hashes {
		// Act
		link := sessionLink(hash, "claude:4f9d")

		// Assert
		if link != "" {
			t.Errorf("the link for key hash %q is %q, want none", hash, link)
		}
	}
}
