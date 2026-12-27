package tui

import (
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
)

// notice is something wrong with a runner that would otherwise go unseen, with what to do about it.
type notice struct {
	// id is the same while the problem lasts, so the notice keeps its place in the list.
	id, title, detail string
	// does names what choosing it does, or is empty when it can't be dealt with from here.
	does string
	do   func() tea.Cmd
}

// reconnect tries a runner again now, rather than after the wait.
type reconnect struct{ link *runnerLink }

type linesListed struct {
	link   *runnerLink
	client *client.Client
	lines  []line
	err    error
}

// recheck lists a runner's lines again, which has it look again for a missing harness.
func (l *runnerLink) recheck() tea.Cmd {
	c := l.client
	return call(c, "lines/list", nil, func(answer struct {
		Lines []line `json:"lines"`
	}, err error) tea.Msg {
		return linesListed{l, c, answer.Lines, err}
	})
}

func (l *runnerLink) isHere(text string) string {
	if l.isLocal {
		return "this computer"
	}
	return text
}

func (l *runnerLink) notices(now time.Time) []notice {
	id := l.id()
	if l.client == nil {
		return l.connectionNotices(id)
	}
	var out []notice
	for _, ln := range l.lines {
		out = append(out, l.lineNotices(ln, id+"/"+ln.LineID, now)...)
	}
	out = append(out, l.folderNotices(id)...)
	if f := l.pairingFailures; f != nil && now.Sub(f.Latest) < 24*time.Hour && f.Latest.After(l.dismissedFailure) {
		title := "A pairing attempt on " + l.name + " failed"
		if f.Count > 1 {
			title = strconv.Itoa(f.Count) + " pairing attempts on " + l.name + " failed"
		}
		out = append(out, notice{
			id: id + "/pairing", title: title,
			detail: "The latest was " + moment(f.Latest, now) + ". A pairing code works once, for about 5 minutes, so an old code tried again " +
				"fails. If it wasn’t you, check the devices paired with " + l.name + " in its settings, with s.",
			does: "Dismiss", do: func() tea.Cmd { l.dismissedFailure = f.Latest; return nil },
		})
	}
	return out
}

func (l *runnerLink) connectionNotices(id string) []notice {
	var refused pairedrunners.Refused
	var old client.VersionError
	switch {
	case l.err == nil:
		return nil
	case errors.As(l.err, &refused):
		return []notice{{
			id: id + "/refused", title: l.name + " needs pairing again",
			detail: reason(l.err) + " Press c in the list of sessions to pair with it.",
		}}
	case errors.As(l.err, &old) && old.RunnerIsNewer:
		return []notice{{
			id: id + "/newer", title: "This copy of Trestle needs updating",
			detail: l.name + "’s runner is newer, and no longer works with it. Update Trestle on this computer.",
		}}
	case errors.As(l.err, &old):
		return []notice{{
			id: id + "/older", title: l.name + "’s runner needs updating",
			detail: "It’s too old to work with this copy of Trestle. Update Trestle on " + l.isHere(l.name) + ".",
		}}
	}
	return []notice{{
		id: id + "/unreachable", title: l.name + " isn’t answering",
		detail: reason(l.err) + " Trestle keeps trying, and connects once it’s back.",
		does:   "Try again", do: func() tea.Cmd { return msgCmd(reconnect{l}) },
	}}
}

