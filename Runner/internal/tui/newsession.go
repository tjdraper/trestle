package tui

import (
	"cmp"
	"path"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type sessionStarted struct {
	link   *runnerLink
	answer opened
	err    error
}

type foldersListed struct {
	picker *picker
	text   string
	rows   []pickerRow
}

// pickFolder asks where a new session runs: one of the runners' projects, or a folder typed as a
// path, whose folders come from its runner.
func (d *dashboard) pickFolder() {
	var links []*runnerLink
	for _, l := range d.links {
		if l.client != nil && (d.runner == nil || d.runner == l) {
			links = append(links, l)
		}
	}
	if len(links) == 0 {
		d.notice = "No runner is connected."
		return
	}
	var rows []pickerRow
	for _, l := range links {
		for _, p := range recentFirst(l) {
			rows = append(rows, pickerRow{
				title: p.Name.line(), detail: d.at(l, clean(p.Path).line()),
				marked: d.projectID != "" && d.projectID == p.ProjectID,
				pick:   func() tea.Cmd { return d.pickLine(l, p.Path) },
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
			cmds = append(cmds, d.listFolders(l, p, text))
		}
		return tea.Batch(cmds...)
	}
	d.panel = p
}

type browsed struct {
	Path    string `json:"path"`
	Folders []struct {
		Name string `json:"name"`
		Path string `json:"path"`
	} `json:"folders"`
}

// listFolders lists the folders a typed path could go on to, on a runner. The part after the last
// slash narrows them. Choosing one fills it in, and only the row for the folder itself starts there.
func (d *dashboard) listFolders(l *runnerLink, p *picker, text string) tea.Cmd {
	list := func(folder, start string) tea.Cmd {
		return call(l.client, "files/browse", map[string]any{"path": folder}, func(b browsed, err error) tea.Msg {
			if err != nil {
				return foldersListed{p, text, nil}
			}
			var rows []pickerRow
			if start == "" {
				rows = append(rows, pickerRow{title: "Start in " + clean(b.Path).line(), detail: d.at(l, ""), pick: func() tea.Cmd { return d.pickLine(l, b.Path) }})
			}
			for _, f := range b.Folders {
				if strings.HasPrefix(strings.ToLower(f.Name), strings.ToLower(start)) && (start != "" || !strings.HasPrefix(f.Name, ".")) {
					rows = append(rows, pickerRow{title: clean(f.Path).line() + "/", detail: d.at(l, "folder"), fill: f.Path + "/"})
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

// pickLine asks which harness to use, when the runner has more than one.
func (d *dashboard) pickLine(l *runnerLink, folder string) tea.Cmd {
	if len(l.lines) == 1 {
		return start(l, l.lines[0].LineID, folder)
	}
	var rows []pickerRow
	for _, ln := range l.lines {
		rows = append(rows, pickerRow{title: ln.Name.line(), pick: func() tea.Cmd { return start(l, ln.LineID, folder) }})
	}
	d.panel = newPicker("Agent", "", rows)
	return nil
}

func start(l *runnerLink, lineID, folder string) tea.Cmd {
	params := map[string]any{"lineId": lineID, "cwd": folder}
	return call(l.client, "session/new", params, func(answer opened, err error) tea.Msg {
		return sessionStarted{l, answer, err}
	})
}
