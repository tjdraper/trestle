package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// drivenRunner is one this computer's runner paired with, for programs here to drive (spec §12).
type drivenRunner struct {
	Name      cleanText   `json:"name"`
	Addresses []cleanText `json:"addresses"`
}

func (p *settingsPage) drivenRows(d *runnerDetails) []settingRow {
	l := p.link
	var rows []settingRow
	for _, r := range d.driven {
		var at []string
		for _, a := range r.Addresses {
			at = append(at, a.line())
		}
		rows = append(rows, settingRow{id: "driven/" + r.Name.line(), title: r.Name.line(), about: strings.Join(at, ", "), does: "Forget…", do: func() tea.Cmd {
			question := "Forget " + r.Name.line() + "? Programs on " + l.name + ", such as its sessions’ agents, stop reaching it. It lists " + l.name +
				" as a device until you revoke it there."
			return p.confirm(question, func() tea.Cmd {
				return askRunner(p, "runners/forget", map[string]any{"name": string(r.Name)}, func(struct{}) tea.Cmd { return l.loadDetails() })
			})
		}})
	}
	return append(rows, settingRow{
		id: "drive", title: "Another runner", does: "Pair…", do: p.askForRunnerCode,
		about: "Programs on " + l.name + ", such as its sessions’ agents, can then start and prompt sessions there. This is apart from the runners you use here.",
	})
}

func (p *settingsPage) askForRunnerCode() tea.Cmd {
	l := p.link
	title := "Paste the code from the other runner’s pairing window. There, let other runners drive it, then pair a device and choose a computer’s runner."
	return p.ask(title, "", "trestle-pair-1.…", false, func(code string) tea.Cmd {
		p.app.flash("Pairing…")
		return askRunner(p, "runners/pair", map[string]any{"code": code}, func(answer struct {
			Runner drivenRunner `json:"runner"`
		},
		) tea.Cmd {
			p.app.flash(l.name + " paired with " + answer.Runner.Name.line() + ".")
			return l.loadDetails()
		})
	})
}