func (l *runnerLink) lineNotices(ln line, id string, now time.Time) []notice {
	name, h := ln.Name.line(), ln.Harness
	switch ln.State {
	case "harnessMissing":
		n := notice{id: id + "/missing", title: name + " isn’t on " + l.name, does: "Check again", do: l.recheck}
		switch {
		case h.LoginShellFailed:
			n.title = l.name + "’s runner can’t look for " + name
			n.detail = "It couldn’t read the PATH your login shell sets up. On a Mac, look for a prompt on " + l.name +
				" asking to allow Trestle access, or allow it in System Settings, under Privacy & Security."
		case h.LoginShell != "":
			n.detail = "It wasn’t found on the PATH " + h.LoginShell.line() + " sets up at login. Install it there, or add its folder to that PATH."
		default:
			n.detail = "It wasn’t found there. Install it on " + l.name + "."
		}
		return []notice{n}
	case "harnessTooOld":
		n := notice{
			id: id + "/tooOld", title: name + " on " + l.name + " is too old",
			detail: "Trestle needs version " + cmp.Or(h.Minimum.line(), "?") + " or later, and it’s " + cmp.Or(h.Version.line(), "an older one") + ".",
			does:   "Check again", do: l.recheck,
		}
		return []notice{l.offerUpdate(n, ln)}
	case "crashed":
		return []notice{{
			id: id + "/crashed", title: name + " on " + l.name + " keeps crashing",
			detail: "The runner stopped restarting it. Restarting the runner starts it again.",
		}}
	case "running":
	default:
		return nil
	}
	var out []notice
	if ln.Login.State == "unauthenticated" {
		out = append(out, notice{
			id: id + "/login", title: name + " on " + l.name + " isn’t logged in",
			detail: "Sessions there can’t start until someone logs in.",
			does:   "Log in", do: l.inSettings(func(p *settingsPage) tea.Cmd { return p.logIn(ln) }),
		})
	}
	if latest := h.Latest.line(); latest != "" {
		out = append(out, l.offerUpdate(notice{
			id: id + "/update", title: name + " " + latest + " is available on " + l.name,
			detail: "It has " + cmp.Or(h.Version.line(), "an older version") + ".",
		}, ln))
	}
	for _, p := range ln.Quota.Pools {
		if n, ok := p.notice(name+" on "+l.name, now); ok {
			n.id = id + "/quota/" + p.PoolID
			out = append(out, n)
		}
	}
	return out
}

// inSettings does something in the runner's settings, where it shows how it goes.
func (l *runnerLink) inSettings(next func(p *settingsPage) tea.Cmd) func() tea.Cmd {
	return func() tea.Cmd { return msgCmd(settingsWanted{l, next}) }
}

// offerUpdate has a notice update a line's harness, where the runner can.
func (l *runnerLink) offerUpdate(n notice, ln line) notice {
	name := ln.Name.line()
	switch u := l.updates[ln.LineID]; {
	case u != nil && u.failure == "":
		n.detail += " It’s updating now."
		n.does, n.do = "", nil
	case ln.canUpdate():
		if u != nil {
			n.detail += " " + u.failure
		}
		n.does, n.do = "Update", l.inSettings(func(p *settingsPage) tea.Cmd { return p.askToUpdate(ln) })
	default:
		n.detail += " Update " + name + " with its own command on " + l.isHere(l.name) + "."
	}
	return n
}

// notice is for a usage limit that's reached. The line reports it again only when something changes,
// so one whose reset has passed is left out here.
func (p quotaPool) notice(name string, now time.Time) (notice, bool) {
	if p.State != "exhausted" {
		return notice{}, false
	}
	limit, resets := p.Label.line(), time.Time{}
	hasMeter := false
	for _, m := range p.Meters {
		if m.Status != "exceeded" {
			continue
		}
		if !hasMeter && m.Label != "" {
			limit = m.Label.line()
		}
		hasMeter = true
		if m.ResetsAt != nil && m.ResetsAt.After(resets) {
			resets = *m.ResetsAt
		}
	}
	n := notice{title: name + " reached a limit: " + cmp.Or(limit, "usage"), detail: "Sessions there can’t continue until it resets."}
	if !resets.IsZero() {
		n.detail = "Sessions there can’t continue until it resets " + moment(resets, now) + "."
	}
	return n, resets.IsZero() || resets.After(now)
}

func (l *runnerLink) folderNotices(id string) []notice {
	var out []notice
	named := func(access string) string {
		var names []string
		for _, p := range l.projects {
			if p.Access == access {
				names = append(names, p.Name.line())
			}
		}
		if len(names) > 3 {
			names = append(names[:3:3], counted(len(names)-3, "other", "others"))
		}
		return listed(names)
	}
	if names := named("waiting"); names != "" {
		out = append(out, notice{
			id: id + "/folders/waiting", title: "macOS is asking on " + l.name + " whether Trestle can open a folder",
			detail: "Sessions in " + names + " wait until someone answers the prompt on " + l.name + "’s screen.",
		})
	}
	if names := named("denied"); names != "" {
		out = append(out, notice{
			id: id + "/folders/denied", title: "Trestle can’t open some folders on " + l.name,
			detail: "Its sessions can’t use " + names + ". On a Mac, allow it in System Settings under Privacy & Security, in Files and Folders " +
				"or Full Disk Access.",
		})
	}
	return out
}

