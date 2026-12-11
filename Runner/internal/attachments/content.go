package attachments

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/tjdraper/trestle/Runner/internal/store"
)

const (
	// maxImage is the largest image sent in the prompt itself, the most Claude's API takes in one.
	maxImage = 5 << 20
	// maxText is the largest text file sent in the prompt itself. A longer one is saved, and the
	// agent reads what it needs of it with its own tools.
	maxText = 256 << 10
)

// imageTypes are the image types Claude's API takes in a prompt.
var imageTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}

// textTypes are the types outside text/ whose bytes are text.
var textTypes = []string{"application/json", "application/xml", "application/x-yaml", "application/yaml", "application/toml"}

// dataTypes are text the agent analyzes with its own tools rather than reads, so they're saved
// and linked however small they are (§9 of the plan).
var dataTypes = []string{"text/csv", "text/tab-separated-values"}

// Caps are which content the line takes in a prompt, from its ACP prompt capabilities.
type Caps struct {
	Image           bool
	EmbeddedContext bool
}

// Content is what an attachment becomes in the prompt the line gets.
type Content struct {
	// Block is the ACP content block.
	Block map[string]any
	// Inline is whether Block carries the file itself, which the harness then keeps in its
	// transcript, so the runner keeps no copy once the line has the prompt.
	Inline     bool
	Attachment store.Attachment
}

// Content turns the session's attachment into the content its line gets: the file itself, as ACP
// image or embedded-resource content, when it's an image or a small text file the line takes, and
// otherwise a link to the saved file, which the agent opens with its own tools.
func (k *Keeper) Content(ctx context.Context, sessionID, id string, caps Caps) (Content, error) {
	a, path, err := k.Attachment(ctx, sessionID, id)
	if err != nil {
		return Content{}, err
	}
	mimeType := baseType(a.MimeType)
	switch {
	case caps.Image && slices.Contains(imageTypes, mimeType) && a.Size <= maxImage:
		data, err := os.ReadFile(path) //nolint:gosec // G304: a file the runner saved in its own data directory.
		if err != nil {
			return Content{}, fmt.Errorf("attachments: reading an image: %w", err)
		}
		return Content{Inline: true, Attachment: a, Block: map[string]any{
			"type": "image", "mimeType": mimeType, "data": base64.StdEncoding.EncodeToString(data),
		}}, nil
	case caps.EmbeddedContext && isText(mimeType) && a.Size <= maxText:
		data, err := os.ReadFile(path) //nolint:gosec // G304: a file the runner saved in its own data directory.
		if err != nil {
			return Content{}, fmt.Errorf("attachments: reading a text file: %w", err)
		}
		if utf8.Valid(data) {
			return Content{Inline: true, Attachment: a, Block: map[string]any{
				"type": "resource", "resource": map[string]any{
					"uri": "trestle-attachment:" + a.ID, "mimeType": mimeType, "text": string(data),
				},
			}}, nil
		}
	}
	return Content{Attachment: a, Block: map[string]any{
		"type": "resource_link", "uri": (&url.URL{Scheme: "file", Path: path}).String(),
		"name": a.Name, "mimeType": a.MimeType, "size": a.Size,
	}}, nil
}

// baseType is a MIME type without its parameters or case, such as text/csv for
// "text/csv; charset=utf-8".
func baseType(mimeType string) string {
	base, _, _ := strings.Cut(mimeType, ";")
	base = strings.ToLower(strings.TrimSpace(base))
	if base == "image/jpg" {
		return "image/jpeg"
	}
	return base
}

func isText(mimeType string) bool {
	if slices.Contains(dataTypes, mimeType) {
		return false
	}
	return strings.HasPrefix(mimeType, "text/") || slices.Contains(textTypes, mimeType) ||
		strings.HasSuffix(mimeType, "+json") || strings.HasSuffix(mimeType, "+xml")
}
