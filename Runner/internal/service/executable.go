package service

import (
	"fmt"
	"os"
	"path/filepath"
)

// executable is the running binary's real path, which the service definition starts.
func executable() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("finding the trestle binary: %w", err)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("finding the trestle binary: %w", err)
	}
	return path, nil
}
