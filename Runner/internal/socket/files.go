package socket

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"github.com/tjdraper/trestle/Runner/internal/downloads"
	"github.com/tjdraper/trestle/Runner/internal/lines"
)

var unreadableMessages = map[string]string{
	downloads.Missing:  "There's no file at this path.",
	downloads.Folder:   "This is a folder, not a file.",
	downloads.NotAFile: "This isn't a regular file.",
	downloads.Denied:   "The runner isn't allowed to read this file.",
	downloads.Changed:  "The file got smaller while it was being read.",
}

// answerFiles answers a request to read a file, and reports whether it was one (Protocol/spec.md
// §7). Each is answered on a goroutine of its own, so a slow disk doesn't hold up the connection.
func (s *Server) answerFiles(c *conn, m request) bool {
	switch m.Method {
	case "files/read", "files/readChunk":
	default:
		return false
	}
	if s.Downloads == nil {
		c.fail(m.ID, -32601, "The runner doesn't know this method.", nil)
		return true
	}
	c.inFlight.Go(func() {
		if m.Method == "files/read" {
			s.startRead(c, m)
		} else {
			s.readChunk(c, m)
		}
	})
	return true
}

func (s *Server) startRead(c *conn, m request) {
	var p struct {
		SessionID string `json:"sessionId"`
		Path      string `json:"path"`
	}
	if json.Unmarshal(m.Params, &p) != nil || p.SessionID == "" || p.Path == "" {
		c.fail(m.ID, -32602, "files/read needs sessionId and path.", nil)
		return
	}
	lineID, _, _ := strings.Cut(p.SessionID, ":")
	// What an imported session names is on this computer too.
	if !strings.HasPrefix(lineID, lines.ImportedPrefix) && (s.Lines == nil || s.Lines.Line(lineID) == nil) {
		c.fail(m.ID, 1010, "There's no such session.", map[string]string{"kind": "session"})
		return
	}
	info, err := s.Downloads.Open(p.Path)
	if err != nil {
		s.failRead(c, m, err)
		return
	}
	c.reply(m.ID, map[string]any{
		"readId": info.ID, "name": info.Name, "mimeType": info.MimeType, "size": info.Size, "chunkSize": downloads.ChunkSize,
	})
}

func (s *Server) readChunk(c *conn, m request) {
	var p struct {
		ReadID string `json:"readId"`
		Offset *int64 `json:"offset"`
	}
	if json.Unmarshal(m.Params, &p) != nil || p.ReadID == "" || p.Offset == nil {
		c.fail(m.ID, -32602, "files/readChunk needs readId and offset.", nil)
		return
	}
	data, err := s.Downloads.Chunk(p.ReadID, *p.Offset)
	if err != nil {
		s.failRead(c, m, err)
		return
	}
	c.reply(m.ID, map[string]string{"data": base64.StdEncoding.EncodeToString(data)})
}

// failRead answers with the error for err. A failure reading a file isn't logged with its error,
// since that names the file's path.
func (s *Server) failRead(c *conn, m request, err error) {
	var unreadable *downloads.UnreadableError
	switch {
	case errors.As(err, &unreadable):
		c.fail(m.ID, 1031, unreadableMessages[unreadable.Reason], map[string]string{"reason": unreadable.Reason})
	case errors.Is(err, downloads.ErrNotFound):
		c.fail(m.ID, 1010, "There's no such file read.", map[string]string{"kind": "read"})
	case errors.Is(err, downloads.ErrInvalid):
		c.fail(m.ID, -32602, m.Method+"'s parameters are missing or malformed.", nil)
	default:
		s.log.Error("a file read failed", "method", m.Method)
		c.fail(m.ID, -32603, "The runner failed.", nil)
	}
}
