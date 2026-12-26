package tui

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Clipping is what the clipboard holds besides text.
type Clipping struct {
	files []string
	image []byte
	// extension is the image's kind, such as .png.
	extension string
}

// ClipboardReader looks in this computer's clipboard for files or an image. It's nil over SSH, where
// that would be the wrong computer's.
func ClipboardReader() func(context.Context) (Clipping, error) {
	switch {
	case isOverSSH():
		return nil
	case runtime.GOOS == "darwin":
		return readPasteboard
	}
	return readSelection
}

func isOverSSH() bool { return os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" }

// The pasteboard is read by macOS's own osascript. AppKit linked into trestle would load with every
// command and with the runner.
//
//go:embed pasteboard.js
var pasteboardScript string

func readPasteboard(ctx context.Context) (Clipping, error) {
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", pasteboardScript).Output() //nolint:gosec // G204: the script embedded above.
	if err != nil {
		return Clipping{}, fmt.Errorf("the clipboard couldn’t be read: %w", err)
	}
	return readClipping(out)
}

// readClipping reads the script's answer: a line of JSON, then the image's bytes.
func readClipping(out []byte) (Clipping, error) {
	head, image, _ := bytes.Cut(out, []byte("\n"))
	var found struct {
		Files []string `json:"files"`
		Image string   `json:"image"`
	}
	if err := json.Unmarshal(head, &found); err != nil {
		return Clipping{}, fmt.Errorf("the clipboard couldn’t be read: %w", err)
	}
	c := Clipping{files: found.Files}
	if found.Image != "" && len(image) > 0 {
		c.image, c.extension = image, found.Image
	}
	return c, nil
}

// imageTypes are the kinds of image a prompt can hold, with the best first.
var imageTypes = []struct{ mime, extension string }{
	{"image/png", ".png"}, {"image/jpeg", ".jpg"}, {"image/webp", ".webp"}, {"image/gif", ".gif"},
}

func readSelection(ctx context.Context) (Clipping, error) {
	var list, read []string
	missing := errors.New("install wl-clipboard to paste images and files here")
	switch {
	case os.Getenv("WAYLAND_DISPLAY") != "":
		list, read = []string{"wl-paste", "--list-types"}, []string{"wl-paste", "--no-newline", "--type"}
	case os.Getenv("DISPLAY") != "":
		missing = errors.New("install xclip to paste images and files here")
		list = []string{"xclip", "-selection", "clipboard", "-o", "-t", "TARGETS"}
		read = []string{"xclip", "-selection", "clipboard", "-o", "-t"}
	default:
		return Clipping{}, errors.New("there’s no desktop here to paste images and files from")
	}
	if _, err := exec.LookPath(list[0]); err != nil {
		return Clipping{}, missing
	}
	run := func(command ...string) ([]byte, error) {
		return exec.CommandContext(ctx, command[0], command[1:]...).Output() //nolint:gosec // G204: one of the commands above, with a type this names.
	}
	offered, err := run(list...)
	if err != nil {
		// Both fail when the clipboard is empty.
		return Clipping{}, ctx.Err()
	}
	types := strings.Fields(string(offered))
	if slices.Contains(types, "text/uri-list") {
		if addresses, err := run(append(read, "text/uri-list")...); err == nil {
			if files := filesListed(string(addresses)); len(files) > 0 {
				return Clipping{files: files}, nil
			}
		}
	}
	for _, t := range imageTypes {
		if slices.Contains(types, t.mime) {
			image, err := run(append(read, t.mime)...)
			if err != nil {
				return Clipping{}, fmt.Errorf("the clipboard couldn’t be read: %w", err)
			}
			return Clipping{image: image, extension: t.extension}, nil
		}
	}
	return Clipping{}, nil
}

// filesListed are the files in a text/uri-list (RFC 2483).
func filesListed(list string) []string {
	var files []string
	for line := range strings.Lines(list) {
		line = strings.TrimSpace(line)
		if path, ok := localPath(line); ok && strings.HasPrefix(line, "file:") {
			files = append(files, path)
		}
	}
	return files
}

// readWithin is how long the clipboard gets to answer, since another program holds what's in it.
const readWithin = 5 * time.Second

// lookInClipboard asks the app to attach what's in the clipboard. text is what was pasted, which goes
// in the prompt when it isn't the names of the files there.
type lookInClipboard struct {
	session *session
	text    string
}

type clipboardRead struct {
	lookInClipboard
	found Clipping
	err   error
}

func (a *app) readClipboard(msg lookInClipboard) tea.Cmd {
	if a.env.ReadClipboard == nil {
		if msg.text != "" {
			return msg.session.prompt.insert(msg.text)
		}
		msg.session.say("What you copied is on the computer you’re at, which this one can’t reach. "+sameSessionsThere, false)
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(a.ctx, readWithin)
		defer cancel()
		found, err := a.env.ReadClipboard(ctx)
		return clipboardRead{msg, found, err}
	}
}

const sameSessionsThere = "Running trestle there reaches the same sessions."

func (a *app) tookClipboard(msg clipboardRead) tea.Cmd {
	s := msg.session
	if msg.text != "" && !namesOf(msg.found.files, msg.text) {
		return s.prompt.insert(msg.text)
	}
	switch {
	case msg.err != nil:
		s.say("Nothing was pasted: "+errorText(msg.err)+".", true)
	case len(msg.found.files) > 0:
		s.attach(msg.found.files...)
	case len(msg.found.image) > 0:
		s.prompt.files = append(s.prompt.files, pastedImage(msg.found.extension, msg.found.image))
		s.notice = ""
	case a.env.CopyBoth:
		s.say("There’s no image or file in this computer’s clipboard. If you copied it on another computer, run trestle there, which reaches the same sessions.", false)
	default:
		s.say("There’s no image or file in the clipboard.", false)
	}
	return nil
}

// mayBeFileNames is whether a paste could be only the names of files copied in the Finder, which is
// all Muxy pastes for them.
func mayBeFileNames(text string) bool {
	names := pastedNames(text)
	for _, name := range names {
		if ext := filepath.Ext(name); len(ext) < 2 || len(ext) > 10 || strings.ContainsAny(ext, " \t") || strings.Contains(name, "/") {
			return false
		}
	}
	return len(names) > 0 && len(text) < longestDrop
}

func pastedNames(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' })
}

func namesOf(files []string, text string) bool {
	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	pasted := pastedNames(text)
	slices.Sort(names)
	slices.Sort(pasted)
	return len(files) > 0 && slices.Equal(names, pasted)
}

// pathNotHere says why a dropped file's path went in the prompt as text.
type pathNotHere struct{ session *session }

func (a *app) explainPath(msg pathNotHere) {
	if a.env.ReadClipboard == nil || a.env.CopyBoth {
		msg.session.say("There’s no such file on this computer, so its path was pasted as text. If the file is on the computer you’re at, run trestle there, which reaches the same sessions.", false)
	}
}