func listed(names []string) string {
	switch n := len(names); n {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	default:
		return strings.Join(names[:n-1], ", ") + ", and " + names[n-1]
	}
}

// reason is an error as a sentence, whether or not it already ends as one.
func reason(err error) string { return strings.TrimRight(sentence(err), ".") + "." }

func moment(t, now time.Time) string {
	t = t.Local()
	if t.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return "at " + t.Format("15:04")
	}
	return "on " + t.Format("Monday") + " at " + t.Format("15:04")
}

// notices are what's wrong on every runner, the latest first.
func (d *dashboard) notices(now time.Time) []notice {
	var out []notice
	for _, l := range d.links {
		out = append(out, l.notices(now)...)
	}
	seen := map[string]time.Time{}
	for _, n := range out {
		seen[n.id] = now
		if at, ok := d.noticedAt[n.id]; ok {
			seen[n.id] = at
		}
	}
	d.noticedAt = seen
	slices.SortStableFunc(out, func(a, b notice) int { return seen[b.id].Compare(seen[a.id]) })
	return out
}

// noticeList shows the notices, and does what each one offers.
type noticeList struct {
	of       *dashboard
	cursor   string
	scrolled scroller
}

func (n *noticeList) at(all []notice) int {
	return max(slices.IndexFunc(all, func(each notice) bool { return each.id == n.cursor }), 0)
}

func (n *noticeList) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	all := n.of.notices(time.Now())
	i := n.at(all)
	switch msg.String() {
	case "esc", "w", "q":
		return true, nil
	case "up", "k", "ctrl+p":
		i--
	case "down", "j", "ctrl+n":
		i++
	case "enter":
		if i < len(all) && all[i].do != nil {
			return false, all[i].do()
		}
		return false, nil
	default:
		return false, nil
	}
	if len(all) > 0 {
		n.cursor = all[min(max(i, 0), len(all)-1)].id
		n.scrolled.reveals = true
	}
	return false, nil
}

func (n *noticeList) paste(string) tea.Cmd { return nil }

func (n *noticeList) hints() string {
	all := n.of.notices(time.Now())
	if i := n.at(all); i < len(all) && all[i].do != nil {
		return "↑↓ choose · ⏎ " + strings.ToLower(all[i].does) + " · Esc back"
	}
	return "↑↓ choose · Esc back"
}

func (n *noticeList) view(width, height int) block {
	all := n.of.notices(time.Now())
	out := blockOf(bold.Render("Notices"), "")
	if len(all) == 0 {
		out.add(dim.Render("Nothing needs attention."))
		return out
	}
	inside := width - barWidth
	chosen := n.at(all)
	var rows []row
	var presses []press
	for i, each := range all {
		if i > 0 {
			rows = append(rows, row{})
		}
		from := len(rows)
		action := ""
		if each.do != nil {
			action = buttonFor(each.does, i == chosen)
			w := ansi.StringWidth(action)
			presses = append(presses, press{x: inside - rowPadding - w, y: from, width: w, height: 1, do: each.do})
		}
		rows = append(rows, listRow(yellow.Render("!")+" "+bold.Render(each.title), action, inside, i == chosen))
		rows = append(rows, prefixed(words(dim, each.detail, inside-2*rowPadding-2), "    ", "    ")...)
		if i == chosen && n.scrolled.reveals {
			n.scrolled.reveal(from, len(rows))
		}
	}
	list := n.scrolled.fitting("notices", rows, width, height-len(out.rows))
	for _, p := range presses {
		if p.y -= n.scrolled.top; p.y >= 0 && p.y < len(list.rows) {
			list.presses = append(list.presses, p)
		}
	}
	out.stack(list)
	return out
}

// pairingFailures are the pairing attempts a runner turned away in the last day.
type pairingFailures struct {
	Count  int       `json:"count"`
	Latest time.Time `json:"latest"`
}

type runnerStatus struct {
	Runner struct {
		PairingFailures *pairingFailures `json:"pairingFailures"`
	} `json:"runner"`
}

func readRunnerStatus(n client.Notification) runnerStatus {
	var s runnerStatus
	_ = json.Unmarshal(n.Params, &s)
	return s
}
