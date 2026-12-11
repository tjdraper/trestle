package service

import (
	"fmt"
	"os"
	"path/filepath"
)

// DataDir returns the runner's data directory, $XDG_STATE_HOME/trestle, where XDG_STATE_HOME
// defaults to ~/.local/state.
func DataDir() (string, error) {
	if state := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(state) {
		return filepath.Join(state, "trestle"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("finding the home folder: %w", err)
	}
	return filepath.Join(home, ".local", "state", "trestle"), nil
}
