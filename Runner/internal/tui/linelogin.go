package tui

import (
	"encoding/json"
	"net/url"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// loginPanel is a line's login command running on its runner, as the person following it sees it
// (spec §6).
type loginPanel struct {
	page       *settingsPage
	client     *client.Client
	line, name string
	id         string
	steps      []loginStep
	expects    bool
	sent       bool
	// outcome is succeeded, failed, or cancelled, once it's over.
	outcome, problem string
	input            textinput.Model
	closed           bool
	scrolled         scroller
	// early came before the runner answered with the login's ID.
	early []runnerNews
}

type loginStep struct{ text, link string }

type loginNews struct {
	LoginID      string    `json:"loginId"`
	Text         cleanText `json:"text"`
	URL          string    `json:"url"`
	ExpectsInput bool      `json:"expectsInput"`
	Outcome      string    `json:"outcome"`
	Error        *problem  `json:"error"`
}

func (p *settingsPage) logIn(ln line) tea.Cmd {
	c, name := p.link.client, ln.Name.line()
	l := &loginPanel{page: p, client: c, line: name, name: p.link.name, input: newInput("")}
	cmd := p.dismiss()
	p.panel = l
	return tea.Batch(cmd, call(c, "line/login/start", map[string]any{"lineId": ln.LineID}, func(answer struct {
		LoginID string `json:"loginId"`
	}, err error,
	) tea.Msg {
		return then(func() tea.Cmd { return l.started(answer.LoginID, err) })
	}))
}

func (l *loginPanel) started(id string, err error) tea.Cmd {
	if err != nil {
		l.outcome, l.problem = "failed", reason(err)
		return nil
	}
	l.id = id
	if l.closed {
		return l.cancel()
	}
	for _, n := range l.early {
		l.heard(n)
	}
	l.early = nil
	return nil
}

func (l *loginPanel) heard(n runnerNews) {
	if n.method != "line/login/prompt" && n.method != "line/login/finished" {
		return
	}
	if l.id == "" {
		l.early = append(l.early, n)
		return
	}
	var said loginNews
	if json.Unmarshal(n.params, &said) != nil || said.LoginID != l.id {
		return
	}
	if n.method == "line/login/finished" {
		l.outcome, l.expects = said.Outcome, false
		if said.Error != nil {
			l.problem = said.Error.Message.line()
		}
		return
	}
	step := loginStep{text: string(said.Text), link: loginLink(said.URL)}
	if step.link != "" {
		// It has a row of its own.
		step.text = strings.TrimSpace(strings.ReplaceAll(step.text, step.link, ""))
	}
	l.steps = append(l.steps, step)
	l.expects, l.sent, l.problem = said.ExpectsInput, false, ""
	l.scrolled.top = 1 << 30
}

// loginLink is a page to open, or empty for anything else, since the address came from the runner.
func loginLink(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" || string(clean(address)) != address || strings.ContainsAny(address, " \n\t") {
		return ""
	}
	return address
}

func (l *loginPanel) link() string {
	for i := len(l.steps) - 1; i >= 0; i-- {
		if l.steps[i].link != "" {
			return l.steps[i].link
		}
	}
	return ""
}

func (l *loginPanel) cancel() tea.Cmd {
	return call(l.client, "line/login/cancel", map[string]any{"loginId": l.id}, func(struct{}, error) tea.Msg { return nil })
}

func (l *loginPanel) close() tea.Cmd {
	l.closed = true
	l.input.SetValue("")
	if l.outcome != "" || l.id == "" {
		return nil
	}
	return l.cancel()
}

func (l *loginPanel) canOpen() bool {
	return l.outcome == "" && l.link() != "" && l.page.app.env.Open != nil
}

func (l *loginPanel) open() tea.Cmd {
	a, link := l.page.app, l.link()
	return func() tea.Msg {
		err := a.env.Open(a.ctx, link)
		return then(func() tea.Cmd {
			if err != nil {
				l.problem = "The page didn’t open here. Copy its address instead."
			}
			return nil
		})
	}
}

