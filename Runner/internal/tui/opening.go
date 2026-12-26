package tui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/godbus/dbus/v5"
)

// opensAs are the kinds of file the system shows rather than runs, by extension. Anything else, such
// as an app, a script, an installer, or a document that can carry macros, may only be saved or shown
// in its folder, since a session's agent chooses what a path names.
var opensAs = extensions(`
	png jpg jpeg gif webp heic heif tif tiff bmp svg ico pdf
	txt text md markdown log rst csv tsv json jsonl xml yml yaml toml ini conf cfg html htm
	docx xlsx pptx odt ods odp rtf pages numbers key epub
	mp4 m4v mov webm mkv mp3 m4a wav flac ogg aac
	go swift ts tsx jsx c h cc cpp hpp m mm rs java kt cs sql css scss qml proto patch diff mod sum lock`)

func extensions(list string) map[string]bool {
	out := map[string]bool{}
	for _, e := range strings.Fields(list) {
		out["."+e] = true
	}
	return out
}

const couldRun = "It isn’t opened from here, since the system could run it."

// refusalByName is why a file with a name can't be opened, or empty. One without an extension is
// settled by what's in it, in refusalToOpen.
func refusalByName(path string) string {
	if ext := strings.ToLower(filepath.Ext(path)); ext != "" && !opensAs[ext] {
		return couldRun
	}
	return ""
}

// refusalToOpen is why a file on this computer can't be opened, or empty, with the path it really is
// at, since a link can be named as something it doesn't lead to.
func refusalToOpen(path string) (at, refusal string) {
	at, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", "It can’t be read."
	}
	info, err := os.Stat(at)
	switch {
	case err != nil:
		return "", "It can’t be read."
	case !info.Mode().IsRegular():
		return at, "It isn’t a file."
	}
	if refusal := refusalByName(at); refusal != "" {
		return at, refusal
	}
	if filepath.Ext(at) == "" && (info.Mode()&0o111 != 0 || !isPlainText(at)) {
		return at, couldRun
	}
	return at, ""
}

func isPlainText(path string) bool {
	f, err := os.Open(path) //nolint:gosec // G304: a file the person chose to open.
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	start, err := io.ReadAll(io.LimitReader(f, 8192))
	if err != nil || bytes.HasPrefix(start, []byte("#!")) || bytes.IndexByte(start, 0) >= 0 {
		return false
	}
	// The end may be part of a letter.
	for i := 0; i < utf8.UTFMax && len(start) > 0 && !utf8.Valid(start); i++ {
		start = start[:len(start)-1]
	}
	return utf8.Valid(start)
}

// SystemOpener opens a file or an address in the app the system has for it. It's nil over SSH, where
// that would show on the other computer's screen, and where there's no desktop to show it.
func SystemOpener() func(ctx context.Context, what string) error {
	tool := openingTool()
	if tool == "" {
		return nil
	}
	return func(ctx context.Context, what string) error { return launch(ctx, tool, what) }
}

// SystemRevealer shows a file in its folder. It's nil where SystemOpener is.
func SystemRevealer() func(ctx context.Context, path string) error {
	tool := openingTool()
	switch {
	case tool == "":
		return nil
	case runtime.GOOS == "darwin":
		return func(ctx context.Context, path string) error { return launch(ctx, tool, "-R", path) }
	}
	return func(ctx context.Context, path string) error {
		if showInFileManager(ctx, path) == nil {
			return nil
		}
		return launch(ctx, tool, filepath.Dir(path))
	}
}

func openingTool() string {
	switch {
	case isOverSSH():
		return ""
	case runtime.GOOS == "darwin":
		return "/usr/bin/open"
	case os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "":
		return ""
	}
	path, err := exec.LookPath("xdg-open")
	if err != nil {
		return ""
	}
	return path
}

func showInFileManager(ctx context.Context, path string) error {
	bus, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return err
	}
	defer func() { _ = bus.Close() }()
	file := (&url.URL{Scheme: "file", Path: path}).String()
	return bus.Object("org.freedesktop.FileManager1", "/org/freedesktop/FileManager1").
		CallWithContext(ctx, "org.freedesktop.FileManager1.ShowItems", 0, []string{file}, "").Err
}

// failsWithin is how long an opener has to fail. On some desktops xdg-open runs until the app it
// started closes.
const failsWithin = 2 * time.Second

func launch(ctx context.Context, tool string, args ...string) error {
	// What it opens outlives the TUI, so it's in a session of its own that closing the terminal leaves.
	cmd := exec.CommandContext(context.WithoutCancel(ctx), tool, args...) //nolint:gosec // G204: the system's own opener, with a path or address checked first.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return errors.New("this computer couldn’t open it")
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case err := <-ended:
		if err != nil {
			return errors.New("this computer has nothing to open it with")
		}
	case <-time.After(failsWithin):
	}
	return nil
}

// imageExtension is the extension for an image's bytes, or empty for anything the transcript
// wouldn't draw, whatever it's named.
func imageExtension(data []byte) string {
	return map[string]string{
		"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp",
	}[http.DetectContentType(data)]
}
