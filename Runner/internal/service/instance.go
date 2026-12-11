package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// ErrAlreadyRunning is returned when another runner holds the data directory.
var ErrAlreadyRunning = errors.New("another runner is already running for this user")

// instance is the lock that makes this the only runner using its data directory. The system
// drops a flock when its process exits, however it exits, so a killed runner never leaves the
// lock held.
type instance struct {
	file *os.File
}

func lockInstance(dataDir string) (*instance, error) {
	f, err := os.OpenFile(filepath.Join(dataDir, "runner.lock"), os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // G304: the runner's own data directory.
	if err != nil {
		return nil, fmt.Errorf("opening the runner's lock: %w", err)
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil { //nolint:gosec // G115: a file descriptor fits in an int.
		holder, _ := os.ReadFile(f.Name())
		_ = f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			if pid := strings.TrimSpace(string(holder)); pid != "" {
				return nil, fmt.Errorf("%w (process %s)", ErrAlreadyRunning, pid)
			}
			return nil, ErrAlreadyRunning
		}
		return nil, fmt.Errorf("locking the runner's lock: %w", err)
	}

	// The process ID is only for the message a second runner shows.
	if err := f.Truncate(0); err == nil {
		_, _ = f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	}
	return &instance{file: f}, nil
}

func (i *instance) release() {
	_ = i.file.Truncate(0)
	_ = i.file.Close()
}
