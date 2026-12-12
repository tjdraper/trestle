package service

import (
	"fmt"
	"os"
	"syscall"
	"testing"
)

func TestIsJournalStreamMatchesOnlyTheNamedFile(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	journal, err := os.CreateTemp(dir, "journal")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = journal.Close() }()
	terminal, err := os.CreateTemp(dir, "terminal")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = terminal.Close() }()
	info, err := journal.Stat()
	if err != nil {
		t.Fatal(err)
	}
	st := info.Sys().(*syscall.Stat_t)
	value := fmt.Sprintf("%d:%d", st.Dev, st.Ino)

	// Act
	journalMatches := isJournalStream(value, journal)
	inheritedMatches := isJournalStream(value, terminal)
	unsetMatches := isJournalStream("", journal)

	// Assert
	if !journalMatches {
		t.Errorf("the file JOURNAL_STREAM names wasn't taken for the journal")
	}
	if inheritedMatches {
		t.Errorf("a file JOURNAL_STREAM doesn't name was taken for the journal")
	}
	if unsetMatches {
		t.Errorf("an unset JOURNAL_STREAM was taken for the journal")
	}
}
