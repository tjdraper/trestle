package appkeys

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// helperVar names the descriptor the helper left open for the TUI it started.
const helperVar = "TRESTLE_KEYS_FD"

// helperPath is the helper, from the folder of the trestle command the app carries.
const helperPath = "Trestle Terminal.app/Contents/MacOS/Trestle Terminal"

// Open reaches the app's keys through the helper. The helper has to have started this program,
// so the first time, Open replaces this program with the helper, which starts it again.
func Open(executable string) (Keys, <-chan struct{}, error) {
	if value := os.Getenv(helperVar); value != "" {
		fd, err := strconv.Atoi(value)
		if err != nil {
			return nil, nil, fmt.Errorf("reaching the app's keys: %w", err)
		}
		syscall.CloseOnExec(fd)
		h, err := newHelper(os.NewFile(uintptr(fd), "keys")) //nolint:gosec // G115: a file descriptor fits.
		if err != nil {
			return nil, nil, err
		}
		return h, h.Done(), nil
	}
	helper := filepath.Join(filepath.Dir(executable), helperPath)
	if _, err := os.Stat(helper); err != nil {
		return nil, nil, errors.New("the terminal interface needs the trestle command inside Trestle.app, since it shares the app's pairings")
	}
	return nil, nil, fmt.Errorf("starting the app's helper: %w", syscall.Exec(helper, []string{helper}, os.Environ())) //nolint:gosec // G204: the helper beside this program.
}
