package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/imports"
)

// importReaders is how many sessions are read from the harness at once.
const importReaders = 4

// importBatch is about how many bytes of a session go to the runner in one message, well under the
// most one can hold.
const importBatch = 4 << 20

// folderMap says where another computer's folders are on this one.
type folderMap []struct{ from, to string }

func (f *folderMap) String() string { return "" }

func (f *folderMap) Set(value string) error {
	from, to, ok := strings.Cut(value, "=")
	if !ok || !strings.HasPrefix(from, "/") || !strings.HasPrefix(to, "/") {
		return errors.New("--map takes two absolute paths, as <from>=<to>")
	}
	*f = append(*f, struct{ from, to string }{strings.TrimRight(from, "/"), strings.TrimRight(to, "/")})
	return nil
}

func (f *folderMap) apply(folder string) string {
	for _, m := range *f {
		if rest, ok := strings.CutPrefix(folder, m.from); ok && (rest == "" || rest[0] == '/') {
			return m.to + rest
		}
	}
	return folder
}

// computers are the names --from gave.
type computers []string

func (c *computers) String() string { return "" }

func (c *computers) Set(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("--from takes a computer's name")
	}
	*c = append(*c, strings.TrimSpace(value))
	return nil
}

var (
	_ flag.Value = (*folderMap)(nil)
	_ flag.Value = (*computers)(nil)
)

// importSource is the source the person named.
func (inv *invocation) importSource(name string, from computers) (imports.Source, error) {
	run := inv.env.RunHarness
	if run == nil {
		if _, err := exec.LookPath(name); err != nil {
			return nil, failure("There's no " + name + " command on this computer's PATH.")
		}
		run = imports.RunCommand(os.TempDir())
	}
	switch name {
	case "amp":
		return imports.Amp{Run: run, Retry: cmp.Or(inv.env.HarnessRetry, 2*time.Second), From: from}, nil
	case "openclaw":
		return imports.OpenClaw{Run: run}, nil
	}
	return nil, usageError("say amp or openclaw")
}

type importReport struct {
	Imported  int `json:"imported"`
	Unchanged int `json:"unchanged"`
	Deleted   int `json:"deleted"`
	Failed    int `json:"failed"`
	// Missing counts what came without some of its content, such as an image.
	Missing int `json:"missing"`
	// Elsewhere counts what --from left out, by the computer it ran on.
	Elsewhere map[string]int `json:"elsewhere,omitempty"`
}

func runImport(inv *invocation, args []string) error {
	fs := inv.flags(true)
	again := fs.Bool("again", false, "")
	var folders folderMap
	fs.Var(&folders, "map", "")
	var from computers
	fs.Var(&from, "from", "")
	pos, err := inv.parse(fs, args, 1, 1)
	if err != nil {
		return err
	}
	if pos[0] != "amp" && pos[0] != "openclaw" {
		return usageError("say amp or openclaw")
	}
	if len(from) > 0 && pos[0] != "amp" {
		return usageError("--from is only for amp, since OpenClaw's sessions are all from this computer")
	}
	if inv.runner != "" {
		return usageError("an import goes into the runner on the computer the sessions are on, so run it there without --runner")
	}
	source, err := inv.importSource(pos[0], from)
	if err != nil {
		return err
	}
	c, err := inv.connectLocal()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()

	var before struct {
		Imports []struct {
			SourceID string `json:"sourceId"`
			Revision string `json:"revision"`
			Deleted  bool   `json:"deleted"`
		} `json:"imports"`
	}
	if err := c.Call(inv.ctx, "imports/list", map[string]any{"source": source.ID()}, &before); err != nil {
		return err
	}
	listed, err := source.List(inv.ctx)
	if err != nil {
		return failure("Couldn't list " + source.Name() + "'s sessions: " + err.Error())
	}
	revisions, deleted := map[string]string{}, map[string]bool{}
	for _, i := range before.Imports {
		revisions[i.SourceID], deleted[i.SourceID] = i.Revision, i.Deleted
	}
	var report importReport
	var todo []imports.Listed
	for _, l := range listed {
		switch {
		case deleted[l.ID]:
			report.Deleted++
		case !*again && revisions[l.ID] == l.Revision:
			report.Unchanged++
		default:
			todo = append(todo, l)
		}
	}
	if err := inv.importAll(c, source, todo, folders, &report); err != nil {
		return err
	}
	if inv.json {
		if err := inv.printJSON(report); err != nil {
			return err
		}
	} else {
		inv.printf("%s\n", report.sentence())
	}
	if report.Failed > 0 {
		return failure(fmt.Sprintf("%s couldn't be imported. Run the import again to try just those.", countOf(report.Failed, "session")))
	}
	return nil
}

