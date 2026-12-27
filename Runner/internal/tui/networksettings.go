package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func (p *settingsPage) networkRows(d *runnerDetails) []settingRow {
	addresses := settingRow{
		id: "addresses", title: "Listen addresses", value: strings.Join(d.settings.addresses(), ", "),
		does: "Change…", do: p.askForAddresses,
	}
	if addresses.value == "" {
		addresses.value = "None"
		addresses.about = "Only this runner’s own computer can use it."
	}
	return []settingRow{addresses, {
		id: "port", title: "Port", value: strconv.Itoa(d.settings.ListenPort), does: "Change…", do: p.askForPort,
	}}
}

func (p *settingsPage) askForAddresses() tea.Cmd {
	l := p.link
	before := l.details.settings.addresses()
	const title = "IP addresses to serve paired devices on, separated by commas, such as this computer’s Tailscale address, or all. Empty for none."
	return p.ask(title, strings.Join(before, ", "), "none", true, func(text string) tea.Cmd {
		after := []string{}
		for _, each := range strings.Split(text, ",") {
			if each = strings.TrimSpace(each); each != "" && !strings.EqualFold(each, "none") {
				after = append(after, each)
			}
		}
		save := func() tea.Cmd { return p.save(map[string]any{"listenAddresses": after}, false) }
		var gone []string
		for _, each := range before {
			if !slices.Contains(after, each) && !slices.Contains(after, "all") {
				gone = append(gone, each)
			}
		}
		if len(gone) == 0 {
			return save()
		}
		question := "Stop listening on " + listed(gone) + "? Devices that reach " + l.name + " only there can’t use it until it listens there again."
		if !l.isLocal {
			question += " That can include this computer, and then only " + l.name + " itself can change it back."
		}
		return p.confirm(question, save)
	})
}

func (p *settingsPage) askForPort() tea.Cmd {
	l := p.link
	before := l.details.settings.ListenPort
	return p.ask("The port to serve paired devices on, from 1024 to 65535.", strconv.Itoa(before), "4485", false, func(text string) tea.Cmd {
		port, err := strconv.Atoi(text)
		if err != nil || port < 1024 || port > 65535 {
			p.problem = "The port has to be a number from 1024 to 65535."
			return nil
		}
		save := func() tea.Cmd { return p.save(map[string]any{"listenPort": port}, false) }
		if port == before || len(l.details.settings.ListenAddresses) == 0 {
			return save()
		}
		question := "Change " + l.name + "’s port to " + text + "? Every device paired with it looks for it at " + strconv.Itoa(before) +
			", so each has to pair again."
		if !l.isLocal {
			question += " That includes this computer."
		}
		return p.confirm(question, save)
	})
}
