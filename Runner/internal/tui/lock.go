package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/appkeys"
	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
)

// lockAfter is how long it stays open with nobody using it, since an agent running as the person
// can type into a terminal they left open (§8 of the plan).
const lockAfter = 15 * time.Minute

// lockScreen asks for proof that a person is there. Nothing connects or shows behind it.
type lockScreen struct {
	keys     appkeys.Keys
	password textinput.Model
	busy     bool
	asking   bool
	problem  string
	// locked is closed once the keys are, or nil for keys that never were unlocked.
	locked <-chan struct{}
}

// unlocked is what came of trying to unlock, with the runners the app paired with.
type unlocked struct {
	lock    *lockScreen
	runners []pairedrunners.Runner
	// keysErr is why the pairings couldn't be read, which leaves this computer's own runner.
	keysErr error
	err     error
}

func newLockScreen(keys appkeys.Keys) *lockScreen {
	l := &lockScreen{keys: keys, password: newInput("")}
	l.password.EchoMode = textinput.EchoPassword
	l.password.Focus()
	return l
}

func (l *lockScreen) input(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "ctrl+q":
			return tea.Quit
		case "ctrl+c":
			l.password.SetValue("")
			return nil
		case "ctrl+z":
			return tea.Suspend
		case "enter":
			return l.try()
		}
	}
	if l.busy {
		return nil
	}
	var cmd tea.Cmd
	l.password, cmd = l.password.Update(msg)
	return cmd
}

func (l *lockScreen) try() tea.Cmd {
	password := l.password.Value()
	if l.busy || password == "" && !l.keys.SystemAsks() {
		return nil
	}
	l.busy, l.asking, l.problem = true, password == "", ""
	l.password.SetValue("")
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		if l.locked != nil {
			<-l.locked
		}
		if err := l.keys.Unlock(ctx, password); err != nil {
			return unlocked{lock: l, err: err}
		}
		runners, err := l.keys.Runners(ctx)
		return unlocked{lock: l, runners: runners, keysErr: err}
	}
}

func (l *lockScreen) view(width, height int) string {
	ask := "Type your account password to open it."
	if l.keys.SystemAsks() {
		ask = "Press Enter for Touch ID, or type your account password."
	}
	l.password.SetWidth(max(min(width-6, 50)-12, 10))
	inside := min(width-6, 60)
	rows := append([]string{bold.Render("Trestle is locked"), ""}, rowTexts(words(dim, ask, inside))...)
	rows = append(rows, "")
	switch {
	case l.asking && l.busy:
		rows = append(rows, "Answer the dialog on this computer’s screen…")
	case l.busy:
		rows = append(rows, "Checking…")
	default:
		rows = append(rows, "Password  "+l.password.View())
	}
	if l.problem != "" {
		rows = append(rows, "")
		rows = append(rows, rowTexts(words(red, l.problem, inside))...)
	}
	rows = append(rows, "", drawHints("⏎ open · ^Q quit"))
	column := min(width, 66)
	text := blockOf(rows...).boxed(column, roleAccent).movedRight((width - column) / 2).rows
	return strings.Repeat("\n", max((height-len(text))/3, 0)) + strings.Join(text, "\n")
}

// lockNow hides everything and closes every connection. What's typed in the prompt boxes stays.
func (a *app) lockNow() {
	a.closePairingWindow()
	if a.settings != nil {
		a.settings.dismiss()
	}
	a.lock = newLockScreen(a.env.Keys)
	a.deselect()
	a.panes, a.presses, a.pointer, a.said = nil, nil, pointer{}, ""
	// The app's helper can be waiting on a person, and nothing here can wait with it.
	locked := make(chan struct{})
	a.lock.locked = locked
	go func() {
		a.env.Keys.Lock()
		close(locked)
	}()
	for _, l := range a.links {
		l.stop()
		l.restarting = false
	}
	for _, s := range a.open {
		s.disconnected()
	}
	a.dropForms(func(lineForm) bool { return true })
}

