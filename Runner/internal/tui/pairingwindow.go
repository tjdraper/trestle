package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/appkeys"
	"github.com/tjdraper/trestle/Runner/internal/client"
)

const (
	codeSignInFailed = 1002
	codeRateLimited  = 1003
)

// pairingPanel opens a pairing window on a runner once a person proves they're there, and shows its
// code until a device pairs or it expires (spec §12).
type pairingPanel struct {
	page      *settingsPage
	link      *runnerLink
	client    *client.Client
	forRunner bool
	// takesPassword is on Linux, where there's no dialog of the system's to ask in.
	takesPassword bool
	password      textinput.Model
	busy          bool
	problem       string

	window pairingWindow
	paired string
	closed bool
	// completed came before the runner's answer with the window's ID.
	completed []pairingCompleted
	scrolled  scroller
}

type pairingWindow struct {
	PairingID string    `json:"pairingId"`
	Code      cleanText `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type pairingCompleted struct {
	PairingID string `json:"pairingId"`
	Device    device `json:"device"`
}

func (p *settingsPage) askToPair() tea.Cmd {
	l, env := p.link, p.app.env
	if len(l.details.settings.ListenAddresses) == 0 {
		p.problem = l.name + " isn’t listening on any network address, so no device could reach it. Choose one under Network first."
		return nil
	}
	takesPassword := env.Platform == "Linux"
	if !takesPassword && !env.Keys.SystemAsks() {
		where := "Open it in the Trestle app on a device paired with " + l.name + ", or at this Mac."
		if l.isLocal {
			where = "Open it at this Mac, or in the Trestle app on a device paired with it."
		}
		p.problem = "Opening a pairing window needs Touch ID or your password in a dialog on this Mac’s own screen, which can’t be answered over SSH. " + where
		return nil
	}
	open := func(forRunner bool) func() tea.Cmd {
		return func() tea.Cmd {
			w := &pairingPanel{page: p, link: l, client: l.client, forRunner: forRunner, takesPassword: takesPassword, password: newInput("")}
			w.password.EchoMode = textinput.EchoPassword
			p.panel = w
			return nil
		}
	}
	if !l.details.settings.AllowRunners {
		return open(false)()
	}
	p.panel = newPicker("Pair with "+l.name, "", []pickerRow{
		{title: "A device", detail: "the app, or the trestle command", pick: open(false)},
		{title: "A computer’s runner", detail: "programs there can drive sessions here", pick: open(true)},
	})
	return nil
}

func (w *pairingPanel) open() tea.Cmd {
	password := w.password.Value()
	if w.busy || w.takesPassword && password == "" {
		return nil
	}
	w.password.SetValue("")
	w.busy, w.problem = true, ""
	c, l, keys, forRunner, takesPassword := w.client, w.link, w.page.app.env.Keys, w.forRunner, w.takesPassword
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		presence, err := map[string]string{"kind": "runner"}, error(nil)
		switch {
		case !l.isLocal:
			presence, err = c.Presence(ctx, l.paired.DeviceID, keys.Presence(l.paired, password))
		case takesPassword:
			presence = map[string]string{"kind": "password", "password": password}
		}
		var window pairingWindow
		if err == nil {
			err = c.Call(ctx, "pairing/open", map[string]any{"byPerson": true, "forRunner": forRunner, "presence": presence}, &window)
		}
		return then(func() tea.Cmd { return w.opened(window, err) })
	}
}

func (w *pairingPanel) opened(window pairingWindow, err error) tea.Cmd {
	w.busy = false
	if err != nil {
		w.problem = w.explain(err)
		return nil
	}
	w.window = window
	if w.closed {
		// Nobody sees the code.
		return w.close()
	}
	for _, c := range w.completed {
		w.took(c)
	}
	return nil
}

func (w *pairingPanel) explain(err error) string {
	switch {
	case errors.Is(err, appkeys.ErrWrongPassword), w.link.isLocal && isCode(err, codeSignInFailed):
		return "That isn’t your account password."
	case errors.Is(err, appkeys.ErrNotConfirmed), isCode(err, codeNeedsPerson):
		return "Nobody answered the dialog on this computer’s screen."
	case isCode(err, codeSignInFailed):
		return w.link.name + " didn’t accept the proof that you’re here. Try again, or pair this computer with it again."
	case isCode(err, codeRateLimited):
		return "Too many failed attempts. Try again in 15 minutes."
	}
	return "The pairing window didn’t open: " + reason(err)
}

func (w *pairingPanel) isOpen() bool {
	return w.window.PairingID != "" && w.paired == "" && time.Now().Before(w.window.ExpiresAt)
}

func (w *pairingPanel) heard(n runnerNews) {
	var c pairingCompleted
	if n.method != "pairing/completed" || json.Unmarshal(n.params, &c) != nil {
		return
	}
	if w.window.PairingID == "" {
		w.completed = append(w.completed, c)
		return
	}
	w.took(c)
}

func (w *pairingPanel) took(c pairingCompleted) {
	if c.PairingID == w.window.PairingID {
		w.paired = c.Device.Name.line()
		w.window.Code = ""
	}
}

// close ends the window at once, so its code stops working as soon as a person is done with it.
func (w *pairingPanel) close() tea.Cmd {
	w.closed = true
	w.password.SetValue("")
	if !w.isOpen() {
		return nil
	}
	id := w.window.PairingID
	w.window = pairingWindow{}
	return call(w.client, "pairing/close", map[string]any{"pairingId": id}, func(struct{}, error) tea.Msg { return nil })
}

// closeWithin is how long locking or quitting waits for a pairing window to close.
const closeWithin = time.Second

// closeNow is close for when the connection is about to go.
func (w *pairingPanel) closeNow() {
	w.closed = true
	w.password.SetValue("")
	if w.isOpen() {
		ctx, cancel := context.WithTimeout(context.Background(), closeWithin)
		defer cancel()
		_ = w.client.Call(ctx, "pairing/close", map[string]any{"pairingId": w.window.PairingID}, nil)
	}
	w.window = pairingWindow{}
}

// closePairingWindow closes a window left open, before the connection to its runner goes.
func (a *app) closePairingWindow() {
	if a.settings == nil {
		return
	}
	if w, ok := a.settings.panel.(*pairingPanel); ok {
		w.closeNow()
	}
}

func (w *pairingPanel) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	name := msg.String()
	switch {
	case name == "esc":
		return true, nil
	case w.paired != "":
		return name == "enter", nil
	case w.window.PairingID != "":
		switch name {
		case "y", "ctrl+y":
			return false, w.copy()
		case "up", "k":
			w.scrolled.top--
		case "down", "j":
			w.scrolled.top++
		}
		return false, nil
	case name == "enter":
		return false, w.open()
	}
	return false, w.edit(msg)
}

func (w *pairingPanel) copy() tea.Cmd {
	if !w.isOpen() {
		return nil
	}
	return w.page.app.copy(string(w.window.Code))
}

func (w *pairingPanel) edit(msg tea.Msg) tea.Cmd {
	if !w.takesPassword || w.busy || w.window.PairingID != "" {
		return nil
	}
	var cmd tea.Cmd
	w.password, cmd = w.password.Update(msg)
	return cmd
}

func (w *pairingPanel) paste(text string) tea.Cmd { return w.edit(tea.PasteMsg{Content: text}) }

func (w *pairingPanel) hints() string {
	switch {
	case w.paired != "":
		return "⏎ done"
	case w.isOpen():
		return "y copy the code · Esc close the window"
	case w.window.PairingID != "" || w.busy:
		return "Esc back"
	}
	return "⏎ open a pairing window · Esc back"
}

func (w *pairingPanel) view(width, height int) block {
	what := "a Device"
	if w.forRunner {
		what = "a Computer’s Runner"
	}
	out := blockOf(bold.Render(cut("Pair "+what+" with "+w.link.name, width)), "")
	height -= len(out.rows)
	switch {
	case w.paired != "":
		out.add(green.Render("✓ " + cut(w.paired+" paired with "+w.link.name+".", width-2)))
	case w.window.PairingID == "":
		out.add(w.asking(width)...)
	case !w.isOpen():
		out.add("The pairing window expired. Open another to get a new code.")
	default:
		out.stack(w.scrolled.fitting("pairing", w.code(width-barWidth, height), width, height))
	}
	return out
}

func (w *pairingPanel) asking(width int) []string {
	text := "A paired device can run commands on " + w.link.name + " through its sessions, as SSH can."
	if w.forRunner {
		text = "Every program on that runner’s computer, such as its sessions’ agents, can then start and prompt sessions on " + w.link.name + "."
	}
	rows := append(rowTexts(words(plain, text, width)), "")
	switch {
	case w.busy && w.takesPassword:
		rows = append(rows, "Checking…")
	case w.busy:
		rows = append(rows, "Answer the dialog on this computer’s screen…")
	case w.takesPassword:
		w.password.SetWidth(max(width-20, 10))
		rows = append(rows, "Account password  "+w.password.View())
	default:
		rows = append(rows, rowTexts(words(plain, "Press Enter, then use Touch ID or your password in the dialog on this computer’s screen.", width))...)
	}
	if w.problem != "" {
		rows = append(rows, "")
		rows = append(rows, rowTexts(words(red, w.problem, width))...)
	}
	return rows
}

func (w *pairingPanel) code(width, height int) []row {
	how := "On the other device, scan this code or paste the text below."
	if w.forRunner {
		how = "On the other computer, run trestle pair --as-runner with the text below, or paste it in its own runner’s settings."
	}
	left := max(time.Until(w.window.ExpiresAt).Round(time.Second), 0)
	head := append(words(plain, how, width), row{})
	text := append(flow([]span{{text: string(w.window.Code), style: plain}}, width, anywhere), row{},
		textRow(dim.Render(fmt.Sprintf("Expires in %d:%02d", int(left.Minutes()), int(left.Seconds())%60))))
	if w.forRunner {
		return append(head, text...)
	}
	drawn, wide := qrCode(string(w.window.Code))
	switch need := len(head) + len(drawn) + 1 + len(text); {
	case drawn == nil:
	case wide > width || need > height:
		text = append(text, row{})
		text = append(text, words(dim, fmt.Sprintf("A QR code shows here too in a terminal at least %d wide and %d tall.",
			max(w.page.app.width, w.page.app.width+wide-width), max(w.page.app.height, w.page.app.height+need-height)), width)...)
	default:
		head = append(head, prefixed(drawn, strings.Repeat(" ", (width-wide)/2), strings.Repeat(" ", (width-wide)/2))...)
		head = append(head, row{})
	}
	return append(head, text...)
}
