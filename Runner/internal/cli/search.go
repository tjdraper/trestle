package cli

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

func runSearch(inv *invocation, args []string) error {
	fs := inv.flags(true)
	project := fs.String("project", "", "")
	folder := fs.String("folder", "", "")
	line := fs.String("line", "", "")
	state := fs.String("state", "", "")
	since := fs.String("since", "", "")
	until := fs.String("until", "", "")
	words, err := inv.parse(fs, args, 1, -1)
	if err != nil {
		return err
	}
	params := map[string]any{"query": strings.Join(words, " ")}
	if *line != "" {
		params["lineId"] = *line
	}
	if *state != "" {
		params["state"] = *state
	}
	// --until names the last day to include, so the search stops at the start of the next one.
	for name, day := range map[string]struct {
		value string
		after int
	}{"since": {*since, 0}, "until": {*until, 1}} {
		if day.value == "" {
			continue
		}
		t, err := time.ParseInLocation("2006-01-02", day.value, time.Local)
		if err != nil {
			return usageError("--" + name + " is a day, such as 2026-12-11")
		}
		params[name] = t.AddDate(0, 0, day.after).UTC().Format(time.RFC3339)
	}

	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	if *project != "" {
		if params["projectId"], err = inv.projectID(c, *project); err != nil {
			return err
		}
	}
	if *folder != "" {
		if params["folderId"], err = inv.folderID(c, *folder); err != nil {
			return err
		}
	}

	var hits []json.RawMessage
	indexing := false
	for {
		var page struct {
			Hits       []json.RawMessage `json:"hits"`
			NextCursor *string           `json:"nextCursor"`
			Indexing   bool              `json:"indexing"`
		}
		if err := c.Call(inv.ctx, "sessions/search", params, &page); err != nil {
			return err
		}
		hits, indexing = append(hits, page.Hits...), page.Indexing
		if page.NextCursor == nil {
			break
		}
		params["cursor"] = *page.NextCursor
	}
	if inv.json {
		if hits == nil {
			hits = []json.RawMessage{}
		}
		return inv.printJSON(map[string]any{"hits": hits, "indexing": indexing})
	}

	for _, raw := range hits {
		var h struct {
			Session summary `json:"session"`
			Role    string  `json:"role"`
			Snippet []struct {
				Text  string `json:"text"`
				Match bool   `json:"match"`
			} `json:"snippet"`
		}
		if err := json.Unmarshal(raw, &h); err != nil {
			return fmt.Errorf("decoding a hit: %w", err)
		}
		var snippet strings.Builder
		for _, part := range h.Snippet {
			if part.Match {
				snippet.WriteString("**" + part.Text + "**")
			} else {
				snippet.WriteString(part.Text)
			}
		}
		title := h.Session.Title
		if title == "" {
			title = "(no title)"
		}
		inv.printf("%s  %s  %s  %s\n", h.Session.SessionID, h.Session.State, localTime(h.Session.UpdatedAt), title)
		inv.printf("    %s: %s\n", h.Role, strings.Join(strings.Fields(snippet.String()), " "))
		inv.printf("    trestle show %s\n", h.Session.SessionID)
	}
	if len(hits) == 0 {
		inv.printf("No sessions match.\n")
	}
	if indexing {
		inv.printf("The runner is still indexing sessions, so a session that changed a moment ago may be missing.\n")
	}
	return nil
}

// projectID turns a project's folder, or its ID, into its ID.
func (inv *invocation) projectID(c *client.Client, name string) (string, error) {
	if strings.HasPrefix(name, "p_") {
		return name, nil
	}
	path, err := filepath.Abs(name)
	if err != nil {
		return "", fmt.Errorf("finding the folder: %w", err)
	}
	// A project's path is the folder its sessions ran in, such as /private/tmp for /tmp.
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	var list struct {
		Projects []struct {
			ProjectID string `json:"projectId"`
			Path      string `json:"path"`
		} `json:"projects"`
	}
	if err := c.Call(inv.ctx, "projects/list", nil, &list); err != nil {
		return "", err
	}
	for _, p := range list.Projects {
		if p.Path == path {
			return p.ProjectID, nil
		}
	}
	return "", &client.Error{Code: codeNotFound, Message: "There's no project in " + path + "."}
}

// folderID turns one of Trestle's folders, named or by its ID, into its ID.
func (inv *invocation) folderID(c *client.Client, name string) (string, error) {
	var list struct {
		Folders []struct {
			FolderID string `json:"folderId"`
			Name     string `json:"name"`
		} `json:"folders"`
	}
	if err := c.Call(inv.ctx, "sessionFolders/list", nil, &list); err != nil {
		return "", err
	}
	for _, f := range list.Folders {
		if f.FolderID == name || f.Name == name {
			return f.FolderID, nil
		}
	}
	return "", &client.Error{Code: codeNotFound, Message: "There's no folder named " + name + "."}
}

func runShow(inv *invocation, args []string) error {
	pos, err := inv.parse(inv.flags(true), args, 1, 1)
	if err != nil {
		return err
	}
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	id, err := inv.resolve(c, pos[0])
	if err != nil {
		return err
	}
	// Read only, so showing a session never starts its harness or opens it in its line.
	w := inv.watch(c, id, false)
	if err := w.open(true); err != nil {
		return err
	}
	w.endLine()
	return nil
}