func countOf(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func (r importReport) sentence() string {
	s := "Imported " + countOf(r.Imported, "session") + "."
	if r.Unchanged > 0 {
		s += fmt.Sprintf(" %d hadn't changed.", r.Unchanged)
	}
	if r.Deleted > 0 {
		s += fmt.Sprintf(" Left out %d you deleted in Trestle.", r.Deleted)
	}
	if len(r.Elsewhere) > 0 {
		var left []string
		for _, computer := range slices.Sorted(maps.Keys(r.Elsewhere)) {
			left = append(left, fmt.Sprintf("%s (%d)", computer, r.Elsewhere[computer]))
		}
		s += " Left out those from other computers: " + strings.Join(left, ", ") + "."
	}
	if r.Missing > 0 {
		s += " " + countOf(r.Missing, "session") + " came without an image, a file, or a message. Run the import again to retry."
	}
	return s
}

// importAll reads the sessions a few at a time, and sends each to the runner once it's whole.
func (inv *invocation) importAll(c *client.Client, source imports.Source, todo []imports.Listed, folders folderMap, report *importReport) error {
	ctx, cancel := context.WithCancel(inv.ctx)
	defer cancel()
	type outcome struct {
		listed  imports.Listed
		session imports.Session
		err     error
	}
	queue, outcomes := make(chan imports.Listed), make(chan outcome)
	var readers sync.WaitGroup
	for range importReaders {
		readers.Go(func() {
			for l := range queue {
				session, err := source.Read(ctx, l)
				select {
				case outcomes <- outcome{l, session, err}:
				case <-ctx.Done():
					return
				}
			}
		})
	}
	go func() {
		defer close(queue)
		for _, l := range todo {
			select {
			case queue <- l:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		readers.Wait()
		close(outcomes)
	}()

	done := 0
	for o := range outcomes {
		done++
		if ctx.Err() != nil {
			break
		}
		var elsewhere imports.ElsewhereError
		if errors.As(o.err, &elsewhere) {
			if report.Elsewhere == nil {
				report.Elsewhere = map[string]int{}
			}
			report.Elsewhere[elsewhere.Computer]++
			continue
		}
		if o.err != nil {
			report.Failed++
			_, _ = fmt.Fprintf(inv.env.Stderr, "Couldn't read %s: %v\n", o.listed.ID, o.err)
			continue
		}
		o.session.Cwd = folders.apply(o.session.Cwd)
		if err := inv.sendImport(c, source, o.listed, o.session); err != nil {
			return err
		}
		report.Imported++
		if o.session.Missing > 0 {
			report.Missing++
		}
		if inv.canAsk() {
			inv.printf("%d of %d: %s\n", done, len(todo), o.session.Title)
		}
	}
	return ctx.Err()
}

func (inv *invocation) sendImport(c *client.Client, source imports.Source, l imports.Listed, s imports.Session) error {
	revision := l.Revision
	if s.Missing > 0 {
		// Not the source's revision, so the next import tries this session again.
		revision = "incomplete:" + l.Revision
	}
	var started struct {
		ImportID string `json:"importId"`
	}
	if err := c.Call(inv.ctx, "import/start", map[string]any{
		"source": source.ID(), "sourceName": source.Name(), "sourceId": l.ID, "revision": revision,
		"title": s.Title, "cwd": s.Cwd, "updatedAt": s.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}, &started); err != nil {
		return err
	}
	var batch []json.RawMessage
	size := 0
	send := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := c.Call(inv.ctx, "import/append", map[string]any{"importId": started.ImportID, "updates": batch}, nil)
		batch, size = nil, 0
		return err
	}
	for _, u := range s.Updates {
		if size > 0 && size+len(u) > importBatch {
			if err := send(); err != nil {
				return err
			}
		}
		batch, size = append(batch, u), size+len(u)
	}
	if err := send(); err != nil {
		return err
	}
	return c.Call(inv.ctx, "import/finish", map[string]any{"importId": started.ImportID, "archived": s.Archived}, nil)
}
