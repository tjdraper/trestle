package cli

import (
	"errors"

	"golang.org/x/sys/unix"
)

// IsTerminal is whether the file descriptor is a terminal.
func IsTerminal(fd int) bool {
	_, err := unix.IoctlGetTermios(fd, getTermios)
	return err == nil
}

// HideInput stops the terminal at fd showing what's typed, until the returned function restores it.
func HideInput(fd int) (func(), error) {
	saved, err := unix.IoctlGetTermios(fd, getTermios)
	if err != nil {
		return nil, errors.New("reading a password needs a terminal")
	}
	quiet := *saved
	quiet.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, setTermios, &quiet); err != nil {
		return nil, errors.New("couldn't turn off the terminal's echo")
	}
	return func() { _ = unix.IoctlSetTermios(fd, setTermios, saved) }, nil
}
