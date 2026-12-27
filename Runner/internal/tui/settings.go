package tui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// settingsPage is the app's Settings in the terminal: one runner at a time, with its agents, its
// devices, and its own settings. It shows in place of the list of sessions.
type settingsPage struct {
	app  *app
	link *runnerLink
	// cursor is the chosen row's id, which stays on it as the rows change, and index where it was, for
	// once it's gone.
	cursor   string
	index    int
	scrolled scroller
	panel    panel
	problem  string
}

type settingGroup struct {
	name string
	rows []settingRow
}

type settingRow struct {
	id, title, value string
	about, failure   string
	// does names what choosing it does, or is empty for a row that only says something.
	does string
	do   func() tea.Cmd
}

// closing is a panel with something to end on the runner when it closes, such as a login.
type closing interface{ close() tea.Cmd }

// then runs in the program's Update, with what a request came back with.
type then func() tea.Cmd

// settingsWanted opens the settings on a runner, and then runs next.
type settingsWanted struct {
	link *runnerLink
	next func(p *settingsPage) tea.Cmd
}

func (a *app) openSettings(l *runnerLink) tea.Cmd {
	a.showing = nil
	if a.settings == nil {
		a.settings = &settingsPage{app: a}
	}
	return a.settings.show(l)
}

func (a *app) closeSettings() tea.Cmd {
	cmd := a.settings.dismiss()
	a.settings = nil
	return cmd
}

func (p *settingsPage) show(l *runnerLink) tea.Cmd {
	if l == nil {
		l = p.app.links[0]
	}
	if p.link == l {
		return p.reload()
	}
	cmd := p.dismiss()
	p.link, p.cursor, p.index, p.scrolled, p.problem = l, "", 0, scroller{}, ""
	return tea.Batch(cmd, p.reload())
}

func (p *settingsPage) dismiss() tea.Cmd {
	open := p.panel
	p.panel = nil
	if c, ok := open.(closing); ok {
		return c.close()
	}
	return nil
}

func (p *settingsPage) reload() tea.Cmd { return p.link.loadDetails() }

func (p *settingsPage) step(by int) tea.Cmd {
	links := p.app.links
	return p.show(links[(slices.Index(links, p.link)+by+len(links))%len(links)])
}

// linksChanged leaves a runner that's gone.
func (p *settingsPage) linksChanged() {
	if !slices.Contains(p.app.links, p.link) {
		p.dismiss()
		p.link, p.cursor, p.index, p.scrolled = p.app.links[0], "", 0, scroller{}
	}
}

// askRunner sends the runner a request, and takes its answer, or says why it failed.
func askRunner[T any](p *settingsPage, method string, params any, take func(T) tea.Cmd) tea.Cmd {
	l := p.link
	return call(l.client, method, params, func(answer T, err error) tea.Msg {
		return then(func() tea.Cmd {
			if err != nil {
				p.fail(l, err)
				return l.loadDetails()
			}
			return take(answer)
		})
	})
}

func (p *settingsPage) fail(l *runnerLink, err error) {
	if p.link == l {
		p.problem = reason(err)
	}
}

func (p *settingsPage) confirm(question string, yes func() tea.Cmd) tea.Cmd {
	p.panel = &confirmation{question: question, yes: yes}
	return nil
}

func (p *settingsPage) ask(title, value, placeholder string, allowsEmpty bool, enter func(text string) tea.Cmd) tea.Cmd {
	t := &textPrompt{title: title, input: newInput(placeholder), allowsEmpty: allowsEmpty, enter: enter}
	t.input.SetValue(value)
	t.input.CursorEnd()
	p.panel = t
	return nil
}

