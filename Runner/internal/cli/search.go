package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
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
	all := fs.Bool("all", false, "")
	words, err := inv.parse(fs, args, 1, -1)
	if err != nil {
		return err
	}
	if *all && (inv.runner != "" || *project != "" || *folder != "") {
		return usageError("--all searches every runner, so it takes no --runner, and no --project or --folder, which name one runner's")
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
	if *all {
		return searchEveryRunner(inv, params)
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
	hits, indexing, err := inv.search(c, params)
	if err != nil {
		return err
	}
	if inv.json {
		return inv.printJSON(map[string]any{"hits": hits, "indexing": indexing})
	}
	return inv.printHits(hits, indexing, nil)
}

// search returns every hit of a search, through all its pages, and whether the runner is still
// indexing.
func (inv *invocation) search(c *client.Client, params map[string]any) ([]json.RawMessage, bool, error) {
	hits := []json.RawMessage{}
	indexing := false
	params = maps.Clone(params)
	for {
		var page struct {
			Hits       []json.RawMessage `json:"hits"`
			NextCursor *string           `json:"nextCursor"`
			Indexing   bool              `json:"indexing"`
		}
		if err := c.Call(inv.ctx, "sessions/search", params, &page); err != nil {
			return nil, false, err
		}
		hits, indexing = append(hits, page.Hits...), page.Indexing
		if page.NextCursor == nil {
			return hits, indexing, nil
		}
		params["cursor"] = *page.NextCursor
	}
}

// searchEveryRunner searches this computer's runner and every runner it paired with, through
// this CLI or its runner, and merges their hits. A runner that can't be reached is reported, and
// the others are still searched.
func searchEveryRunner(inv *invocation, params map[string]any) error {
	type found struct {
		runner string
		remote bool
		hits   []json.RawMessage
	}
	var results []found
	var unreachable []map[string]string
	indexing := false
	searchOn := func(name string, remote bool, connect func() (*client.Client, error)) {
		c, err := connect()
		var hits []json.RawMessage
		var busy bool
		if err == nil {
			defer func() { _ = c.Close() }()
			name = c.Runner().Name
			hits, busy, err = inv.search(c, params)
		}
		if err != nil {
			unreachable = append(unreachable, map[string]string{"runner": name, "message": err.Error()})
			return
		}
		indexing = indexing || busy
		results = append(results, found{runner: name, remote: remote, hits: hits})
	}

	searchOn("this computer", false, inv.connectLocal)
	names := map[string]string{}
	list, err := inv.pairings().List()
	if err != nil {
		return err
	}
	for _, r := range list {
		names[strings.ToLower(r.Name)] = r.Name
	}
	if c, err := inv.connectLocal(); err == nil {
		var answer struct {
			Runners []runnerPairing `json:"runners"`
		}
		err := c.Call(inv.ctx, "runners/list", nil, &answer)
		_ = c.Close()
		if err != nil {
			return err
		}
		for _, r := range answer.Runners {
			names[strings.ToLower(r.Name)] = r.Name
		}
	}
	for _, key := range slices.Sorted(maps.Keys(names)) {
		name := names[key]
		searchOn(name, true, func() (*client.Client, error) { return inv.connectToRunner(name) })
	}
	if len(results) == 0 && len(unreachable) > 0 {
		return failure(unreachable[0]["runner"] + ": " + unreachable[0]["message"])
	}

	// Each runner ranks its own hits, so the merge takes each runner's best, then each one's next.
	var merged []json.RawMessage
	runnerOf := map[int]found{}
	for i := 0; ; i++ {
		added := false
		for _, r := range results {
			if i < len(r.hits) {
				runnerOf[len(merged)] = r
				merged = append(merged, r.hits[i])
				added = true
			}
		}
		if !added {
			break
		}
	}

	if inv.json {
		tagged := make([]map[string]any, 0, len(merged))
		for i, raw := range merged {
			var hit map[string]any
			if err := json.Unmarshal(raw, &hit); err != nil {
				return fmt.Errorf("decoding a hit: %w", err)
			}
			hit["runner"] = runnerOf[i].runner
			tagged = append(tagged, hit)
		}
		if unreachable == nil {
			unreachable = []map[string]string{}
		}
		return inv.printJSON(map[string]any{"hits": tagged, "indexing": indexing, "unreachable": unreachable})
	}
	if err := inv.printHits(merged, indexing, func(i int) (string, bool) { return runnerOf[i].runner, runnerOf[i].remote }); err != nil {
		return err
	}
	for _, u := range unreachable {
		_, _ = fmt.Fprintf(inv.env.Stderr, "trestle: %s wasn't searched: %s\n", u["runner"], u["message"])
	}
	return nil
}

// printHits prints search hits for a person. runnerOf, when set, names the runner of each hit, and
// whether it's another computer's.
func (inv *invocation) printHits(hits []json.RawMessage, indexing bool, runnerOf func(int) (string, bool)) error {
	for i, raw := range hits {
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
		show, where := "trestle show ", ""
		if runnerOf != nil {
			name, remote := runnerOf(i)
			where = name + "  "
			if remote {
				show = "trestle --runner " + strings.ToLower(name) + " show "
			}
		}
		inv.printf("%s%s  %s  %s  %s\n", where, h.Session.SessionID, h.Session.State, localTime(h.Session.UpdatedAt), title)
		inv.printf("    %s: %s\n", h.Role, strings.Join(strings.Fields(snippet.String()), " "))
		inv.printf("    %s%s\n", show, h.Session.SessionID)
	}
	if len(hits) == 0 {
		inv.printf("No sessions match.\n")
	}
	if indexing {
		inv.printf("A runner is still indexing sessions, so a session that changed a moment ago may be missing.\n")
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
