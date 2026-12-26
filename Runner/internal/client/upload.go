package client

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
)

// Upload uploads one file to a session in chunks (Protocol/spec.md §11), and returns the resource link a prompt names it with.
func (c *Client) Upload(ctx context.Context, sessionID, path string) (map[string]any, error) {
	f, err := os.Open(path) //nolint:gosec // G304: a file the person named to attach.
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	return c.UploadFrom(ctx, sessionID, filepath.Base(path), f)
}

// UploadFrom is Upload for content that has no file, such as an image from the clipboard.
func (c *Client) UploadFrom(ctx context.Context, sessionID, name string, f io.ReadSeeker) (map[string]any, error) {
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", name, err)
	}
	mimeType, err := typeOf(f, name)
	if err != nil {
		return nil, err
	}

	var started struct {
		AttachmentID string `json:"attachmentId"`
		ChunkSize    int    `json:"chunkSize"`
	}
	if err := c.Call(ctx, "attachment/start", map[string]any{
		"sessionId": sessionID, "name": name, "mimeType": mimeType, "size": size,
		"sha256": base64.StdEncoding.EncodeToString(h.Sum(nil)),
	}, &started); err != nil {
		return nil, err
	}
	if started.ChunkSize <= 0 {
		return nil, errors.New("client: the runner gave no chunk size for uploading")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("reading %s: %w", name, err)
	}
	buf := make([]byte, started.ChunkSize)
	for offset := int64(0); offset < size; {
		n, err := io.ReadFull(f, buf)
		if n == 0 && err != nil {
			return nil, fmt.Errorf("reading %s: %w", name, err)
		}
		if err := c.Call(ctx, "attachment/append", map[string]any{
			"attachmentId": started.AttachmentID, "offset": offset, "data": base64.StdEncoding.EncodeToString(buf[:n]),
		}, nil); err != nil {
			return nil, err
		}
		offset += int64(n)
	}
	if err := c.Call(ctx, "attachment/finish", map[string]any{"attachmentId": started.AttachmentID}, nil); err != nil {
		return nil, err
	}
	return map[string]any{"type": "resource_link", "uri": "trestle-attachment:" + started.AttachmentID, "name": name}, nil
}

// typeOf is a file's MIME type, from its name's extension, or from its first bytes when the extension
// says nothing.
func typeOf(f io.ReadSeeker, name string) (string, error) {
	if t := mime.TypeByExtension(filepath.Ext(name)); t != "" {
		return t, nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("reading %s: %w", name, err)
	}
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", fmt.Errorf("reading %s: %w", name, err)
	}
	return http.DetectContentType(head[:n]), nil
}