func (p *settingsPage) groups(now time.Time) []settingGroup {
	l := p.link
	out := []settingGroup{{rows: []settingRow{p.statusRow()}}}
	if l.client != nil {
		out = append(out, settingGroup{"Agents", p.agentRows(now)})
		if d := l.details; d != nil {
			out = append(out, settingGroup{"Paired Devices", p.deviceRows(d, now)})
			if d.alerts != nil {
				out = append(out, settingGroup{"Notifications", p.alertRows(d)})
			}
			out = append(out, settingGroup{"Network", p.networkRows(d)})
			out = append(out, settingGroup{"Sessions", p.sessionRows(d)})
			out = append(out, settingGroup{"Attachments", p.attachmentRows(d)})
			if l.isLocal {
				out = append(out, settingGroup{"Runners " + l.name + " Can Use", p.drivenRows(d)})
			}
		}
	}
	if !l.isLocal {
		out = append(out, settingGroup{"Pairing", []settingRow{p.forgetRow()}})
	}
	return out
}

func (p *settingsPage) rows(now time.Time) []settingRow {
	var out []settingRow
	for _, g := range p.groups(now) {
		out = append(out, g.rows...)
	}
	return out
}

func (p *settingsPage) at(rows []settingRow) int {
	if i := slices.IndexFunc(rows, func(r settingRow) bool { return r.id == p.cursor }); i >= 0 {
		p.index = i
	}
	p.index = min(p.index, len(rows)-1)
	return p.index
}

func (p *settingsPage) move(by int) {
	rows := p.rows(time.Now())
	p.cursor = rows[min(max(p.at(rows)+by, 0), len(rows)-1)].id
	p.scrolled.reveals = true
}

func (p *settingsPage) key(msg tea.KeyPressMsg) tea.Cmd {
	if p.panel != nil {
		open := p.panel
		done, cmd := open.key(msg)
		if done && p.panel == open {
			cmd = tea.Batch(cmd, p.dismiss())
		}
		return cmd
	}
	p.problem, p.app.dashboard.notice = "", ""
	switch msg.String() {
	case "esc", "q", "s":
		return p.app.closeSettings()
	case "tab", "right", "l":
		return p.step(1)
	case "shift+tab", "left", "h":
		return p.step(-1)
	case "up", "k", "ctrl+p":
		p.move(-1)
	case "down", "j", "ctrl+n":
		p.move(1)
	case "pgup":
		p.move(-10)
	case "pgdown":
		p.move(10)
	case "home", "g":
		p.move(-1 << 30)
	case "end", "G":
		p.move(1 << 30)
	case "c":
		return p.addRunner()
	case "?":
		p.app.help = true
	case "enter":
		rows := p.rows(time.Now())
		if r := rows[p.at(rows)]; r.do != nil {
			return r.do()
		}
	}
	return nil
}

func (p *settingsPage) addRunner() tea.Cmd {
	p.panel = newCodePrompt()
	return nil
}

func (p *settingsPage) paste(text string) tea.Cmd {
	if p.panel == nil {
		return nil
	}
	return p.panel.paste(text)
}

func (p *settingsPage) hints() string {
	if p.panel != nil {
		return p.panel.hints()
	}
	hints := "↑↓ choose · Tab next runner · Esc back · ? help"
	rows := p.rows(time.Now())
	if r := rows[p.at(rows)]; r.do != nil {
		hints = "⏎ " + strings.ToLower(strings.TrimSuffix(r.does, "…")) + " · " + hints
	}
	return hints
}

// heard passes on what a runner sends about something open here.
func (p *settingsPage) heard(l *runnerLink, news []runnerNews) tea.Cmd {
	if p.link != l {
		return nil
	}
	var cmd tea.Cmd
	for _, n := range news {
		switch n.method {
		case "settings/changed", "pairing/completed":
			cmd = p.reload()
		}
		if listener, ok := p.panel.(interface{ heard(n runnerNews) }); ok {
			listener.heard(n)
		}
	}
	return cmd
}

func (p *settingsPage) disconnected(l *runnerLink) {
	if p.link != l {
		return
	}
	// Whatever is open was asked on the connection that's gone.
	if p.panel != nil {
		p.dismiss()
		p.problem = "The connection to " + l.name + " closed."
	}
}

