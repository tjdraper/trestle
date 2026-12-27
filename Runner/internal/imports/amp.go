package imports

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ampVersion goes up when what's made of a thread changes, so the next import reads them all again.
const ampVersion = "1"

// Amp reads the threads of the Amp account the amp command is logged in to.
type Amp struct {
	Run Run
	// Retry is how long to wait before asking Amp again after a failure.
	Retry time.Duration
	// From names the computers whose threads to read, or is empty for every thread.
	From []string
}

// UnknownComputer names the computer of a thread that doesn't say where it ran.
const UnknownComputer = "unknown"

// ElsewhereError is returned for a thread that ran on a computer From doesn't name.
type ElsewhereError struct{ Computer string }

func (e ElsewhereError) Error() string { return "it ran on " + e.Computer }

// computerName is a hostname as a person knows it, without the .local a Mac adds.
func computerName(hostname string) string {
	if hostname == "" {
		return UnknownComputer
	}
	return strings.TrimSuffix(hostname, ".local")
}

func (a Amp) reads(computer string) bool {
	return len(a.From) == 0 || slices.ContainsFunc(a.From, func(from string) bool {
		return strings.EqualFold(computerName(from), computer)
	})
}

// ID names the source to the runner.
func (Amp) ID() string { return "amp" }

// Name names the source to a person.
func (Amp) Name() string { return "Amp" }

// ampPage is the most threads amp lists at once.
const ampPage = 500

// ampTries is how often a request to Amp's server is tried, since one of a few hundred fails now
// and then.
const ampTries = 4

func (a Amp) run(ctx context.Context, args ...string) ([]byte, error) {
	var out []byte
	var err error
	for try := range ampTries {
		if out, err = a.Run(ctx, "amp", args...); err == nil || try == ampTries-1 {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(a.Retry):
		}
	}
	return out, err
}

// List returns every thread, archived ones included.
func (a Amp) List(ctx context.Context) ([]Listed, error) {
	var all []Listed
	for {
		out, err := a.run(ctx, "threads", "list", "--include-archived", "--json", "--limit", strconv.Itoa(ampPage), "--offset", strconv.Itoa(len(all)))
		if err != nil {
			return nil, err
		}
		var page []struct {
			ID      string `json:"id"`
			Title   string `json:"title"`
			Updated string `json:"updated"`
			Tree    string `json:"tree"`
		}
		if err := json.Unmarshal(out, &page); err != nil {
			return nil, fmt.Errorf("reading Amp's list of threads: %w", err)
		}
		for _, t := range page {
			all = append(all, Listed{ID: t.ID, Revision: ampVersion + ":" + t.Updated, Title: t.Title, Cwd: folder(t.Tree)})
		}
		if len(page) < ampPage {
			return all, nil
		}
	}
}

type ampThread struct {
	Title     string       `json:"title"`
	UpdatedAt string       `json:"updatedAt"`
	Archived  bool         `json:"archived"`
	Messages  []ampMessage `json:"messages"`
	Env       struct {
		Initial struct {
			Hostname string `json:"hostname"`
		} `json:"initial"`
	} `json:"env"`
}

type ampMessage struct {
	Role      string            `json:"role"`
	ID        string            `json:"protocolMessageID"`
	MessageID json.Number       `json:"messageId"`
	Content   []json.RawMessage `json:"content"`
	State     struct {
		Type string `json:"type"`
	} `json:"state"`
}

type ampBlock struct {
	Type      string                     `json:"type"`
	Text      string                     `json:"text"`
	Thinking  string                     `json:"thinking"`
	ID        string                     `json:"id"`
	Name      string                     `json:"name"`
	Input     map[string]json.RawMessage `json:"input"`
	ToolUseID string                     `json:"toolUseID"`
	Run       ampRun                     `json:"run"`
	Source    struct {
		URL string `json:"url"`
	} `json:"source"`
	Summary struct {
		Summary string `json:"summary"`
	} `json:"summary"`
}

