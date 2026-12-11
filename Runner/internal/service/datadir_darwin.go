package service

import (
	"fmt"
	"os"
	"path/filepath"
)

// DataDir returns the runner's data directory, ~/Library/Application Support/Trestle.
func DataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("finding the home folder: %w", err)
	}
	return filepath.Join(home, "Library", "Application Support", "Trestle"), nil
}
