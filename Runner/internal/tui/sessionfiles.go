package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/sys/unix"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// resolve is the absolute path on the runner's computer, since an agent names files from the
// session's folder.
func (s *session) resolve(path string) string {
	if folder := s.summary.Cwd.line(); !filepath.IsAbs(path) && folder != "" {
		return filepath.Join(folder, path)
	}
	return path
}

func (s *session) fileMenu(named string) tea.Cmd {
	env, path := s.env(), s.resolve(named)
	name := filepath.Base(path)
	about := []string{path}
	refusal := refusalByName(path)
	isFile := true
	if s.link.isLocal {
		info, err := os.Stat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			s.say("There’s no file at "+path+" on "+s.link.name+" now.", true)
			return nil
		case err != nil:
			s.say("The file at "+path+" can’t be read.", true)
			return nil
		}
		if isFile = info.Mode().IsRegular(); isFile {
			_, refusal = refusalToOpen(path)
		}
	}
	var rows []pickerRow
	switch {
	case !isFile:
	case env.Open == nil:
		about = append(about, s.whyNotOpen())
	case refusal != "":
		about = append(about, refusal)
	default:
		rows = append(rows, pickerRow{title: "Open", detail: env.opensWhere(), pick: func() tea.Cmd { return s.openFile(name, path) }})
	}
	if isFile {
		rows = append(rows, pickerRow{title: "Save…", detail: "on " + env.here(), pick: func() tea.Cmd {
			s.askWhereToSave(name, savedFrom{path: path})
			return nil
		}})
	}
	if s.link.isLocal && env.Reveal != nil {
		rows = append(rows, pickerRow{title: "Show in its folder", detail: env.opensWhere(), pick: func() tea.Cmd {
			return s.use("Couldn’t show “"+name+"”", "Shown in its folder", func(ctx context.Context) error { return env.Reveal(ctx, path) })
		}})
	}
	menu := newPicker(cut(name, 60), "", append(rows, copyRow("Copy the path", path)))
	menu.about = strings.Join(about, "\n")
	s.panel = menu
	return nil
}

// used is what came of something done with a file or an address.
type used struct {
	session *session
	said    string
	err     error
}

func (s *session) use(problem, done string, do func(ctx context.Context) error) tea.Cmd {
	return func() tea.Msg {
		if err := do(context.Background()); err != nil {
			return used{s, problem + ": " + errorText(err) + ".", err}
		}
		return used{s, done, nil}
	}
}

func (s *session) openedText(name string) string {
	if where := s.env().opensWhere(); where != "" {
		return "Opened “" + name + "” " + where + "."
	}
	return "Opened “" + name + "”."
}

func (s *session) openAddress(address string) tea.Cmd {
	env := s.env()
	return s.use("Couldn’t open the address", s.openedText(address), func(ctx context.Context) error { return env.Open(ctx, address) })
}

// openHere opens a file on this computer, once it's sure the system won't run it.
func (s *session) openHere(name, path string) tea.Cmd {
	env := s.env()
	return s.use("Couldn’t open “"+name+"”", s.openedText(name), func(ctx context.Context) error {
		at, refusal := refusalToOpen(path)
		if refusal != "" {
			return errors.New(strings.TrimSuffix(strings.ToLower(refusal[:1])+refusal[1:], "."))
		}
		return env.Open(ctx, at)
	})
}

func (s *session) openFile(name, path string) tea.Cmd {
	if s.link.isLocal {
		return s.openHere(name, path)
	}
	return s.download(path, func(file string) tea.Cmd { return s.openHere(name, file) })
}

func (s *session) openPicture(p *picture) tea.Cmd {
	env, data := s.env(), p.data
	return s.use("Couldn’t open the image", s.openedText(p.name()), func(ctx context.Context) error {
		extension := imageExtension(data)
		if extension == "" {
			return errors.New("it isn’t a PNG, JPEG, GIF, or WebP image")
		}
		path, err := newFileIn(env.Files, "Image"+extension)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return errors.New("there’s no room for it on this computer")
		}
		return env.Open(ctx, path)
	})
}

// newFileIn is where to put a file for the system to open, in a folder of its own so its name can be
// kept.
func newFileIn(folder, name string) (string, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", errors.New("there’s nowhere to put it on this computer")
	}
	own, err := os.MkdirTemp(folder, "")
	if err != nil {
		return "", errors.New("there’s nowhere to put it on this computer")
	}
	return filepath.Join(own, safeName(name)), nil
}