type ampRun struct {
	Status string          `json:"status"`
	Result json.RawMessage `json:"result"`
	Error  struct {
		Message string `json:"message"`
	} `json:"error"`
	Progress json.RawMessage `json:"progress"`
}

type ampImage struct {
	Type string `json:"type"`
	Text string `json:"text"`
	URL  string `json:"url"`
}

// displayImages are the images Amp showed for a call whose result only describes them.
func (r ampRun) displayImages() []ampImage {
	var progress struct {
		DisplayImages []ampImage `json:"displayImages"`
	}
	_ = json.Unmarshal(r.Progress, &progress)
	return progress.DisplayImages
}

// Read exports a thread, with its images.
func (a Amp) Read(ctx context.Context, l Listed) (Session, error) {
	out, err := a.run(ctx, "threads", "export", l.ID)
	if err != nil {
		return Session{}, err
	}
	var thread ampThread
	if err := json.Unmarshal(out, &thread); err != nil {
		return Session{}, fmt.Errorf("reading an Amp thread: %w", err)
	}
	if computer := computerName(thread.Env.Initial.Hostname); !a.reads(computer) {
		return Session{}, ElsewhereError{computer}
	}
	updatedAt, err := time.Parse(time.RFC3339Nano, thread.UpdatedAt)
	if err != nil {
		return Session{}, fmt.Errorf("reading an Amp thread: %w", err)
	}
	t := ampTranscript{results: map[string]ampRun{}}
	var blocks [][]ampBlock
	var images []string
	for _, m := range thread.Messages {
		decoded := make([]ampBlock, len(m.Content))
		for i, raw := range m.Content {
			if err := json.Unmarshal(raw, &decoded[i]); err != nil {
				return Session{}, fmt.Errorf("reading an Amp message: %w", err)
			}
			b := decoded[i]
			if b.Type == "tool_result" {
				t.results[b.ToolUseID] = b.Run
			}
			images = append(images, b.images()...)
		}
		blocks = append(blocks, decoded)
	}
	if t.images, err = a.download(ctx, images); err != nil {
		return Session{}, err
	}
	for i, m := range thread.Messages {
		t.addMessage(m, blocks[i])
	}
	return Session{
		Title: thread.Title, Cwd: l.Cwd, UpdatedAt: updatedAt, Archived: thread.Archived,
		Updates: t.updates, Missing: t.missing,
	}, nil
}

// images are the URLs of the images the block shows.
func (b ampBlock) images() []string {
	switch b.Type {
	case "image":
		return []string{b.Source.URL}
	case "tool_result":
		var urls []string
		for _, part := range slices.Concat(b.Run.parts(), b.Run.displayImages()) {
			if part.Type == "image" {
				urls = append(urls, part.URL)
			}
		}
		return urls
	}
	return nil
}

// parts are a result's text and images, or nil for a result of another shape.
func (r ampRun) parts() []ampImage {
	var parts []ampImage
	if json.Unmarshal(r.Result, &parts) != nil || !slices.ContainsFunc(parts, func(p ampImage) bool { return p.Type != "" }) {
		return nil
	}
	return parts
}

// ampAttachments is where Amp keeps what a thread shows. A thread can name any URL, and only
// these are Amp's own to download.
const ampAttachments = "https://ampcode.com/user-content/attachments/"

// ampDownloads is how many images download at once for one thread.
const ampDownloads = 4

