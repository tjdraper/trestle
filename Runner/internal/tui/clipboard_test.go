package tui

import (
	"context"
	"errors"
	"testing"
)

func TestCopyingFallsBackToTheTerminal(t *testing.T) {
	t.Parallel()

	for name, system := range map[string]func(context.Context, string) error{
		"over SSH":                nil,
		"when the system's fails": func(context.Context, string) error { return errors.New("no display") },
	} {
		// Arrange
		s := newScreen(t, 80, 24)
		s.app.env.Copy = system

		// Act
		msg := s.app.copy("text")()
		_, cmd := s.app.Update(msg)

		// Assert
		if cmd == nil || s.app.said != "Sent to the terminal’s clipboard." {
			t.Errorf("%s, it said %q", name, s.app.said)
		}
	}
}

func TestSystemClipboardIsNotUsedOverSSH(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "10.0.0.2 50000 10.0.0.1 22")
	if SystemClipboard() != nil {
		t.Error("it would copy to the clipboard of the computer at the other end")
	}
}

func TestCopyingGoesBothWaysWhereTheScreenMayBeElsewhere(t *testing.T) {
	t.Setenv("TERM_PROGRAM", "muxy")

	// Arrange
	s := newScreen(t, 80, 24)
	s.app.env.CopyBoth = ScreenMayBeElsewhere()

	// Act
	msg := s.app.copy("text")()
	_, cmd := s.app.Update(msg)

	// Assert
	if s.lastCopied() != "text" || cmd == nil {
		t.Errorf("copied %q here, and through the terminal: %v", s.lastCopied(), cmd != nil)
	}
}