// safeName is a runner's name for a file, as one file in a folder here.
func safeName(name string) string {
	name = strings.ReplaceAll(clean(name).line(), "/", "-")
	if name == "" || name[0] == '.' {
		return "file" + name
	}
	return name
}

// keptFor is how long a file read to be opened stays, since the app it's open in may read it again.
const keptFor = 24 * time.Hour

func clearOldFiles(folder string) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > keptFor {
			_ = os.RemoveAll(filepath.Join(folder, e.Name()))
		}
	}
}

// download is a file being read from another computer's runner.
type download struct {
	name       string
	size, done atomic.Int64
	stop       context.CancelFunc
}

type downloaded struct {
	session  *session
	download *download
	path     string
	err      error
	then     func(path string) tea.Cmd
}

func (s *session) download(path string, then func(path string) tea.Cmd) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	d := &download{name: filepath.Base(path), stop: cancel}
	d.size.Store(-1)
	s.downloads = append(s.downloads, d)
	s.notice = ""
	c, id, folder := s.link.client, s.id, s.env().Files
	return func() tea.Msg {
		file, err := d.read(ctx, c, id, path, folder)
		return downloaded{s, d, file, err, then}
	}
}

func (d *download) read(ctx context.Context, c *client.Client, sessionID, path, folder string) (_ string, err error) {
	if c == nil {
		return "", errors.New("its runner isn’t connected")
	}
	from, err := c.ReadFile(ctx, sessionID, path)
	if err != nil {
		return "", err
	}
	d.size.Store(from.Size)
	to, err := newFileIn(folder, from.Name)
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(filepath.Dir(to))
		}
	}()
	f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // G304: a new file in the TUI's own folder.
	if err != nil {
		return "", errors.New("it couldn’t be written on this computer")
	}
	err = from.CopyTo(ctx, f, d.done.Store)
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return "", err
	}
	markDownloaded(to)
	return to, nil
}

func (s *session) tookDownload(msg downloaded) tea.Cmd {
	i := -1
	for at, d := range s.downloads {
		if d == msg.download {
			i = at
		}
	}
	if i < 0 {
		// It was stopped.
		if msg.path != "" {
			_ = os.RemoveAll(filepath.Dir(msg.path))
		}
		return nil
	}
	s.downloads = append(s.downloads[:i:i], s.downloads[i+1:]...)
	if msg.err != nil {
		s.say("Couldn’t read “"+clean(msg.download.name).line()+"” from "+s.link.name+": "+errorText(msg.err), true)
		return nil
	}
	return msg.then(msg.path)
}

func (s *session) stopDownload(d *download) {
	d.stop()
	for i, other := range s.downloads {
		if other == d {
			s.downloads = append(s.downloads[:i:i], s.downloads[i+1:]...)
			s.say("Stopped reading “"+clean(d.name).line()+"”.", false)
			return
		}
	}
}

// drawDownloads is a row for each file being read, with how far it is and a button to stop it.
func (s *session) drawDownloads(width int) block {
	var out block
	for i, d := range s.downloads {
		var bar buttons
		progress := "Reading “" + clean(d.name).line() + "” from " + s.link.name
		if size := d.size.Load(); size >= 0 {
			progress += fmt.Sprintf(", %s of %s", sizeText(d.done.Load()), sizeText(size))
		}
		stop := "Stop"
		if i == len(s.downloads)-1 {
			stop += " (Esc)"
		}
		stopButton := button(stop)
		bar.text = "↓ " + cut(progress, width-ansi.StringWidth(stopButton)-4)
		bar.add(stopButton, func() tea.Cmd { s.stopDownload(d); return nil })
		out.stack(bar.done())
	}
	return out
}

// savedFrom is what's being saved: bytes already here, or a file on the runner's computer.
type savedFrom struct {
	data []byte
	path string
}

func (s *session) askWhereToSave(name string, from savedFrom) {
	folder := "~/Downloads"
	if info, err := os.Stat(expandHome(folder)); err != nil || !info.IsDir() {
		folder = "~"
	}
	ask := &textPrompt{title: "Save on " + s.env().here() + " as", input: newInput("~/path/to/file")}
	ask.input.SetValue(filepath.Join(folder, safeName(name)))
	ask.input.CursorEnd()
	ask.enter = func(typed string) tea.Cmd { return s.saveTo(typed, safeName(name), from, ask) }
	s.panel = ask
}

