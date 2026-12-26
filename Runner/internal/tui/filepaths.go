package tui

import (
	"os"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// filePrompt asks for a file on this computer by its path, which Tab completes.
type filePrompt struct {
	input   textinput.Model
	matches []string
	notice  string
	// scrolled is how far the matches are.
	scrolled scroller
	attach   func(path string)
}

func newFilePrompt(attach func(string)) *filePrompt {
	return &filePrompt{input: newInput("~/path/to/file"), attach: attach}
}

func (f *filePrompt) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	f.notice = ""
	switch msg.String() {
	case "esc":
		return true, nil
	case "enter":
		path, ok := attachable(f.input.Value())
		if !ok {
			f.notice = "There’s no file there."
			return false, nil
		}
		f.attach(path)
		return true, nil
	case "tab":
		completed, matches := completePath(f.input.Value())
		f.input.SetValue(completed)
		f.input.CursorEnd()
		f.matches, f.scrolled = matches, scroller{}
		return false, nil
	}
	f.matches = nil
	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	return false, cmd
}

func (f *filePrompt) paste(text string) tea.Cmd {
	f.input, _ = f.input.Update(tea.PasteMsg{Content: strings.TrimSpace(text)})
	return nil
}

func (f *filePrompt) hints() string { return "Tab complete · ⏎ attach · Esc back" }

func (f *filePrompt) view(width, height int) block {
	f.input.SetWidth(max(width-14, 10))
	out := blockOf(bold.Render("Attach a file") + "  " + f.input.View())
	if len(f.matches) > 0 {
		var rows []row
		for _, m := range f.matches {
			rows = append(rows, textRow(dim.Render(cut(clean(m).line(), width-barWidth))))
		}
		out.add("")
		out.stack(f.scrolled.fitting("files", rows, width, height-2))
	}
	if f.notice != "" {
		out.add("", yellow.Render(f.notice))
	}
	return out
}

func expandHome(path string) string {
	rest, ok := strings.CutPrefix(path, "~")
	home, err := os.UserHomeDir()
	if !ok || err != nil || rest != "" && rest[0] != '/' {
		return path
	}
	return home + rest
}

// attachable is the file a typed or dropped path names. Terminals quote a dropped path or escape
// the spaces in it.
func attachable(typed string) (string, bool) {
	path := strings.TrimSpace(typed)
	if n := len(path); n > 1 && (path[0] == '\'' || path[0] == '"') && path[n-1] == path[0] {
		path = path[1 : n-1]
	}
	for _, candidate := range []string{path, strings.ReplaceAll(path, `\ `, " ")} {
		candidate = expandHome(candidate)
		info, err := os.Stat(candidate)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if absolute, err := filepath.Abs(candidate); err == nil {
			return absolute, true
		}
	}
	return "", false
}

// completePath adds what every match of a typed path has in common, and names the matches when
// there's more than one.
func completePath(typed string) (string, []string) {
	folder, start := filepath.Split(typed)
	from := expandHome(folder)
	if from == "" {
		from = "."
	}
	entries, err := os.ReadDir(from)
	if err != nil {
		return typed, nil
	}
	var names []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, start) || start == "" && name[0] == '.' {
			continue
		}
		if info, err := os.Stat(filepath.Join(from, name)); err == nil && info.IsDir() {
			name += "/"
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return typed, nil
	}
	common := names[0]
	for _, name := range names[1:] {
		for !strings.HasPrefix(name, common) {
			runes := []rune(common)
			common = string(runes[:len(runes)-1])
		}
	}
	if len(names) == 1 {
		names = nil
	}
	return folder + common, names
}
