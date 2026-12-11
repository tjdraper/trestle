package cli

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// attachFlag is --attach, which can be given more than once.
type attachFlag []string

func (a *attachFlag) String() string { return strings.Join(*a, ", ") }

func (a *attachFlag) Set(path string) error {
	*a = append(*a, path)
	return nil
}

// promptBlocks is a prompt's ACP content: its text, then each file uploaded to the session
// (Protocol/spec.md §11).
func (inv *invocation) promptBlocks(c *client.Client, sessionID, text string, files []string) ([]map[string]any, error) {
	var blocks []map[string]any
	if strings.TrimSpace(text) != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": text})
	}
	for _, path := range files {
		block, err := inv.upload(c, sessionID, path)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, block)
	}
	return blocks, nil
}

// upload uploads one file in chunks, and returns the resource link a prompt names it with.
func (inv *invocation) upload(c *client.Client, sessionID, path string) (map[string]any, error) {
	f, err := os.Open(path) //nolint:gosec // G304: a file the person named to attach.
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	mimeType, err := typeOf(f, path)
	if err != nil {
		return nil, err
	}

	name := filepath.Base(path)
	var started struct {
		AttachmentID string `json:"attachmentId"`
		ChunkSize    int    `json:"chunkSize"`
	}
	if err := c.Call(inv.ctx, "attachment/start", map[string]any{
		"sessionId": sessionID, "name": name, "mimeType": mimeType, "size": size,
		"sha256": base64.StdEncoding.EncodeToString(h.Sum(nil)),
	}, &started); err != nil {
		return nil, err
	}
	if started.ChunkSize <= 0 {
		return nil, failure("The runner gave no chunk size for uploading.")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	buf := make([]byte, started.ChunkSize)
	for offset := int64(0); offset < size; {
		n, err := io.ReadFull(f, buf)
		if n == 0 && err != nil {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}
		if err := c.Call(inv.ctx, "attachment/append", map[string]any{
			"attachmentId": started.AttachmentID, "offset": offset, "data": base64.StdEncoding.EncodeToString(buf[:n]),
		}, nil); err != nil {
			return nil, err
		}
		offset += int64(n)
	}
	if err := c.Call(inv.ctx, "attachment/finish", map[string]any{"attachmentId": started.AttachmentID}, nil); err != nil {
		return nil, err
	}
	return map[string]any{"type": "resource_link", "uri": "trestle-attachment:" + started.AttachmentID, "name": name}, nil
}

// typeOf is a file's MIME type, from its extension, or from its first bytes when the extension
// says nothing.
func typeOf(f *os.File, path string) (string, error) {
	if t := mime.TypeByExtension(filepath.Ext(path)); t != "" {
		return t, nil
	}
	head := make([]byte, 512)
	n, err := f.ReadAt(head, 0)
	if n == 0 && err != nil && err != io.EOF {
		return "", fmt.Errorf("reading %s: %w", path, err)
	}
	return http.DetectContentType(head[:n]), nil
}
