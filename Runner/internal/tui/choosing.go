package tui

import (
	"net/http"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// choose does what a click on a target does, or Return on a message with only one: it goes straight
// there when nothing more has to be asked.
func (s *session) choose(t *target) tea.Cmd {
	env := s.env()
	switch t.kind {
	case toSession:
		return msgCmd(openLink{s, t.where})
	case toLoad:
		return s.load(t.picture)
	case toWeb:
		if t.isWhole && env.Open != nil {
			return s.openAddress(t.where)
		}
	case toPicture:
		if t.picture.kind == inSession && env.Open != nil {
			return s.withData(t.picture, func() tea.Cmd { return s.openPicture(t.picture) })
		}
	}
	return s.menuFor(t)
}

// menuFor lists what can be done with a target.
func (s *session) menuFor(t *target) tea.Cmd {
	switch t.kind {
	case toSession, toLoad:
		return s.choose(t)
	case toWeb:
		s.panel = s.addressMenu(t.where)
	case toFile:
		return s.fileMenu(t.where)
	case toPicture:
		return s.pictureMenu(t.picture)
	}
	return nil
}

// chooseFrom goes to what an item names, or lists it when there's more than one.
func (s *session) chooseFrom(it *item, one func(*target) tea.Cmd) tea.Cmd {
	targets := s.view.targetsIn(it)
	switch len(targets) {
	case 0:
		s.say("There’s nothing to open in it.", false)
		return nil
	case 1:
		return one(targets[0])
	}
	var rows []pickerRow
	for _, t := range targets {
		r := pickerRow{title: t.where, pick: func() tea.Cmd { return s.menuFor(t) }}
		switch t.kind {
		case toFile:
			r.title, r.detail = filepath.Base(t.where), t.where
		case toWeb:
			r.detail = "web page"
		case toSession:
			title, st := s.view.elements.around.describeLink(t.where)
			if title == "" {
				title = "Trestle session"
			}
			r.title, r.detail = title, st.name
		case toPicture:
			r.title = t.picture.describe()
			if t.picture.kind != inSession {
				r.detail = t.where
			}
		}
		rows = append(rows, r)
	}
	s.panel = newPicker("Open", "", rows)
	return nil
}

func (s *session) env() Env {
	if s.view.elements.around == nil {
		return Env{}
	}
	return *s.view.elements.around.env
}

// here is what this computer is called, for saying where a file goes or a window opens.
func (e Env) here() string {
	if e.DeviceName == "" {
		return "this computer"
	}
	return e.DeviceName
}

// opensWhere is said beside what opens in a window, when that may not be the screen in front of the
// person.
func (e Env) opensWhere() string {
	if e.CopyBoth {
		return "on " + e.here() + "’s own screen"
	}
	return ""
}

func (s *session) whyNotOpen() string {
	if isOverSSH() {
		return "Over SSH, it would open on " + s.env().here() + "’s screen."
	}
	return "There’s no desktop here to open it with."
}

func copyRow(title, text string) pickerRow {
	return pickerRow{title: title, pick: func() tea.Cmd { return msgCmd(copyRequested{text}) }}
}

func (s *session) addressMenu(address string) *picker {
	var rows []pickerRow
	about := address
	if s.env().Open == nil {
		about += "\n" + s.whyNotOpen()
	} else {
		title := "Open in the browser"
		if strings.HasPrefix(strings.ToLower(address), "mailto:") {
			title = "Write an email"
		}
		rows = append(rows, pickerRow{title: title, detail: s.env().opensWhere(), pick: func() tea.Cmd { return s.openAddress(address) }})
	}
	p := newPicker("Link", "", append(rows, copyRow("Copy the address", address)))
	p.about = about
	return p
}

func (s *session) pictureMenu(p *picture) tea.Cmd {
	if p.kind == onRunner {
		return s.runnerPictureMenu(p)
	}
	env := s.env()
	var rows []pickerRow
	about := ""
	if p.kind == onWeb {
		about = p.where
		rows = append(rows, s.loadingRows(p)...)
	}
	if p.kind == inSession || len(p.data) > 0 {
		if env.Open != nil {
			rows = append(rows, pickerRow{title: "Open", detail: env.opensWhere(), pick: func() tea.Cmd {
				return s.withData(p, func() tea.Cmd { return s.openPicture(p) })
			}})
		} else {
			about = strings.TrimSpace(about + "\n" + s.whyNotOpen())
		}
		rows = append(rows, pickerRow{title: "Save…", detail: "on " + env.here(), pick: func() tea.Cmd {
			return s.withData(p, func() tea.Cmd {
				extension := imageExtension(p.data)
				name := strings.TrimSuffix(p.name(), filepath.Ext(p.name())) + extension
				s.askWhereToSave(name, savedFrom{data: p.data})
				return nil
			})
		}})
	}
	if p.kind == onWeb {
		rows = append(rows, s.addressMenu(p.where).rows...)
	}
	menu := newPicker(cut(p.describe(), 60), "", rows)
	menu.about = about
	s.panel = menu
	return nil
}

func (s *session) runnerPictureMenu(p *picture) tea.Cmd {
	cmd := s.fileMenu(p.where)
	if menu, ok := s.panel.(*picker); ok && cmd == nil {
		menu.rows = append(s.loadingRows(p), menu.rows...)
	}
	return cmd
}

// loadingRows load a picture that isn't in the session, and choose whether others like it load
// without asking.
func (s *session) loadingRows(p *picture) []pickerRow {
	around := s.view.elements.around
	canLoad := p.kind == onRunner || imageAddress(p.where) != nil
	if !around.drawsImages() || !canLoad {
		return nil
	}
	var rows []pickerRow
	if p.state == pictureWaiting || p.state == pictureFailed {
		rows = append(rows, pickerRow{title: "Load image", pick: func() tea.Cmd { return s.load(p) }})
	}
	keep := func(err error) tea.Cmd {
		if err != nil {
			s.say(sentence(err), true)
		}
		if p.state == pictureWaiting && s.trusts(p) {
			return s.load(p)
		}
		return nil
	}
	from, trust, forget := s.link.name, func() error { return around.trusted.trustRunner(s.link.keyHash, s.link.name) },
		func() error { return around.trusted.forgetRunner(s.link.keyHash) }
	if p.kind == onWeb {
		from = imageAddress(p.where).Hostname()
		trust = func() error { return around.trusted.trustHost(from) }
		forget = func() error { return around.trusted.forgetHost(from) }
	} else if s.link.keyHash == "" {
		return rows
	}
	if s.trusts(p) {
		return append(rows, pickerRow{title: "Stop loading images from " + from + " without asking", pick: func() tea.Cmd { return keep(forget()) }})
	}
	return append(rows, pickerRow{title: "Always load images from " + from, pick: func() tea.Cmd { return keep(trust()) }})
}

// pickTrusted lists where images load from without asking, to take any out.
func (a *app) pickTrusted() {
	var rows []pickerRow
	add := func(name, kind string, forget func() error) {
		rows = append(rows, pickerRow{title: name, detail: kind, pick: func() tea.Cmd {
			a.dashboard.panel = &confirmation{
				question: "Ask again before loading images from " + name + "?",
				yes: func() tea.Cmd {
					if err := forget(); err != nil {
						a.dashboard.notice = sentence(err)
					}
					return nil
				},
			}
			return nil
		}})
	}
	for _, host := range a.around.trusted.Hosts {
		add(clean(host).line(), "website", func() error { return a.around.trusted.forgetHost(host) })
	}
	for hash, name := range a.around.trusted.Runners {
		add(clean(name).line(), "files on its computer", func() error { return a.around.trusted.forgetRunner(hash) })
	}
	if len(rows) == 0 {
		a.dashboard.notice = "Images load without asking from nowhere yet. An image’s own menu adds where it’s from."
		return
	}
	p := newPicker("Images load without asking from", "", rows)
	p.says = "↑↓ choose · ⏎ ask again · Esc back"
	a.dashboard.panel = p
}

// webTransport is how web images are fetched, apart from anything else the process fetches.
func webTransport() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DisableKeepAlives = true
	return t
}
