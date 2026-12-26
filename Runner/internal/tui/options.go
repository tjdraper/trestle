package tui

import (
	"encoding/json"

	tea "charm.land/bubbletea/v2"
)

// optionSet is what came of changing an option, with the change to make again once confirmed.
type optionSet struct {
	session *session
	method  string
	params  map[string]any
	name    string
	err     error
}

func (s *session) set(method string, params map[string]any, name string) tea.Cmd {
	c := change{name: name}
	if method == "session/setMode" {
		c.value, _ = params["modeId"].(string)
	} else {
		c.option, _ = params["configId"].(string)
		c.value, _ = params["value"].(string)
	}
	if s.draft != nil {
		s.chooseHeld(c)
		return nil
	}
	// Asked here rather than once the runner refuses, when the person may be typing something else.
	if l := s.line(); l != nil && l.lowers(s.acp, c) && params["byPerson"] == nil {
		s.panel = lessOversight(name, func() tea.Cmd {
			params["byPerson"] = true
			return s.set(method, params, name)
		}, nil)
		return nil
	}
	return s.inLine(func() tea.Cmd {
		params["sessionId"] = s.id
		return call(s.link.client, method, params, func(_ json.RawMessage, err error) tea.Msg {
			return optionSet{s, method, params, name, err}
		})
	})
}

func (s *session) optionWasSet(msg optionSet) {
	switch {
	case msg.err == nil:
	case isCode(msg.err, codeNeedsPerson):
		s.panel = lessOversight(msg.name, func() tea.Cmd {
			msg.params["byPerson"] = true
			return s.set(msg.method, msg.params, msg.name)
		}, nil)
	default:
		s.say("Couldn’t switch to "+msg.name+": "+errorText(msg.err), true)
	}
}

// lessOversight asks before a change that lets the agent do more without asking.
func lessOversight(name string, yes func() tea.Cmd, no func()) *confirmation {
	return &confirmation{question: "“" + name + "” gives the agent less oversight. Switch to it?", yes: yes, no: no}
}

func (s *session) pickMode() {
	if s.acp.Modes == nil || len(s.acp.Modes.AvailableModes) == 0 {
		s.say("This session offers no modes.", false)
		return
	}
	var rows []pickerRow
	for _, m := range s.acp.Modes.AvailableModes {
		rows = append(rows, pickerRow{
			title: m.Name.line(), detail: m.Description.line(), marked: m.ID == s.acp.Modes.CurrentModeID,
			pick: func() tea.Cmd {
				return s.set("session/setMode", map[string]any{"modeId": m.ID}, m.Name.line())
			},
		})
	}
	s.panel = newPicker("Mode", "", rows)
}

// options are the session's options besides its mode, which some lines list among them too.
func (s *session) options() []configOption {
	var out []configOption
	for _, o := range s.acp.ConfigOptions {
		if len(o.values()) > 0 && (!o.isMode() || s.acp.Modes == nil) {
			out = append(out, o)
		}
	}
	return out
}

func (s *session) pickOption(o configOption) {
	var rows []pickerRow
	for _, v := range o.values() {
		rows = append(rows, pickerRow{
			title: v.Name.line(), detail: v.Description.line(), marked: v.Value == o.current(),
			pick: func() tea.Cmd {
				return s.set("session/setOption", map[string]any{"configId": o.ID, "value": v.Value}, v.Name.line())
			},
		})
	}
	s.panel = newPicker(o.Name.line(), "", rows)
}

// pickSettings lists every option, and stays open to change more than one.
func (s *session) pickSettings() {
	rows := s.settingRows()
	if len(rows) == 0 {
		s.say("This session offers no options.", false)
		return
	}
	s.settings = newPicker("Options", "", rows)
	s.settings.live, s.settings.says = s.settingRows, "type to narrow · ↑↓ choose · ⏎ change · Esc done"
	s.panel = s.settings
}

func (s *session) settingRows() []pickerRow {
	var rows []pickerRow
	add := func(title, value string, open func()) {
		i := len(rows)
		rows = append(rows, pickerRow{title: title, detail: value, pick: func() tea.Cmd {
			// Coming back shows every option again, on the one that was changed.
			s.settings.input.SetValue("")
			s.settings.cursor = i
			s.settings.reveal()
			open()
			return nil
		}})
	}
	if s.acp.Modes != nil {
		add("Mode", s.modeName(), s.pickMode)
	}
	for _, o := range s.options() {
		add(o.Name.line(), o.currentName(), func() { s.pickOption(o) })
	}
	return rows
}

func (s *session) modeName() string {
	if s.acp.Modes == nil {
		return ""
	}
	for _, m := range s.acp.Modes.AvailableModes {
		if m.ID == s.acp.Modes.CurrentModeID {
			return m.Name.line()
		}
	}
	return clean(s.acp.Modes.CurrentModeID).line()
}