func (p *settingsPage) draw(width, height int, now time.Time) block {
	column := min(width, widestList+boxWidth)
	margin := (width - column) / 2
	inside := column - boxWidth

	head := p.runnerBar(inside)
	head.add("")
	for _, problem := range []string{p.problem, p.app.dashboard.notice} {
		if problem != "" {
			head.add(rowTexts(words(red, problem, inside))...)
			head.add("")
		}
	}
	if p.app.dashboard.isPairing {
		head.add(dim.Render("Pairing…"), "")
	}
	out := head.movedRight(margin + 2)
	room := max(height-len(head.rows), 1)
	var foot block
	switch open := p.panel.(type) {
	case nil:
	case *loginPanel, *pairingPanel:
		out.stack(open.view(inside, max(room-2, 1)).boxed(column, roleAccent).movedRight(margin))
		return out
	default:
		foot = open.view(inside, max(height/2, 6)).boxed(column, roleAccent)
	}
	out.stack(p.list(width, margin, inside, max(room-len(foot.rows), 1), now))
	out.stack(foot.movedRight(margin))
	return out
}

func (p *settingsPage) runnerBar(width int) block {
	var out block
	var bar buttons
	add := func(drawn string, do func() tea.Cmd) {
		if bar.text != "" && ansi.StringWidth(bar.text+drawn)+1 > width {
			out.stack(bar.done())
			bar = buttons{}
		}
		bar.add(drawn, do)
	}
	add(tabFor("‹ Sessions", false), p.app.closeSettings)
	for _, l := range p.app.links {
		mark := "●"
		if l.client == nil {
			mark = "○"
		}
		add(tabFor(mark+" "+cut(l.name, width/2), l == p.link), func() tea.Cmd { return p.show(l) })
	}
	add(tabFor("+ Pair with a runner", false), p.addRunner)
	out.stack(bar.done())
	return out
}

func (p *settingsPage) list(width, margin, inside, height int, now time.Time) block {
	groups := p.groups(now)
	chosen := p.at(p.rows(now))
	var rows []row
	var presses []press
	i := 0
	for n, g := range groups {
		if n > 0 {
			rows = append(rows, row{})
		}
		header := len(rows)
		if g.name != "" {
			rows = append(rows, textRow("  "+dim.Bold(true).Render(g.name)))
		}
		for j, r := range g.rows {
			from := len(rows)
			right := dim.Render(cut(r.value, inside/2))
			if r.do != nil {
				action := buttonFor(r.does, i == chosen)
				w := ansi.StringWidth(action)
				presses = append(presses, press{x: inside - rowPadding - w, y: from, width: w, height: 1, do: func() tea.Cmd {
					if p.panel != nil {
						return nil
					}
					p.cursor, p.problem = r.id, ""
					return r.do()
				}})
				if r.value != "" {
					right += "  "
				}
				right += action
			}
			rows = append(rows, listRow(r.title, right, inside, i == chosen))
			for _, each := range []struct {
				text string
				in   []row
			}{{r.about, words(dim, r.about, inside-2*rowPadding-2)}, {r.failure, words(red, r.failure, inside-2*rowPadding-2)}} {
				if each.text != "" {
					rows = append(rows, prefixed(each.in, "    ", "    ")...)
				}
			}
			if i == chosen && p.scrolled.reveals {
				if j == 0 {
					from = header
				}
				p.scrolled.reveal(from, len(rows))
			}
			i++
		}
	}
	out := p.scrolled.scrolling("settings", prefixed(rows, strings.Repeat(" ", margin+2), strings.Repeat(" ", margin+2)), width, height)
	for _, each := range presses {
		if each.y -= p.scrolled.top; each.y >= 0 && each.y < height {
			each.x += margin + 2
			out.presses = append(out.presses, each)
		}
	}
	return out
}
