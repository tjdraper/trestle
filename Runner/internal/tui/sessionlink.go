package tui

import (
	"encoding/base64"
	"net/url"
	"strings"
)

// sessionLink is a link that opens a session, naming its runner by the key hash devices pin
// (Protocol/spec.md §17). It only ever opens one, so nothing else in it is read.
type sessionLink struct {
	// keyHash is in the form a runner reports its own.
	keyHash   string
	sessionID string
}

func isSessionLink(address string) bool {
	return len(address) > len("trestle://session/") && strings.EqualFold(address[:len("trestle://session/")], "trestle://session/")
}

func readSessionLink(address string) (sessionLink, bool) {
	u, err := url.Parse(address)
	if err != nil || !strings.EqualFold(u.Scheme, "trestle") || !strings.EqualFold(u.Host, "session") || u.User != nil {
		return sessionLink{}, false
	}
	parts := strings.Split(u.EscapedPath(), "/")
	if len(parts) != 3 || parts[0] != "" || len(parts[1]) != 43 {
		return sessionLink{}, false
	}
	hash, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(hash) != 32 {
		return sessionLink{}, false
	}
	id, err := url.PathUnescape(parts[2])
	if err != nil || id == "" {
		return sessionLink{}, false
	}
	return sessionLink{base64.StdEncoding.EncodeToString(hash), id}, true
}

type openLink struct {
	from    *session
	address string
}

// linked finds the runner and the session a link names, as far as they're known here.
func (a *app) linked(address string) (l *runnerLink, s summary, found bool) {
	to, ok := readSessionLink(address)
	if !ok {
		return nil, summary{}, false
	}
	for _, l := range a.links {
		if l.keyHash != "" && l.keyHash == to.keyHash {
			s, found := l.sessions[to.sessionID]
			return l, s, found
		}
	}
	return nil, summary{}, false
}

// describeLink is the title and status a link's card shows.
func (a *app) describeLink(address string) (title string, st status) {
	l, s, found := a.linked(address)
	quiet := func(name string) status { return status{name: name, mark: "○", style: dim} }
	switch {
	case found:
		if st = statusOf(s); st.name == "" {
			st = quiet("On " + l.name)
		}
		return s.title(), st
	case l == nil:
		return "", quiet("On a runner you haven’t paired with")
	case l.client == nil:
		return "", quiet(l.name + " isn’t connected")
	}
	return "", quiet("Not on " + l.name + " anymore")
}

// follow is the session a link opens, or nil after saying why it opens none.
func (a *app) follow(msg openLink) *entry {
	l, s, found := a.linked(msg.address)
	switch {
	case found:
		return &entry{link: l, session: s}
	case l == nil:
		msg.from.say("That session is on a runner you haven’t paired with here.", true)
	case l.client == nil:
		msg.from.say(l.name+" isn’t connected, so its session can’t be opened now.", true)
	default:
		msg.from.say("That session isn’t on "+l.name+" anymore.", true)
	}
	return nil
}
