package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestPastingLooksInTheClipboardWhenTheTerminalSendsNoText(t *testing.T) {
	t.Parallel()

	// Arrange
	file := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	empty, ctrlV := tea.PasteMsg{}, pressed("ctrl+v")
	image := Clipping{image: []byte("png"), extension: ".png"}

	for name, c := range map[string]struct {
		paste tea.Msg
		found Clipping
		err   error
		files string
		text  string
		says  string
	}{
		"an image, as foot pastes it":        {paste: empty, found: image, files: "Pasted Image.png"},
		"an image, as Muxy pastes it":        {paste: ctrlV, found: image, files: "Pasted Image.png"},
		"files":                              {paste: empty, found: Clipping{files: []string{file, file}}, files: "notes.txt notes.txt"},
		"a file's name, as Muxy pastes it":   {paste: tea.PasteMsg{Content: "notes.txt"}, found: Clipping{files: []string{file}}, files: "notes.txt"},
		"text that's like a file's name":     {paste: tea.PasteMsg{Content: "other.txt"}, found: Clipping{files: []string{file}}, text: "other.txt"},
		"such text, when there's no reading": {paste: tea.PasteMsg{Content: "other.txt"}, err: errors.New("no"), text: "other.txt"},
		"a folder":                           {paste: empty, found: Clipping{files: []string{filepath.Dir(file)}}, says: "is a folder"},
		"nothing":                            {paste: empty, says: "There’s no image or file in the clipboard."},
		"no tool":                            {paste: empty, err: errors.New("install wl-clipboard to paste images and files here"), says: "install wl-clipboard"},
	} {
		s := newScreen(t, 100, 30)
		s.app.env.ReadClipboard = func(context.Context) (Clipping, error) { return c.found, c.err }

		// Act
		s.send(c.paste)

		// Assert
		open := s.app.showing
		var files []string
		for _, f := range open.prompt.files {
			files = append(files, f.name)
		}
		if got := strings.Join(files, " "); got != c.files || open.prompt.area.Value() != c.text || !strings.Contains(open.notice, c.says) {
			t.Errorf("%s: attached %q, put in %q, and said %q", name, got, open.prompt.area.Value(), open.notice)
		}
	}
}

func TestPastingOverSSHSaysWhereTheClipboardIs(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct{ paste, text, says string }{
		"nothing pasted":        {"", "", "What you copied is on the computer you’re at"},
		"a file dropped there":  {`/Users/me/Desktop/a\ b.png`, `/Users/me/Desktop/a\ b.png`, "no such file on this computer"},
		"text like a file name": {"notes.txt", "notes.txt", ""},
		"a slash command":       {"/compact", "/compact", ""},
	} {
		// Arrange
		s := newScreen(t, 80, 30)
		open := s.app.showing

		// Act
		s.send(tea.PasteMsg{Content: c.paste})

		// Assert
		if open.prompt.area.Value() != c.text || !strings.Contains(open.notice, c.says) || c.says == "" && open.notice != "" {
			t.Errorf("%s: put in %q, and said %q", name, open.prompt.area.Value(), open.notice)
		}
		if c.says != "" {
			// The whole of it shows, however narrow the terminal.
			s.find("same sessions.")
		}
	}
}

func TestClipboardIsNotReadOverSSH(t *testing.T) {
	t.Setenv("SSH_TTY", "/dev/pts/1")
	if ClipboardReader() != nil {
		t.Error("it would read the clipboard of the computer at the other end")
	}
}

func TestReadingWhatTheClipboardHolds(t *testing.T) {
	t.Parallel()

	// Act
	image, imageErr := readClipping([]byte("{\"image\":\".png\"}\n\x89PNG\n\x00"))
	files, filesErr := readClipping([]byte("{\"files\":[\"/a b\"]}\n"))
	nothing, nothingErr := readClipping([]byte("{}\n"))
	_, badErr := readClipping([]byte("execution error"))
	listed := filesListed("# from a file manager\r\nfile:///a%20b\r\nhttps://example.com/c\r\n")

	// Assert
	if string(image.image) != "\x89PNG\n\x00" || image.extension != ".png" || len(files.files) != 1 || files.files[0] != "/a b" {
		t.Errorf("read %+v and %+v", image, files)
	}
	if len(nothing.files) > 0 || len(nothing.image) > 0 || errors.Join(imageErr, filesErr, nothingErr) != nil || badErr == nil {
		t.Errorf("read %+v from nothing, with %v, %v, %v, and %v", nothing, imageErr, filesErr, nothingErr, badErr)
	}
	if len(listed) != 1 || listed[0] != "/a b" {
		t.Errorf("listed %q", listed)
	}
}
