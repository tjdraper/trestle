package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestAttachmentsAreRemovedFromTheKeyboardAndTheMouse(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 80, 40)
	c := &s.app.showing.prompt
	c.files = []*attachment{{name: "one.txt"}, {name: "two.txt"}, {name: "three.txt"}}
	names := func() (out string) {
		for _, f := range c.files {
			out += f.name + " "
		}
		return out
	}
	s.rows()

	// Act
	for _, key := range []string{"up", "up", "backspace"} {
		s.send(pressed(key))
	}

	// Assert
	if names() != "one.txt three.txt " || c.chosen != 1 {
		t.Fatalf("left %s, on %d", names(), c.chosen)
	}

	// Act
	s.send(pressed("h"))

	// Assert
	if c.chosen >= 0 || c.area.Value() != "h" {
		t.Errorf("typing left the keyboard on %d, and %q in the box", c.chosen, c.area.Value())
	}

	// Act
	_, y := s.find("one.txt")
	x, _ := s.find("✕")
	s.press(x, y)
	s.release(x, y)

	// Assert
	if names() != "three.txt " {
		t.Errorf("clicking left %s", names())
	}
}

func TestAttachmentIsCheckedBeforeItIsSent(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 80, 40)
	open := s.app.showing
	open.state = "idle"
	path := filepath.Join(t.TempDir(), "gone.txt")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.send(tea.PasteMsg{Content: path})
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	huge := filepath.Join(t.TempDir(), "huge.bin")
	if err := os.WriteFile(huge, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(huge, largestFile+1); err != nil {
		t.Fatal(err)
	}

	// Act
	_, tooLarge := attachmentAt(huge)
	gone := open.prompt.files[0].check()

	// Assert
	if tooLarge == nil || gone == nil {
		t.Errorf("a file over the limit gives %v, and one that's gone %v", tooLarge, gone)
	}
	if got := (&attachment{name: "a.PNG", size: 6 << 20}).detail(); got != "6.3 MB, sent as a file" {
		t.Errorf("a large image says %q", got)
	}
}
