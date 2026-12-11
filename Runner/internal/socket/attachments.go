package socket

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/attachments"
)

// answerAttachments answers a request about attachments, and reports whether it was one
// (Protocol/spec.md §11).
func (s *Server) answerAttachments(c *conn, m request) bool {
	switch m.Method {
	case "attachment/start", "attachment/append", "attachment/finish", "attachments/usage", "attachments/clear":
	default:
		return false
	}
	if s.Attachments == nil {
		c.fail(m.ID, -32601, "The runner doesn't know this method.", nil)
		return true
	}
	switch m.Method {
	case "attachment/start":
		var p struct {
			SessionID string `json:"sessionId"`
			Name      string `json:"name"`
			MimeType  string `json:"mimeType"`
			Size      *int64 `json:"size"`
			SHA256    string `json:"sha256"`
		}
		if json.Unmarshal(m.Params, &p) != nil || p.Size == nil {
			c.fail(m.ID, -32602, "attachment/start needs sessionId, name, mimeType, size, and sha256.", nil)
			return true
		}
		sum, err := base64.StdEncoding.DecodeString(p.SHA256)
		if err != nil {
			c.fail(m.ID, -32602, "sha256 must be base64.", nil)
			return true
		}
		lineID, _, _ := strings.Cut(p.SessionID, ":")
		if s.Lines == nil || s.Lines.Line(lineID) == nil {
			c.fail(m.ID, 1010, "There's no such session.", map[string]string{"kind": "session"})
			return true
		}
		id, err := s.Attachments.Start(p.SessionID, p.Name, p.MimeType, *p.Size, sum)
		if err != nil {
			s.failAttachment(c, m, err)
			return true
		}
		c.reply(m.ID, map[string]any{"attachmentId": id, "chunkSize": attachments.ChunkSize})
	case "attachment/append":
		var p struct {
			AttachmentID string `json:"attachmentId"`
			Offset       *int64 `json:"offset"`
			Data         string `json:"data"`
		}
		if json.Unmarshal(m.Params, &p) != nil || p.AttachmentID == "" || p.Offset == nil {
			c.fail(m.ID, -32602, "attachment/append needs attachmentId, offset, and data.", nil)
			return true
		}
		data, err := base64.StdEncoding.DecodeString(p.Data)
		if err != nil {
			c.fail(m.ID, -32602, "data must be base64.", nil)
			return true
		}
		if err := s.Attachments.Append(p.AttachmentID, *p.Offset, data); err != nil {
			s.failAttachment(c, m, err)
			return true
		}
		c.reply(m.ID, struct{}{})
	case "attachment/finish":
		var p struct {
			AttachmentID string `json:"attachmentId"`
		}
		if json.Unmarshal(m.Params, &p) != nil || p.AttachmentID == "" {
			c.fail(m.ID, -32602, "attachment/finish needs attachmentId.", nil)
			return true
		}
		a, err := s.Attachments.Finish(c.ctx, p.AttachmentID)
		if err != nil {
			s.failAttachment(c, m, err)
			return true
		}
		c.reply(m.ID, map[string]any{"attachment": map[string]any{
			"attachmentId": a.ID, "name": a.Name, "mimeType": a.MimeType, "size": a.Size,
		}})
	case "attachments/usage":
		usage, err := s.Attachments.Usage(c.ctx)
		if err != nil {
			s.failAttachment(c, m, err)
			return true
		}
		c.reply(m.ID, usage)
	case "attachments/clear":
		var p struct {
			Before string `json:"before"`
		}
		_ = json.Unmarshal(m.Params, &p)
		before, err := time.Parse(time.RFC3339, p.Before)
		if err != nil {
			c.fail(m.ID, -32602, "attachments/clear needs before, an RFC 3339 time.", nil)
			return true
		}
		usage, err := s.Attachments.ClearBefore(c.ctx, before)
		if err != nil {
			s.failAttachment(c, m, err)
			return true
		}
		c.reply(m.ID, usage)
	}
	return true
}

// failAttachment answers with the error for err. A failure reading or writing a file isn't
// logged with its error, since that names the file's path.
func (s *Server) failAttachment(c *conn, m request, err error) {
	switch {
	case errors.Is(err, attachments.ErrNotFound):
		c.fail(m.ID, 1010, "There's no such attachment.", map[string]string{"kind": "attachment"})
	case errors.Is(err, attachments.ErrTooLarge):
		c.fail(m.ID, 1030, "The file is larger than this runner accepts.", map[string]string{"reason": "tooLarge"})
	case errors.Is(err, attachments.ErrMismatch):
		c.fail(m.ID, 1030, "The file doesn't match its size or checksum.", map[string]string{"reason": "mismatch"})
	case errors.Is(err, attachments.ErrInvalid):
		c.fail(m.ID, -32602, m.Method+"'s parameters are missing or malformed.", nil)
	default:
		s.log.Error("an attachment request failed", "method", m.Method)
		c.fail(m.ID, -32603, "The runner failed.", nil)
	}
}