func (s *session) saveTo(typed, name string, from savedFrom, ask *textPrompt) tea.Cmd {
	ask.input.SetValue(typed)
	to := expandHome(typed)
	if !filepath.IsAbs(to) {
		s.say("Give the whole path, starting with / or ~.", true)
		return s.askAgain(ask)
	}
	if info, err := os.Stat(to); err == nil && info.IsDir() {
		to = filepath.Join(to, name)
	}
	if info, err := os.Stat(filepath.Dir(to)); err != nil || !info.IsDir() {
		s.say("There’s no folder at "+filepath.Dir(to)+".", true)
		return s.askAgain(ask)
	}
	info, err := os.Lstat(to)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return s.save(from, to, false)
	case err != nil || info.IsDir():
		s.say("Nothing can be saved at "+to+".", true)
		return s.askAgain(ask)
	}
	s.panel = &confirmation{
		question: "There’s already a file at " + to + ". Replace it?",
		yes:      func() tea.Cmd { return s.save(from, to, true) },
		no:       func() { s.panel = ask },
	}
	return nil
}

// askAgain puts back a prompt whose answer couldn't be used, as it was typed.
func (s *session) askAgain(ask *textPrompt) tea.Cmd {
	again := *ask
	again.enter = ask.enter
	s.panel = &again
	return nil
}

func (s *session) save(from savedFrom, to string, replace bool) tea.Cmd {
	saved := "Saved " + to + "."
	problem := "Couldn’t save it"
	switch {
	case from.data != nil:
		return s.use(problem, saved, func(context.Context) error {
			return writeNew(strings.NewReader(string(from.data)), to, replace)
		})
	case s.link.isLocal:
		return s.use(problem, saved, func(context.Context) error { return copyTo(from.path, to, replace) })
	}
	return s.download(from.path, func(file string) tea.Cmd {
		return s.use(problem, saved, func(context.Context) error {
			defer func() { _ = os.RemoveAll(filepath.Dir(file)) }()
			return copyTo(file, to, replace)
		})
	})
}

func copyTo(from, to string, replace bool) error {
	// Opening a pipe would wait for something to write to it.
	if info, err := os.Stat(from); err != nil || !info.Mode().IsRegular() {
		return errors.New("the file can’t be read")
	}
	f, err := os.Open(from) //nolint:gosec // G304: a file the person chose to save.
	if err != nil {
		return errors.New("the file can’t be read")
	}
	defer func() { _ = f.Close() }()
	if err := writeNew(f, to, replace); err != nil {
		return err
	}
	keepMark(from, to)
	return nil
}

// writeNew writes a file that no program can run, and never over another unless replace is set.
func writeNew(from io.Reader, to string, replace bool) error {
	at := to
	if replace {
		// What's there stays until all of the new one is written.
		at = filepath.Join(filepath.Dir(to), fmt.Sprintf(".%s.%d", filepath.Base(to), time.Now().UnixNano()))
	}
	f, err := os.OpenFile(at, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // G302, G304: a file the person saves, where they chose, as other programs save theirs.
	switch {
	case errors.Is(err, fs.ErrExist):
		return errors.New("a file has appeared there since you were asked")
	case err != nil:
		return errors.New("nothing can be written there")
	}
	_, err = io.Copy(f, from)
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err == nil && replace {
		err = os.Rename(at, to)
	}
	if err != nil {
		_ = os.Remove(at)
		return errors.New("it couldn’t all be written there")
	}
	return nil
}

// quarantine is where macOS keeps that a file came from elsewhere, for Gatekeeper to check it.
const quarantine = "com.apple.quarantine"

func markDownloaded(path string) {
	if runtime.GOOS == "darwin" {
		_ = unix.Setxattr(path, quarantine, fmt.Appendf(nil, "0081;%08x;Trestle;", time.Now().Unix()), 0)
	}
}

func keepMark(from, to string) {
	if runtime.GOOS != "darwin" {
		return
	}
	mark := make([]byte, 1024)
	if n, err := unix.Getxattr(from, quarantine, mark); err == nil && n > 0 {
		_ = unix.Setxattr(to, quarantine, mark[:n], 0)
	}
}
