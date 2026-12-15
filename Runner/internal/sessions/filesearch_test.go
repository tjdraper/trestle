package sessions

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func writeFiles(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func searchFiles(t *testing.T, root, query string) []FoundFile {
	t.Helper()
	m := &Coordinator{log: slog.New(slog.DiscardHandler)}
	result, err := call(func(a Answer) { m.SearchFiles(context.Background(), root, query, a) })
	if err != nil {
		t.Fatal(err)
	}
	return result.(map[string]any)["files"].([]FoundFile)
}

func paths(files []FoundFile) []string {
	var p []string
	for _, f := range files {
		p = append(p, f.Path)
	}
	return p
}

func TestFileSearchPrefersTheFileNameAndLeavesOutHiddenFiles(t *testing.T) {
	// Arrange
	root := t.TempDir()
	writeFiles(t, root, "docs/notes/format.md", "notes.md", ".hidden/notes.md", "main.go")

	// Act
	notes := searchFiles(t, root, "NotMD")
	docs := searchFiles(t, root, "docs")
	all := searchFiles(t, root, "")

	// Assert
	if got, want := paths(notes), []string{"notes.md", "docs/notes/format.md"}; !slices.Equal(got, want) {
		t.Errorf("searching notmd got %v, want %v", got, want)
	}
	if len(docs) == 0 || docs[0] != (FoundFile{Path: "docs", Folder: true}) {
		t.Errorf("searching docs got %v, want the docs folder first", docs)
	}
	if got := paths(all); len(got) != 5 || got[0] != "docs" || slices.ContainsFunc(got, func(p string) bool { return p[0] == '.' }) {
		t.Errorf("an empty query got %v, want the 5 visible entries, shortest first", got)
	}
}

func TestFileSearchInARepositoryLeavesOutWhatGitIgnores(t *testing.T) {
	// Arrange
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git isn't installed")
	}
	root := t.TempDir()
	// An empty repository, written out rather than made with git init, which agents may not run.
	writeFiles(t, root, ".git/HEAD", ".git/objects/.keep", ".git/refs/heads/.keep", ".gitignore", "build/out.md", "src/readme.md")
	if err := os.WriteFile(filepath.Join(root, ".git/HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("build/\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Act
	found := paths(searchFiles(t, root, ""))

	// Assert
	if want := []string{"src", ".gitignore", "src/readme.md"}; !slices.Equal(found, want) {
		t.Errorf("got %v, want %v", found, want)
	}
}

func TestFileSearchRefusesARelativePath(t *testing.T) {
	// Arrange
	m := &Coordinator{log: slog.New(slog.DiscardHandler)}

	// Act
	_, err := call(func(a Answer) { m.SearchFiles(context.Background(), "projects/website", "", a) })

	// Assert
	if err == nil || err.Code != codeInvalidParams {
		t.Errorf("got %v, want invalid params", err)
	}
}
