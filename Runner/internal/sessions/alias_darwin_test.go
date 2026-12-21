package sessions

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBrowseOffersAFinderAliasAsTheFolderItLeadsTo(t *testing.T) {
	// Arrange
	root := t.TempDir()
	target := filepath.Join(root, "project")
	listed := filepath.Join(root, "listed")
	for _, dir := range []string{target, listed} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeAlias(target, filepath.Join(listed, "Shortcut")); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, listed, "notes.txt")

	// Act
	result, err := call(func(a Answer) { Browse(listed, a) })

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	folders := result.(map[string]any)["folders"].([]map[string]string)
	if len(folders) != 1 || folders[0]["name"] != "Shortcut" {
		t.Fatalf("folders = %v, want only the alias", folders)
	}
	resolved, _ := filepath.EvalSymlinks(target)
	if got, _ := filepath.EvalSymlinks(folders[0]["path"]); got != resolved {
		t.Fatalf("path = %q, want %q", folders[0]["path"], target)
	}
}

func TestBrowseLeavesOutAFinderAliasToAFile(t *testing.T) {
	// Arrange
	root := t.TempDir()
	writeFiles(t, root, "notes.txt")
	if err := writeAlias(filepath.Join(root, "notes.txt"), filepath.Join(root, "Shortcut")); err != nil {
		t.Fatal(err)
	}

	// Act
	result, err := call(func(a Answer) { Browse(root, a) })

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if folders := result.(map[string]any)["folders"].([]map[string]string); len(folders) != 0 {
		t.Fatalf("folders = %v, want none", folders)
	}
}
