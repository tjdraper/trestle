package sessions

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// maxFileEntries bounds the files and folders one listing holds, so a huge folder can't hold
	// the runner up.
	maxFileEntries = 20_000
	maxFileResults = 50
	maxFileQuery   = 1024
	// fileListingLife is how long a folder's listing is kept, since a client searches again with
	// each keystroke.
	fileListingLife = 5 * time.Second
)

// FoundFile is a file or folder files/search answers with, its path relative to the folder searched.
type FoundFile struct {
	Path   string `json:"path"`
	Folder bool   `json:"folder"`
}

type fileListings struct {
	mu       sync.Mutex
	listings map[string]fileListing
}

type fileListing struct {
	entries []FoundFile
	at      time.Time
}

// SearchFiles answers files/search: the files and folders in root that match query, best first,
// for mentioning them in a prompt (Protocol/spec.md §7).
func (m *Coordinator) SearchFiles(ctx context.Context, root, query string, answer Answer) {
	if !filepath.IsAbs(root) {
		answer(nil, invalid("path must be an absolute path."))
		return
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		answer(nil, invalid("path must be a folder that exists."))
		return
	}
	if len(query) > maxFileQuery {
		answer(nil, invalid("query is too long."))
		return
	}
	entries, err := m.files.list(ctx, filepath.Clean(root))
	if err != nil {
		m.log.Warn("couldn't list a folder's files", "error", err)
		answer(nil, errInternal)
		return
	}
	answer(map[string]any{"files": rankFiles(entries, query)}, nil)
}

func (fl *fileListings) list(ctx context.Context, root string) ([]FoundFile, error) {
	fl.mu.Lock()
	for p, l := range fl.listings {
		if time.Since(l.at) > fileListingLife {
			delete(fl.listings, p)
		}
	}
	if l, ok := fl.listings[root]; ok {
		fl.mu.Unlock()
		return l.entries, nil
	}
	fl.mu.Unlock()

	entries, ok := gitFiles(ctx, root)
	if !ok {
		var err error
		if entries, err = walkFiles(ctx, root); err != nil {
			return nil, err
		}
	}
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if fl.listings == nil {
		fl.listings = map[string]fileListing{}
	}
	fl.listings[root] = fileListing{entries: entries, at: time.Now()}
	return entries, nil
}

// gitFiles lists what Git does in a repository, so what .gitignore leaves out, such as build
// output, isn't offered. It reports false outside a repository, or without Git.
func gitFiles(ctx context.Context, root string) ([]FoundFile, bool) {
	cmd := exec.CommandContext(ctx, "git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard") //nolint:gosec // G204: root is an absolute folder, so it can't read as an option.
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	var entries []FoundFile
	folders := map[string]bool{}
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p == "" || len(entries) >= maxFileEntries {
			continue
		}
		for dir := path.Dir(p); dir != "." && !folders[dir] && len(entries) < maxFileEntries; dir = path.Dir(dir) {
			folders[dir] = true
			entries = append(entries, FoundFile{Path: dir, Folder: true})
		}
		if len(entries) < maxFileEntries {
			entries = append(entries, FoundFile{Path: p})
		}
	}
	return entries, true
}

// walkFiles lists every file and folder below root but hidden ones, such as .git or .venv.
func walkFiles(ctx context.Context, root string) ([]FoundFile, error) {
	var entries []FoundFile
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if p == root {
			return err
		}
		if err != nil || strings.HasPrefix(d.Name(), ".") {
			// A folder that can't be read is left out, and the rest still listed.
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil //nolint:nilerr // A path outside root can't happen; leave it out if it does.
		}
		entries = append(entries, FoundFile{Path: filepath.ToSlash(rel), Folder: d.IsDir()})
		if len(entries) >= maxFileEntries {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.SkipAll) {
		return nil, err
	}
	return entries, nil
}

// rankFiles keeps the entries whose path has query's characters in order, ignoring case, best
// first, and the shortest paths first for an empty query.
func rankFiles(entries []FoundFile, query string) []FoundFile {
	q := []rune(strings.ToLower(query))
	type ranked struct {
		FoundFile
		score int
	}
	var found []ranked
	for _, e := range entries {
		if score, ok := matchScore([]rune(strings.ToLower(e.Path)), q); ok {
			found = append(found, ranked{e, score})
		}
	}
	slices.SortFunc(found, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(len(a.Path), len(b.Path)), strings.Compare(a.Path, b.Path))
	})
	files := make([]FoundFile, 0, min(len(found), maxFileResults))
	for _, f := range found[:min(len(found), maxFileResults)] {
		files = append(files, f.FoundFile)
	}
	return files
}

// matchScore matches q in p from the end, so the characters land in the file's own name when
// they can, and scores a character more at the start of one of the path's parts, right after the
// one before it, or in the last part.
func matchScore(p, q []rune) (int, bool) {
	lastPart := 0
	for i, r := range p {
		if r == '/' {
			lastPart = i + 1
		}
	}
	score, i, next := 0, len(p)-1, -1
	for j := len(q) - 1; j >= 0; j-- {
		for i >= 0 && p[i] != q[j] {
			i--
		}
		if i < 0 {
			return 0, false
		}
		if i == 0 || strings.ContainsRune("/-_. ", p[i-1]) {
			score += 8
		}
		if next == i+1 {
			score += 4
		}
		if i >= lastPart {
			score += 2
		}
		next = i
		i--
	}
	return score, true
}