// download returns the images' bytes, by URL. One that won't download is left out.
func (a Amp) download(ctx context.Context, urls []string) (map[string][]byte, error) {
	dir, err := os.MkdirTemp("", "trestle-import-")
	if err != nil {
		return nil, fmt.Errorf("making a folder for a thread's images: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	images := map[string][]byte{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, ampDownloads)
	slices.Sort(urls)
	for i, u := range slices.Compact(urls) {
		address, _, _ := strings.Cut(u, "#")
		if !strings.HasPrefix(address, ampAttachments) {
			continue
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			file := filepath.Join(dir, strconv.Itoa(i))
			if _, err := a.run(ctx, "files", "get", address, "--output", file); err != nil {
				return
			}
			data, err := os.ReadFile(file) //nolint:gosec // G304: the file amp was just told to write.
			if err != nil {
				return
			}
			mu.Lock()
			images[u] = data
			mu.Unlock()
		})
	}
	wg.Wait()
	return images, ctx.Err()
}

// suggestedReplies is the end of a reply that Amp shows as buttons instead of text.
var suggestedReplies = regexp.MustCompile(`\s*<suggested-replies>[^<]*(?:<[^<]*)*</suggested-replies>\s*$`)

type ampTranscript struct {
	transcript
	results map[string]ampRun
	images  map[string][]byte
}

func (t *ampTranscript) picture(u string) map[string]any {
	address, _, _ := strings.Cut(u, "#")
	return t.image(t.images[u], address[strings.LastIndex(address, "/")+1:])
}

func (t *ampTranscript) addMessage(m ampMessage, blocks []ampBlock) {
	id := m.ID
	if id == "" {
		id = "m" + m.MessageID.String()
	}
	for i, b := range blocks {
		// A reply's text goes on after its tool calls, as a message of its own.
		part := id
		if m.Role != "user" {
			part += "-" + strconv.Itoa(i)
		}
		switch b.Type {
		case "text":
			kind, said := fromUser, b.Text
			if m.Role != "user" {
				kind, said = fromAgent, suggestedReplies.ReplaceAllString(b.Text, "")
			}
			if strings.TrimSpace(said) != "" {
				t.message(kind, part, text(said))
			}
		case "image":
			t.message(fromUser, part, t.picture(b.Source.URL))
		case "thinking":
			if strings.TrimSpace(b.Thinking) != "" {
				t.message(thought, part, text(b.Thinking))
			}
		case "tool_use":
			t.addTool(b)
		case "tool_result":
			// Drawn with its call.
		case "summary":
			t.add("compaction_update", map[string]any{
				"compactionId": part, "status": "completed", "summary": []map[string]any{text(b.Summary.Summary)},
			})
		default:
			var value map[string]any
			_ = json.Unmarshal(m.Content[i], &value)
			t.add("amp_"+b.Type, map[string]any{"block": value})
		}
	}
	switch m.State.Type {
	case "cancelled":
		t.notice("info", "The turn was stopped.")
	case "error":
		t.notice("error", "The turn failed.")
	}
}

func (t *ampTranscript) addTool(b ampBlock) {
	run, ran := t.results[b.ID]
	input := func(key string) string {
		var s string
		_ = json.Unmarshal(b.Input[key], &s)
		return s
	}
	c := tool{id: b.ID, kind: "other", failed: !ran || run.Status != "done"}
	var result struct {
		Output   *string `json:"output"`
		ExitCode *int    `json:"exitCode"`
		Running  bool    `json:"running"`
	}
	_ = json.Unmarshal(run.Result, &result)
	output := func() {
		if result.Output == nil {
			return
		}
		shown := *result.Output
		if result.ExitCode != nil && *result.ExitCode != 0 {
			shown = strings.TrimRight(shown, "\n") + "\n(exit code " + strconv.Itoa(*result.ExitCode) + ")"
		}
		if strings.TrimSpace(shown) != "" {
			c.content = append(c.content, content(text(shown)))
		}
	}
	diff := func(before any, after string) {
		c.kind, c.path = "edit", input("path")
		if c.failed {
			return
		}
		c.content = append(c.content, map[string]any{"type": "diff", "path": c.path, "oldText": before, "newText": after})
	}

	switch b.Name {
	case "shell_command":
		c.kind, c.command, c.title = "execute", input("command"), headline(input("command"))
		output()
	case "shell_command_status", "shell_command_kill":
		c.kind, c.title = "execute", "Check on command "+string(b.Input["pid"])
		if b.Name == "shell_command_kill" {
			c.title = "Stop command " + string(b.Input["pid"])
		}
		output()
	case "code_exec":
		c.kind, c.command, c.title = "execute", input("code"), headline(input("code"))
		t.addResult(&c, run)
	case "create_file":
		c.title = "Create " + filepath.Base(input("path"))
		diff(nil, input("content"))
	case "edit_file":
		c.title = "Edit " + filepath.Base(input("path"))
		diff(input("old_str"), input("new_str"))
	case "view_media":
		c.kind, c.path, c.title = "read", input("path"), "Read "+filepath.Base(input("path"))
		t.addResult(&c, run)
	case "read_web_page":
		c.kind, c.title = "fetch", "Fetch "+input("url")
		t.addResult(&c, run)
	case "web_search":
		c.kind, c.title = "search", "Search the web: "+headline(input("objective"))
		t.addSearch(&c, run)
	case "set_thread_status":
		c.title = "Status: " + headline(input("status"))
	default:
		c.title = ampTitle(b.Name, input)
		if asked := ampInput(b.Input); asked != "" {
			c.content = append(c.content, content(text(asked)))
		}
		t.addResult(&c, run)
	}
	if c.failed {
		why := run.Error.Message
		switch {
		case why != "":
		case run.Status == "cancelled":
			why = "The call was stopped."
		case !ran:
			why = "The thread has no result for this call."
		default:
			why = "The call failed."
		}
		c.content = append(c.content, content(text(why)))
	}
	t.tool(c)
}

// ampTitle names a call to a tool that isn't drawn its own way, such as "Read thread: Which build…".
func ampTitle(name string, input func(string) string) string {
	words := strings.ReplaceAll(name, "_", " ")
	if words != "" {
		words = strings.ToUpper(words[:1]) + words[1:]
	}
	for _, key := range []string{"title", "description", "question", "objective", "name", "query", "operation", "action"} {
		if about := input(key); about != "" {
			return words + ": " + headline(about)
		}
	}
	return words
}

// ampInput is a call's input as lines of text, for a tool that isn't drawn its own way.
func ampInput(input map[string]json.RawMessage) string {
	var lines []string
	for _, key := range slices.Sorted(maps.Keys(input)) {
		value := string(input[key])
		var s string
		if json.Unmarshal(input[key], &s) == nil {
			value = s
		}
		lines = append(lines, key+": "+value)
	}
	return strings.Join(lines, "\n")
}

// addResult shows a result as its text and images, or as the JSON it is.
func (t *ampTranscript) addResult(c *tool, run ampRun) {
	pictures := 0
	parts := run.parts()
	for _, part := range parts {
		switch part.Type {
		case "text":
			if strings.TrimSpace(part.Text) != "" {
				c.content = append(c.content, content(text(part.Text)))
			}
		case "image":
			pictures++
			c.content = append(c.content, content(t.picture(part.URL)))
		}
	}
	if pictures == 0 {
		for _, shown := range run.displayImages() {
			if shown.Type == "image" {
				c.content = append(c.content, content(t.picture(shown.URL)))
			}
		}
	}
	if parts != nil || len(run.Result) == 0 || string(run.Result) == "null" {
		return
	}
	var shown string
	if json.Unmarshal(run.Result, &shown) != nil {
		var value any
		if json.Unmarshal(run.Result, &value) != nil {
			return
		}
		indented, _ := json.MarshalIndent(value, "", "  ")
		shown = string(indented)
	}
	if strings.TrimSpace(shown) != "" {
		c.content = append(c.content, content(text(shown)))
	}
}

func (t *ampTranscript) addSearch(c *tool, run ampRun) {
	var hits []struct {
		URL      string   `json:"url"`
		Title    string   `json:"title"`
		Excerpts []string `json:"excerpts"`
	}
	if json.Unmarshal(run.Result, &hits) != nil {
		t.addResult(c, run)
		return
	}
	for _, h := range hits {
		c.content = append(c.content, content(text(strings.Join(append([]string{h.Title, h.URL}, h.Excerpts...), "\n"))))
	}
}
