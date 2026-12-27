package tui

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

const codeUnknownMethod = -32601

// runnerDetails is what a runner's settings show beyond what every client keeps of it.
type runnerDetails struct {
	about    runnerAbout
	settings runnerSettings
	devices  []device
	kept     keptFiles
	// alerts are nil for a runner older than they are.
	alerts  *alertChoices
	pushKey string
	driven  []drivenRunner
}

type runnerAbout struct {
	Version cleanText `json:"version"`
	Build   cleanText `json:"build"`
	OS      cleanText `json:"os"`
}

type runnerSettings struct {
	AllowRunners           bool        `json:"allowRunners"`
	BuildExpiryWarnings    *bool       `json:"buildExpiryWarnings"`
	CloseIdleSessionsAfter int         `json:"closeIdleSessionsAfter"`
	ListenAddresses        []cleanText `json:"listenAddresses"`
	ListenPort             int         `json:"listenPort"`
}

func (s runnerSettings) addresses() []string {
	out := make([]string, len(s.ListenAddresses))
	for i, a := range s.ListenAddresses {
		out[i] = a.line()
	}
	return out
}

type keptFiles struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

type alertChoices struct {
	NeedsYou bool `json:"needsYou"`
	Finished bool `json:"finished"`
}

type settingsAnswer struct {
	Settings runnerSettings `json:"settings"`
}

type alertsAnswer struct {
	Notifications alertChoices `json:"notifications"`
	Push          struct {
		KeyID *cleanText `json:"keyId"`
	} `json:"push"`
}

// loadDetails asks a runner for everything its settings show.
func (l *runnerLink) loadDetails() tea.Cmd {
	c := l.client
	if c == nil {
		return nil
	}
	isLocal := l.isLocal
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		d, err := askForDetails(ctx, c, isLocal)
		return then(func() tea.Cmd {
			if l.client != c {
				return nil
			}
			if l.detailsErr = err; err == nil {
				l.details = d
			}
			return nil
		})
	}
}

func askForDetails(ctx context.Context, c *client.Client, isLocal bool) (*runnerDetails, error) {
	d := &runnerDetails{}
	var status struct {
		Runner runnerAbout `json:"runner"`
	}
	var settings settingsAnswer
	var devices struct {
		Devices []device `json:"devices"`
	}
	var alerts alertsAnswer
	var driven struct {
		Runners []drivenRunner `json:"runners"`
	}
	for _, each := range []struct {
		method string
		answer any
	}{{"runner/status", &status}, {"settings/get", &settings}, {"devices/list", &devices}, {"attachments/usage", &d.kept}} {
		if err := c.Call(ctx, each.method, nil, each.answer); err != nil {
			return nil, err
		}
	}
	d.about, d.settings, d.devices = status.Runner, settings.Settings, devices.Devices
	switch err := c.Call(ctx, "notifications/get", nil, &alerts); {
	case err == nil:
		d.takeAlerts(alerts)
	case !isCode(err, codeUnknownMethod):
		return nil, err
	}
	if isLocal {
		if err := c.Call(ctx, "runners/list", nil, &driven); err != nil && !isCode(err, codeUnknownMethod) {
			return nil, err
		}
		d.driven = driven.Runners
	}
	return d, nil
}

func (d *runnerDetails) takeAlerts(answer alertsAnswer) {
	d.alerts, d.pushKey = &answer.Notifications, ""
	if answer.Push.KeyID != nil {
		d.pushKey = answer.Push.KeyID.line()
	}
}

func (d *runnerDetails) version() string {
	text := "Trestle " + d.about.Version.line()
	if build := d.about.Build.line(); build != "" && build != d.about.Version.line() {
		text += " (" + build + ")"
	}
	return text + " · " + d.about.OS.line()
}

func (p *settingsPage) statusRow() settingRow {
	l := p.link
	r := settingRow{id: "status"}
	if l.client == nil {
		switch notices := l.connectionNotices(l.id()); {
		case len(notices) == 0:
			r.title = "Connecting to " + l.name + "…"
		default:
			n := notices[0]
			r.title, r.about, r.does, r.do = n.title, n.detail, n.does, n.do
		}
		return r
	}
	r.title, r.does, r.do = "Connected", "Restart…", p.askToRestart
	if l.isLocal {
		r.title = "Connected, on this computer"
	}
	switch {
	case l.details != nil:
		r.value = l.details.version()
	case l.detailsErr != nil:
		r.failure = "Its settings didn’t load: " + reason(l.detailsErr)
	default:
		r.value = "Loading…"
	}
	if n := l.working(); n > 0 {
		r.about = counted(n, "session is", "sessions are") + " working."
	}
	if l.restarting {
		r.does, r.do = "", nil
		r.about = "Restarting. It waits up to 10 minutes for sessions to finish what they’re doing, and starts nothing new until it’s back."
	}
	return r
}

// working is how many sessions a restart would wait for.
func (l *runnerLink) working() int {
	n := 0
	for _, s := range l.sessions {
		if s.State == "running" || s.State == "waitingOnPerson" {
			n++
		}
	}
	return n
}

