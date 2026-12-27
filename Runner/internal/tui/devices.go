package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
)

// device is one paired with a runner (spec §12).
type device struct {
	DeviceID   string     `json:"deviceId"`
	Name       cleanText  `json:"name"`
	Kind       string     `json:"kind"`
	Platform   cleanText  `json:"platform"`
	LastSeenAt *time.Time `json:"lastSeenAt"`
	Current    bool       `json:"current"`
	App        *struct {
		Version   cleanText  `json:"version"`
		Build     cleanText  `json:"build"`
		ExpiresAt *time.Time `json:"expiresAt"`
	} `json:"app"`
}

func (d device) summary(now time.Time) string {
	kind, ok := map[string]string{"app": "App", "cli": "Command line", "runner": "Runner"}[d.Kind]
	if !ok {
		kind = clean(d.Kind).line()
	}
	if platform := d.Platform.line(); platform != "" {
		kind += " on " + platform
	}
	facts := []string{kind}
	if d.LastSeenAt != nil {
		facts = append(facts, "last seen "+seen(d.LastSeenAt.Local(), now))
	}
	if d.App != nil && d.App.ExpiresAt != nil {
		build, on := "Trestle "+d.App.Version.line()+" ("+d.App.Build.line()+")", d.App.ExpiresAt.Local()
		if on.After(now) {
			facts = append(facts, build+" expires "+on.Format("January 2, 2006"))
		} else {
			facts = append(facts, build+" has expired")
		}
	}
	return strings.Join(facts, " · ")
}

func seen(t, now time.Time) string {
	switch name := dayName(t, now); name {
	case "Today", "Yesterday":
		return strings.ToLower(name) + " at " + t.Format("15:04")
	default:
		return name
	}
}

func (p *settingsPage) deviceRows(d *runnerDetails, now time.Time) []settingRow {
	l := p.link
	var rows []settingRow
	for _, each := range d.devices {
		name := each.Name.line()
		question := "Revoke " + name + "? It’s disconnected at once, and can’t use " + l.name + " again until it pairs again."
		if each.Current {
			name += " (this device)"
			question = "Revoke this device? It’s the Trestle app’s pairing on this computer too, so neither the app nor this can use " + l.name +
				" until one of them pairs with it again."
		}
		rows = append(rows, settingRow{id: "device/" + each.DeviceID, title: name, about: each.summary(now), does: "Revoke…", do: func() tea.Cmd {
			return p.confirm(question, func() tea.Cmd {
				return askRunner(p, "devices/revoke", map[string]any{"deviceId": each.DeviceID}, func(struct{}) tea.Cmd { return l.loadDetails() })
			})
		}})
	}
	pair := settingRow{id: "pair", title: "Pair a device", does: "Pair…", do: p.askToPair}
	if d.settings.AllowRunners {
		pair.title = "Pair a device, or a computer’s runner"
	}
	if len(rows) == 0 {
		pair.about = "No devices have paired with this runner."
	}
	return append(rows, pair)
}

func (p *settingsPage) forgetRow() settingRow {
	l := p.link
	return settingRow{id: "forget", title: "Stop using " + l.name + " here, and in the Trestle app", does: "Forget…", do: func() tea.Cmd {
		return p.confirm("Forget "+l.name+"? The Trestle app on this computer and this stop using it, their open tabs for it close, and their access there is "+
			"revoked. Its sessions stay. Using it again means pairing again.", func() tea.Cmd { return p.app.forget(l) })
	}}
}

// revokeWithin is how long forgetting a runner waits to tell it.
const revokeWithin = 5 * time.Second

func (a *app) forget(l *runnerLink) tea.Cmd {
	c, keys, r := l.client, a.env.Keys, l.paired
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		told := false
		if c != nil {
			revoking, cancel := context.WithTimeout(ctx, revokeWithin)
			told = c.Call(revoking, "devices/revoke", map[string]string{"deviceId": r.DeviceID}, nil) == nil
			cancel()
		}
		err := keys.Forget(ctx, r)
		return then(func() tea.Cmd { a.forgot(l, told, err); return nil })
	}
}

func (a *app) forgot(l *runnerLink, told bool, err error) {
	if err != nil {
		a.dashboard.notice = "Couldn’t forget " + l.name + ": " + errorText(err)
		return
	}
	defer l.stop()
	a.setLinks(slices.DeleteFunc(slices.Clone(a.links), func(each *runnerLink) bool { return each == l }))
	var refused pairedrunners.Refused
	if !told && !errors.As(l.err, &refused) {
		a.dashboard.notice = "Forgot " + l.name + ", which couldn’t be told. It lists this device until you revoke it there."
	}
}
