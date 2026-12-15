package sessions

import (
	"encoding/json"
	"maps"

	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// restoreOffers gives each line what it last offered a session, which the store keeps so a client
// can show a session's options and commands before one is open, even after a restart
// (Protocol/spec.md §6).
func (m *Coordinator) restoreOffers() {
	offers, err := m.store.LineOffers(m.ctx)
	if err != nil {
		m.log.Warn("couldn't read what lines offered", "error", err)
		return
	}
	for id, o := range offers {
		if l := m.lines.Line(id); l != nil {
			l.Restore(lines.Offered{ACP: o.ACP, ACPFromNew: o.ACPFromNew, Commands: o.Commands})
		}
	}
}

// offerACP records the line's answer to session/new, fromNew, or session/load.
func (m *Coordinator) offerACP(l *lines.Line, answer map[string]json.RawMessage, fromNew bool) {
	answer = maps.Clone(answer)
	delete(answer, "sessionId")
	if answer == nil {
		answer = map[string]json.RawMessage{}
	}
	raw, err := json.Marshal(answer)
	if err != nil {
		return
	}
	if o, changed := l.OfferACP(raw, fromNew); changed {
		m.keepOffer(l, o)
	}
}

// offerCommands records the commands of an available_commands_update.
func (m *Coordinator) offerCommands(l *lines.Line, update json.RawMessage) {
	var u struct {
		AvailableCommands json.RawMessage `json:"availableCommands"`
	}
	if json.Unmarshal(update, &u) != nil || len(u.AvailableCommands) == 0 {
		return
	}
	if o, changed := l.OfferCommands(u.AvailableCommands); changed {
		m.keepOffer(l, o)
	}
}

func (m *Coordinator) keepOffer(l *lines.Line, o lines.Offered) {
	if err := m.store.SetLineOffer(m.ctx, l.ID(), store.LineOffer{ACP: o.ACP, ACPFromNew: o.ACPFromNew, Commands: o.Commands}); err != nil {
		m.log.Warn("couldn't keep what a line offered", "lineId", l.ID(), "error", err)
	}
}