func (p *settingsPage) askToRestart() tea.Cmd {
	l := p.link
	question := "Restart " + l.name + "’s runner? No session is working there."
	if n := l.working(); n > 0 {
		question = "Restart " + l.name + "’s runner? " + counted(n, "session is", "sessions are") + " working there. It waits up to 10 minutes " +
			"for them to finish, then stops them, and starts nothing new until it’s back."
	}
	return p.confirm(question, func() tea.Cmd {
		return askRunner(p, "runner/restart", nil, func(struct{}) tea.Cmd {
			l.restarting = l.client != nil
			return nil
		})
	})
}

func (p *settingsPage) save(changes map[string]any, byPerson bool) tea.Cmd {
	l := p.link
	params := map[string]any{"settings": changes}
	if byPerson {
		params["byPerson"] = true
	}
	return askRunner(p, "settings/update", params, func(answer settingsAnswer) tea.Cmd {
		if l.details != nil {
			l.details.settings = answer.Settings
		}
		return nil
	})
}

func onOrOff(on bool) (value, does string) {
	if on {
		return "On", "Turn off"
	}
	return "Off", "Turn on"
}

func (p *settingsPage) alertRows(d *runnerDetails) []settingRow {
	l := p.link
	row := func(id, title, choice string, on bool) settingRow {
		r := settingRow{id: id, title: title}
		r.value, r.does = onOrOff(on)
		r.do = func() tea.Cmd {
			return askRunner(p, "notifications/update", map[string]any{choice: !on}, func(answer alertsAnswer) tea.Cmd {
				if l.details != nil {
					l.details.takeAlerts(answer)
				}
				return nil
			})
		}
		return r
	}
	rows := []settingRow{
		row("alert/needsYou", "When a session needs you", "needsYou", d.alerts.NeedsYou),
		row("alert/finished", "When a session finishes", "finished", d.alerts.Finished),
	}
	rows[1].about = "Here, and in the Trestle app on this computer."
	key := settingRow{id: "pushKey", title: "Apple push key, for iPhone and iPad", value: d.pushKey}
	if d.pushKey == "" {
		key.value, key.about = "None", "Choose one in the Trestle app on a Mac, iPhone, or iPad."
	}
	rows = append(rows, key)
	if warns := d.settings.BuildExpiryWarnings; warns != nil {
		r := settingRow{id: "buildExpiry", title: "Warn before TestFlight builds expire", about: "With several runners, one sending these is enough."}
		r.value, r.does = onOrOff(*warns)
		r.do = func() tea.Cmd { return p.save(map[string]any{"buildExpiryWarnings": !*warns}, false) }
		rows = append(rows, r)
	}
	return rows
}

func (p *settingsPage) sessionRows(d *runnerDetails) []settingRow {
	l := p.link
	runners := settingRow{id: "allowRunners", title: "Let other runners drive its sessions"}
	runners.value, runners.does = onOrOff(d.settings.AllowRunners)
	runners.do = func() tea.Cmd {
		if d.settings.AllowRunners {
			return p.save(map[string]any{"allowRunners": false}, false)
		}
		return p.confirm("Let other runners drive "+l.name+"? A runner you pair this way can start and prompt sessions there for any program running as "+
			"you on its computer, such as an agent’s session. It can’t answer permission requests.",
			func() tea.Cmd { return p.save(map[string]any{"allowRunners": true}, true) })
	}
	minutes := strconv.Itoa(max(d.settings.CloseIdleSessionsAfter/60, 1))
	idle := settingRow{id: "idle", title: "Close idle sessions after", value: minutes + " min", does: "Change…", do: func() tea.Cmd {
		return p.ask("Close a session nobody has open once it’s been idle for how many minutes? From 1 to 1440.", minutes, "10", false, func(text string) tea.Cmd {
			n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(text, "min")))
			if err != nil || n < 1 || n > 1440 {
				p.problem = "The minutes have to be a number from 1 to 1440."
				return nil
			}
			return p.save(map[string]any{"closeIdleSessionsAfter": n * 60}, false)
		})
	}}
	return []settingRow{runners, idle}
}

func (p *settingsPage) attachmentRows(d *runnerDetails) []settingRow {
	r := settingRow{id: "files", title: "Saved files", value: "None"}
	if d.kept.Files > 0 {
		r.value = counted(d.kept.Files, "file", "files") + " using " + sizeText(d.kept.Bytes)
		r.does, r.do = "Clear…", p.askToClear
	}
	return []settingRow{r}
}

func (p *settingsPage) askToClear() tea.Cmd {
	l, now := p.link, time.Now()
	const title = "Clear files saved before which day? Such as Dec 1, or 2026-12-01."
	return p.ask(title, now.AddDate(0, -1, 0).Format("January 2, 2006"), "", false, func(text string) tea.Cmd {
		day, ok := readDay(strings.ToLower(strings.Join(strings.Fields(text), " ")), now)
		if !ok {
			p.problem = "“" + clean(text).line() + "” isn’t a day Trestle can read. Try one such as Dec 1, or 2026-12-01."
			return nil
		}
		question := "Delete every file saved on " + l.name + " before " + day.Format("January 2, 2006") + "? Sessions that mention one won’t find it there again."
		return p.confirm(question, func() tea.Cmd {
			return askRunner(p, "attachments/clear", map[string]any{"before": day}, func(left keptFiles) tea.Cmd {
				if l.details != nil {
					l.details.kept = left
				}
				return nil
			})
		})
	})
}

// runnerNews is a notification the settings take.
type runnerNews struct {
	method string
	params json.RawMessage
}
