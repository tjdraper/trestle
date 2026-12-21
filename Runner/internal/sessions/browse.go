package sessions

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Browse answers files/browse: the folders in path, or in the home folder without one, so a
// client on another computer can choose a project folder (Protocol/spec.md §7).
func Browse(path string, answer Answer) {
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			answer(nil, errInternal)
			return
		}
		path = home
	}
	if !filepath.IsAbs(path) {
		answer(nil, invalid("path must be an absolute path."))
		return
	}
	path = filepath.Clean(path)
	entries, err := os.ReadDir(path)
	if err != nil {
		answer(nil, invalid("path must be a folder the runner can read."))
		return
	}
	folders := []map[string]string{}
	for _, e := range entries {
		full := filepath.Join(path, e.Name())
		// A link to a folder is offered too, since a project is often reached through one.
		info, err := os.Stat(full)
		if err != nil {
			continue
		}
		if info.IsDir() {
			folders = append(folders, map[string]string{"name": e.Name(), "path": full})
			continue
		}
		// A Finder alias is a file, so it's offered as the folder it leads to: a harness can't
		// start in the alias itself.
		if info.Mode().IsRegular() {
			if target, ok := aliasTarget(full); ok {
				if t, err := os.Stat(target); err == nil && t.IsDir() {
					folders = append(folders, map[string]string{"name": e.Name(), "path": target})
				}
			}
		}
	}
	slices.SortFunc(folders, func(a, b map[string]string) int {
		return strings.Compare(strings.ToLower(a["name"]), strings.ToLower(b["name"]))
	})
	var parent any
	if dir := filepath.Dir(path); dir != path {
		parent = dir
	}
	answer(map[string]any{"path": path, "parent": parent, "folders": folders}, nil)
}
