package tui

import (
	"cmp"
	"path"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type foldersListed struct {
	picker *picker
	text   string
	rows   []pickerRow
}

// pickFolder asks where a new session runs: one of the runners' projects, or a folder typed as a
// path, whose folders come from its runner.
func (s *session) pickFolder(links []*runnerLink) {
	links = slices.DeleteFunc(slices.Clone(links), func(l *runnerLink) bool { return l.client == nil })
	if len(links) == 0 {
		s.say("Not connected to "+s.link.name+".", true)
		return
	}
	f := folderPicker{s, links}
	var rows []pickerRow
	for _, l := range links {
		for _, p := range recentFirst(l) {
			rows = append(rows, pickerRow{
				title: p.Name.line(), detail: f.at(l, clean(p.Path).line()),
				marked: l == s.link && p.Path == s.draft.folder,
				pick:   f.pick(l, p.Path),
			})
		}
	}
	p := newPicker("New session in", "a project, or a path such as ~/Code", rows)
	p.hidesRows = func(text string) bool { return strings.HasPrefix(text, "/") || strings.HasPrefix(text, "~") }
	p.typed = func(text string) tea.Cmd {
		p.extra = nil
		if !p.hidesRows(text) {
			return nil
		}
		var cmds []tea.Cmd
		for _, l := range links {
			cmds = append(cmds, f.list(l, p, text))
		}
		return tea.Batch(cmds...)
	}
	s.panel = p
}

// folderPicker chooses a draft's folder on any of some runners.
type folderPicker struct {
	draft *session
	links []*runnerLink
}

func (f folderPicker) pick(l *runnerLink, folder string) func() tea.Cmd {
	return func() tea.Cmd { f.draft.useFolder(l, folder); return nil }
}

// at names a path with its runner, when there's more than one.
func (f folderPicker) at(l *runnerLink, path string) string {
	if len(f.links) == 1 {
		return path
	}
	return nameWith(l, path)
}

type browsed struct {
	Path    string `json:"path"`
	Folders []struct {
		Name string `json:"name"`
		Path string `json:"path"`
	} `json:"folders"`
}

// list lists the folders a typed path could go on to, on a runner. The part after the last
// slash narrows them. Choosing one fills it in, and only the row for the folder itself starts there.
func (f folderPicker) list(l *runnerLink, p *picker, text string) tea.Cmd {
	list := func(folder, start string) tea.Cmd {
		return call(l.client, "files/browse", map[string]any{"path": folder}, func(b browsed, err error) tea.Msg {
			if err != nil {
				return foldersListed{p, text, nil}
			}
			var rows []pickerRow
			if start == "" {
				rows = append(rows, pickerRow{title: "Start in " + clean(b.Path).line(), detail: f.at(l, ""), pick: f.pick(l, b.Path)})
			}
			for _, sub := range b.Folders {
				if strings.HasPrefix(strings.ToLower(sub.Name), strings.ToLower(start)) && (start != "" || !strings.HasPrefix(sub.Name, ".")) {
					rows = append(rows, pickerRow{title: clean(sub.Path).line() + "/", detail: f.at(l, "folder"), fill: sub.Path + "/"})
				}
			}
			return foldersListed{p, text, rows}
		})
	}
	if !strings.HasPrefix(text, "~") {
		folder, start := path.Split(text)
		return list(folder, start)
	}
	// Only the runner knows its home folder.
	return call(l.client, "files/browse", nil, func(b browsed, err error) tea.Msg {
		if err != nil {
			return foldersListed{p, text, nil}
		}
		rest := strings.TrimPrefix(strings.TrimPrefix(text, "~"), "/")
		folder, start := path.Split(b.Path + "/" + rest)
		return list(folder, start)()
	})
}

func (msg foldersListed) take() {
	if msg.picker.input.Value() == msg.text {
		// Each runner's row for the folder itself comes before the folders in it, which more than one
		// runner can have.
		all := slices.Concat(msg.picker.extra, msg.rows)
		slices.SortStableFunc(all, func(a, b pickerRow) int { return cmp.Compare(min(len(a.fill), 1), min(len(b.fill), 1)) })
		// The cursor stays on its row, so Return never takes one that just came.
		if p := msg.picker; p.cursor > 0 && p.cursor < len(p.extra) {
			on := p.extra[p.cursor]
			p.cursor = slices.IndexFunc(all, func(r pickerRow) bool { return r.title == on.title && r.detail == on.detail })
			p.reveal()
		}
		msg.picker.extra = all
	}
}
