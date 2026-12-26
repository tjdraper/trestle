package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

const (
	// largestFile is the most a runner takes, and largestImage the most it puts in a prompt as an
	// image rather than as a file for the agent to open (Protocol/spec.md §11).
	largestFile  = 1 << 30
	largestImage = 5 << 20
)

// attachment is a file waiting to go with the prompt. It's uploaded once the prompt is sent, since a
// draft has no session to upload to before then.
type attachment struct {
	name string
	size int64
	// path is where the file is, or empty for an image from the clipboard, which is in data.
	path string
	data []byte
}

func attachmentAt(path string) (*attachment, error) {
	info, err := os.Stat(path)
	name := filepath.Base(path)
	switch {
	case err != nil:
		return nil, fmt.Errorf("“%s” can’t be read", clean(name).line())
	case info.IsDir():
		return nil, fmt.Errorf("“%s” is a folder, and only files can be attached", clean(name).line())
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("“%s” isn’t a file", clean(name).line())
	case info.Size() > largestFile:
		return nil, fmt.Errorf("“%s” is %s, and the most a runner takes is 1 GB", clean(name).line(), sizeText(info.Size()))
	}
	return &attachment{name: name, size: info.Size(), path: path}, nil
}

func pastedImage(extension string, data []byte) *attachment {
	return &attachment{name: "Pasted Image" + extension, size: int64(len(data)), data: data}
}

// check finds what changed about the file since it was attached.
func (a *attachment) check() error {
	if a.path == "" {
		return nil
	}
	now, err := attachmentAt(a.path)
	if err == nil {
		a.size = now.size
	}
	return err
}

func (a *attachment) upload(ctx context.Context, c *client.Client, sessionID string) (map[string]any, error) {
	if a.path != "" {
		return c.Upload(ctx, sessionID, a.path)
	}
	return c.UploadFrom(ctx, sessionID, a.name, bytes.NewReader(a.data))
}

func (a *attachment) detail() string {
	text := sizeText(a.size)
	switch strings.ToLower(filepath.Ext(a.name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		if a.size > largestImage {
			text += ", sent as a file"
		}
	}
	return text
}

func sizeText(size int64) string {
	switch {
	case size < 1000:
		return counted(int(size), "byte", "bytes")
	case size < 999_500:
		return fmt.Sprintf("%.0f KB", float64(size)/1e3)
	case size < 999_950_000:
		return fmt.Sprintf("%.1f MB", float64(size)/1e6)
	}
	return fmt.Sprintf("%.1f GB", float64(size)/1e9)
}

// attach adds files to the prompt, and says which it couldn't.
func (c *composer) attach(paths ...string) error {
	var problems []string
	for _, p := range paths {
		a, err := attachmentAt(p)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		c.files = append(c.files, a)
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.New(strings.Join(problems, ", and "))
}

func (c *composer) detach(i int) {
	// A new slice, since a prompt on its way or put aside keeps the old one.
	c.files = append(append([]*attachment(nil), c.files[:i]...), c.files[i+1:]...)
	if c.chosen >= len(c.files) {
		c.chosen = len(c.files) - 1
	}
}

// attachmentKey moves among the attachments and removes them, and reports whether the key was for
// them. Typing anything else goes back to the prompt.
func (c *composer) attachmentKey(name string) bool {
	if c.chosen < 0 {
		onTopRow := c.area.Line() == 0 && c.area.LineInfo().RowOffset == 0
		if name != "up" || len(c.files) == 0 || !onTopRow {
			return false
		}
		c.choose(len(c.files) - 1)
		return true
	}
	switch name {
	case "up":
		c.choose(max(c.chosen-1, 0))
	case "down":
		if c.chosen++; c.chosen >= len(c.files) {
			c.chosen = -1
		} else {
			c.choose(c.chosen)
		}
	case "backspace", "delete":
		c.detach(c.chosen)
	case "esc", "enter", "tab":
		c.chosen = -1
	default:
		c.chosen = -1
		return false
	}
	return true
}

func (c *composer) choose(i int) {
	c.chosen = i
	c.filed.reveal(i, i+1)
}