func (l *loginPanel) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return true, nil
	case "ctrl+y":
		return false, l.page.app.copy(l.link())
	case "pgup":
		l.scrolled.top -= 5
		return false, nil
	case "pgdown":
		l.scrolled.top += 5
		return false, nil
	case "enter":
		switch {
		case l.outcome != "":
			return true, nil
		case l.expects && strings.TrimSpace(l.input.Value()) != "":
			return false, l.send()
		case l.canOpen():
			return false, l.open()
		}
		return false, nil
	}
	return false, l.edit(msg)
}

func (l *loginPanel) edit(msg tea.Msg) tea.Cmd {
	if !l.expects {
		return nil
	}
	var cmd tea.Cmd
	l.input, cmd = l.input.Update(msg)
	return cmd
}

func (l *loginPanel) paste(text string) tea.Cmd {
	return l.edit(tea.PasteMsg{Content: strings.TrimSpace(text)})
}

func (l *loginPanel) send() tea.Cmd {
	text := strings.TrimSpace(l.input.Value())
	l.input.SetValue("")
	l.sent, l.problem = true, ""
	return call(l.client, "line/login/input", map[string]any{"loginId": l.id, "text": text}, func(_ struct{}, err error) tea.Msg {
		return then(func() tea.Cmd {
			if err != nil && l.outcome == "" {
				l.sent, l.problem = false, reason(err)
			}
			return nil
		})
	})
}

func (l *loginPanel) hints() string {
	if l.outcome != "" {
		return "⏎ done"
	}
	var hints []string
	switch {
	case l.expects && l.input.Value() != "":
		hints = append(hints, "⏎ send")
	case l.canOpen():
		hints = append(hints, "⏎ open the page")
	}
	if l.link() != "" {
		hints = append(hints, "^Y copy the address")
	}
	return strings.Join(append(hints, "Esc cancel the login"), " · ")
}

func (l *loginPanel) view(width, height int) block {
	inside := width - barWidth
	var rows []row
	add := func(more ...row) {
		if len(rows) > 0 {
			rows = append(rows, row{})
		}
		rows = append(rows, more...)
	}
	if len(l.steps) == 0 && l.outcome == "" {
		add(textRow(dim.Render("Starting the login…")))
	}
	for _, s := range l.steps {
		if s.text != "" {
			add(words(plain, s.text, inside)...)
		}
		if s.link != "" {
			add(flow([]span{{text: s.link, style: accent.Hyperlink(s.link)}}, inside, anywhere)...)
		}
	}
	switch l.outcome {
	case "succeeded":
		add(textRow(green.Render("✓ Logged in.")))
	case "failed":
		if l.problem == "" {
			l.problem = "The login failed."
		}
	case "cancelled":
		add(textRow(dim.Render("The login was cancelled.")))
	}
	if l.problem != "" {
		add(words(red, l.problem, inside)...)
	}

	out := blockOf(bold.Render(cut("Log In to "+l.line+" on "+l.name, width)), "")
	var foot block
	switch {
	case l.sent && l.outcome == "":
		foot = blockOf("", dim.Render("Sent. Waiting for "+l.line+"…"))
	case l.expects:
		l.input.SetWidth(max(inside-8, 10))
		foot = blockOf("", bold.Render("Answer")+"  "+l.input.View())
	}
	if l.link() != "" && l.outcome == "" {
		var bar buttons
		if l.canOpen() {
			bar.add(button("Open the page"), l.open)
		}
		bar.add(button("Copy the address"), func() tea.Cmd { return l.page.app.copy(l.link()) })
		foot.add("")
		foot.stack(bar.done())
	}
	out.stack(l.scrolled.fitting("login", rows, width, height-len(out.rows)-len(foot.rows)))
	out.stack(foot)
	return out
}
