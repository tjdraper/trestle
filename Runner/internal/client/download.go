package client

import (
	"context"
	"errors"
	"io"
)

// RunnerFile is a file on a runner's computer, being read in chunks (Protocol/spec.md §7).
type RunnerFile struct {
	ReadID    string `json:"readId"`
	Name      string `json:"name"`
	MimeType  string `json:"mimeType"`
	Size      int64  `json:"size"`
	ChunkSize int64  `json:"chunkSize"`
	client    *Client
}

// ReadFile starts reading a file by its absolute path. Only a person's choice should lead here.
func (c *Client) ReadFile(ctx context.Context, sessionID, path string) (*RunnerFile, error) {
	f := &RunnerFile{client: c}
	if err := c.Call(ctx, "files/read", map[string]any{"sessionId": sessionID, "path": path}, f); err != nil {
		return nil, err
	}
	if f.Size > 0 && f.ChunkSize <= 0 {
		return nil, errors.New("client: the runner gave no chunk size for reading")
	}
	return f, nil
}

// CopyTo writes the whole file, and says how much it has written after each chunk.
func (f *RunnerFile) CopyTo(ctx context.Context, w io.Writer, moved func(done int64)) error {
	for done := int64(0); done < f.Size; {
		var chunk struct {
			Data []byte `json:"data"`
		}
		if err := f.client.Call(ctx, "files/readChunk", map[string]any{"readId": f.ReadID, "offset": done}, &chunk); err != nil {
			return err
		}
		if len(chunk.Data) == 0 {
			return errors.New("the runner stopped sending the file before its end")
		}
		if done+int64(len(chunk.Data)) > f.Size {
			return errors.New("the runner sent more than the file holds")
		}
		if _, err := w.Write(chunk.Data); err != nil {
			return err
		}
		done += int64(len(chunk.Data))
		moved(done)
	}
	return nil
}
