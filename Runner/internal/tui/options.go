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
		s.panel = &confirmation{
			question: "“" + msg.name + "” gives the agent less oversight. Switch to it?",
			yes: func() tea.Cmd {
				msg.params["byPerson"] = true
				return s.set(msg.method, msg.params, msg.name)
			},
		}
	default:
		s.say("Couldn’t switch to "+msg.name+": "+errorText(msg.err), true)
	}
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
		if len(o.values()) > 0 && (o.ID != "mode" || s.acp.Modes == nil) {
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

func (s *session) pickSettings() {
	var rows []pickerRow
	if s.acp.Modes != nil {
		rows = append(rows, pickerRow{title: "Mode", detail: s.modeName(), pick: func() tea.Cmd { s.pickMode(); return nil }})
	}
	for _, o := range s.options() {
		rows = append(rows, pickerRow{title: o.Name.line(), detail: o.currentName(), pick: func() tea.Cmd { s.pickOption(o); return nil }})
	}
	if len(rows) == 0 {
		s.say("This session offers no options.", false)
		return
	}
	s.panel = newPicker("Options", "", rows)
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
