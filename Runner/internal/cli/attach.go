package cli

import (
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
		block, err := c.Upload(inv.ctx, sessionID, path)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, block)
	}
	return blocks, nil
}
