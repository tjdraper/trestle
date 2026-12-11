package cli

import "golang.org/x/sys/unix"

// IsTerminal is whether the file descriptor is a terminal.
func IsTerminal(fd int) bool {
	_, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	return err == nil
}