func (a *app) unlock(msg unlocked) {
	if msg.lock != a.lock {
		return
	}
	a.lock.busy = false
	if msg.err != nil {
		switch {
		case errors.Is(msg.err, appkeys.ErrWrongPassword):
			a.lock.problem = "That isn’t your account password."
		case errors.Is(msg.err, appkeys.ErrNotConfirmed):
			a.lock.problem = "Nobody answered the dialog. Try again, or type your password."
		default:
			a.lock.problem = "Couldn’t unlock it: " + errorText(msg.err)
		}
		return
	}
	a.lock, a.usedAt = nil, time.Now()
	if msg.keysErr != nil {
		a.dashboard.notice = "Only this computer’s runner is here: " + errorText(msg.keysErr)
	} else {
		a.takeRunners(msg.runners)
		a.bringTabsBack()
	}
	for _, l := range a.links {
		l.start(a.ctx)
	}
}

// takeRunners follows the app's pairings, which can have changed while this was locked.
func (a *app) takeRunners(runners []pairedrunners.Runner) {
	links := a.links[:1:1]
	for _, r := range runners {
		i := slices.IndexFunc(a.links, func(l *runnerLink) bool { return !l.isLocal && l.paired.KeyHash == r.KeyHash })
		// Pairing again gives the same runner a new device ID.
		if i >= 0 && a.links[i].paired.DeviceID == r.DeviceID {
			links = append(links, a.links[i])
			continue
		}
		l := a.env.link(r, a.news)
		links = append(links, l)
		if i >= 0 {
			for _, s := range a.open {
				if s.link == a.links[i] {
					s.link = l
				}
			}
		}
	}
	a.setLinks(links)
}

func (a *app) setLinks(links []*runnerLink) {
	for _, s := range a.open {
		if s.draft != nil && !slices.Contains(links, s.link) {
			s.useRunner(links[0])
		}
	}
	a.open = slices.DeleteFunc(a.open, func(s *session) bool { return !slices.Contains(links, s.link) })
	if a.showing != nil && !slices.Contains(a.open, a.showing) {
		a.showing = nil
	}
	if a.dashboard.runner != nil && !slices.Contains(links, a.dashboard.runner) {
		a.dashboard.narrow(nil, project{})
	}
	a.links, a.dashboard.links = links, links
	if a.settings != nil {
		a.settings.linksChanged()
	}
}

type paired struct {
	runner pairedrunners.Runner
	err    error
}

// pair pairs with the runner a code names, as the app does.
func (a *app) pair(code string) tea.Cmd {
	a.dashboard.isPairing = true
	var known []pairedrunners.Runner
	for _, l := range a.links[1:] {
		known = append(known, l.paired)
	}
	env := a.env
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		r, err := env.pair(ctx, code, known)
		return paired{r, err}
	}
}

func (env Env) pair(ctx context.Context, code string, known []pairedrunners.Runner) (pairedrunners.Runner, error) {
	device, err := env.Keys.NewDevice(ctx)
	if err != nil {
		return pairedrunners.Runner{}, err
	}
	key, presence := device.Points()
	r, c, err := pairedrunners.Pair(ctx, code, pairedrunners.Device{
		Name: env.DeviceName, Kind: "app", Platform: env.Platform, PublicKey: key, PresenceKey: presence,
	}, env.hello())
	if err != nil {
		return pairedrunners.Runner{}, err
	}
	_ = c.Close()
	// Another runner of the same name is replaced, as in the app.
	replaces := slices.DeleteFunc(known, func(old pairedrunners.Runner) bool { return !strings.EqualFold(old.Name, r.Name) })
	return r, device.Keep(ctx, r, replaces)
}

func (a *app) tookPairing(msg paired) tea.Cmd {
	a.dashboard.isPairing = false
	if msg.err != nil {
		a.dashboard.notice = "Couldn’t pair: " + errorText(msg.err)
		return nil
	}
	if a.lock != nil {
		return nil
	}
	l := a.env.link(msg.runner, a.news)
	links := slices.DeleteFunc(slices.Clone(a.links), func(old *runnerLink) bool {
		replaced := !old.isLocal && (old.paired.KeyHash == l.keyHash || strings.EqualFold(old.paired.Name, msg.runner.Name))
		if replaced {
			old.stop()
		}
		return replaced
	})
	a.setLinks(append(links, l))
	l.start(a.ctx)
	if a.settings != nil {
		return a.settings.show(l)
	}
	return nil
}
