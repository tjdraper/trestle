package tui

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
	"github.com/tjdraper/trestle/Runner/internal/notifications"
	"github.com/tjdraper/trestle/Runner/internal/sessions"
	"github.com/tjdraper/trestle/Runner/internal/socket"
	"github.com/tjdraper/trestle/Runner/internal/socket/sockettest"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

func (term *terminal) sent(kind, holding string) int {
	count := 0
	for _, seen := range term.seen {
		if strings.HasPrefix(seen, kind) && strings.Contains(seen, holding) {
			count++
		}
	}
	return count
}

const (
	notification = "tea.notificationMsg"
	bell         = "tea.RawMsg {Msg:\a}"
)

// waitForListed waits for the list to have the session on screen, which it hears of a moment later.
func (term *terminal) waitForListed() {
	term.t.Helper()
	term.waitUntil("the session in the list", func() bool {
		_, ok := term.app.links[0].sessions[term.app.showing.id]
		return ok
	})
}

// askedBehind has a session ask for permission while the terminal is behind another window, on a
// runner that decides who shows alerts. app is what an app on its computer said before that, or nil.
func askedBehind(t *testing.T, notifies bool, before func(term *terminal, app *client.Client)) *terminal {
	t.Helper()
	path := sockettest.Start(t, "Ivy", filepath.Join("..", "sessions", "testdata", "permission.json"), func(server *socket.Server, db *store.Store) {
		server.Notifications = notifications.New(context.Background(), db, devicekeys.Files{Dir: t.TempDir()}, "Ivy",
			func(sessions.News) bool { return false }, slog.New(slog.DiscardHandler))
	})
	app, err := client.Dial(t.Context(), path, client.Hello{Name: "Trestle", Version: "test", Platform: "macOS", Interactive: true})
	if err != nil {
		t.Fatal(err)
	}
	term := newTerminal(t, path)
	term.send(tea.NotificationSupportMsg{Supported: notifies})
	term.startSession()
	term.waitForListed()
	term.typeText("Remove the build folder")
	term.send(tea.BlurMsg{})
	if before != nil {
		before(term, app)
	}
	term.press("enter")
	term.waitUntil("a request in the list", func() bool {
		return term.app.links[0].sessions[term.app.showing.id].State == "waitingOnPerson"
	})
	term.settle()
	return term
}

func TestASessionThatNeedsYouAlertsOnceBehindAnotherWindow(t *testing.T) {
	t.Parallel()

	// Act
	term := askedBehind(t, true, nil)

	// Assert
	if got := term.sent(notification, "Needs you · Ivy"); got != 1 {
		t.Errorf("%d notifications, want 1", got)
	}
	if got := term.sent(bell, ""); got != 0 {
		t.Errorf("%d bells beside the notification", got)
	}
}

func TestATerminalWithoutNotificationsRingsItsBell(t *testing.T) {
	t.Parallel()

	// Act
	term := askedBehind(t, false, nil)

	// Assert
	if notified, rang := term.sent(notification, ""), term.sent(bell, ""); notified != 0 || rang != 1 {
		t.Errorf("%d notifications and %d bells, want only a bell", notified, rang)
	}
}

func TestTheAppAlertsInsteadWhileSomeoneIsAtIt(t *testing.T) {
	t.Parallel()

	// Act
	term := askedBehind(t, true, func(_ *terminal, app *client.Client) {
		if err := app.Call(t.Context(), "notifications/setAtComputer", map[string]any{"atComputer": true}, nil); err != nil {
			t.Fatal(err)
		}
	})

	// Assert
	if got := term.sent(notification, "") + term.sent(bell, ""); got != 0 {
		t.Errorf("%d alerts beside the app's", got)
	}
}

func TestTheSessionOnScreenDoesntAlert(t *testing.T) {
	t.Parallel()

	// Act
	term := askedBehind(t, true, func(term *terminal, _ *client.Client) { term.send(tea.FocusMsg{}) })

	// Assert
	if got := term.sent(notification, ""); got != 0 {
		t.Errorf("%d notifications about what's on screen", got)
	}
}

func TestNothingAlertsOnceLocked(t *testing.T) {
	t.Parallel()

	// Arrange
	term := askedBehind(t, true, nil)
	link := term.app.links[0]
	al := alert{link: link, sessionID: term.app.showing.id, title: "Secret", what: "Needs you", needsYou: true}
	term.app.lockNow()
	before := len(term.seen)

	// Act
	term.send(alertDecided{al, true})
	term.settle()

	// Assert
	term.seen = term.seen[before:]
	if got := term.sent(notification, "") + term.sent(bell, ""); got != 0 {
		t.Errorf("%d alerts while locked", got)
	}
}

func TestClickingANotificationOpensItsSession(t *testing.T) {
	t.Parallel()

	// Arrange
	term := askedBehind(t, true, nil)
	session := term.app.showing
	term.app.showing = nil
	id := alert{link: session.link, sessionID: session.id}.id()

	// Act
	term.send(tea.NotificationClickedMsg{ID: "something else"})
	elsewhere := term.app.showing
	term.send(tea.NotificationClickedMsg{ID: id})

	// Assert
	if elsewhere != nil || term.app.showing != session {
		t.Errorf("an unknown notification opened %v, and the session's %v", elsewhere, term.app.showing)
	}
}

func TestWhatIsWorthAnAlert(t *testing.T) {
	t.Parallel()
	idle, working, asks := summary{}, summary{State: "running"}, summary{State: "waitingOnPerson"}
	unread, failed := summary{Unread: true}, summary{Error: &problem{Code: 1}}
	for _, c := range []struct {
		name     string
		old, now summary
		what     string
		needsYou bool
	}{
		{"asks while working", working, asks, "Needs you", true},
		{"asks from idle", idle, asks, "Needs you", true},
		{"still asks", asks, asks, "", false},
		{"finished", working, unread, "Finished", false},
		{"finished while read", working, idle, "", false},
		{"failed", working, failed, "Failed", false},
		{"marked unread", idle, unread, "", false},
		{"answered", asks, working, "", false},
	} {
		// Act
		what, needsYou := news(statusOf(c.old), statusOf(c.now))

		// Assert
		if what != c.what || needsYou != c.needsYou {
			t.Errorf("%s: %q, %v, want %q, %v", c.name, what, needsYou, c.what, c.needsYou)
		}
	}
}

func TestAnAlertsTextHoldsNoControlCharacters(t *testing.T) {
	t.Parallel()

	// Arrange
	term := &terminal{t: t, app: newApp(t.Context(), Env{Keys: &testKeys{}})}
	term.app.lock, term.app.focused, term.app.notifies = nil, false, true
	link := term.app.links[0]
	link.sessions["claude:a"] = summary{SessionID: "claude:a", State: "waitingOnPerson"}

	// Act
	cmd := term.app.alert(alertDecided{alert{link: link, sessionID: "claude:a", title: "a\x1b]52;c;aGk=\x07b\u202e", what: "Needs you", needsYou: true}, true})
	var texts []string
	for _, each := range batched(cmd) {
		term.seen = nil
		term.send(each)
		texts = append(texts, term.seen...)
	}

	// Assert
	text := strings.Join(texts, "\n")
	if !strings.Contains(text, "Needs you") || strings.ContainsAny(text, "\x1b\x07\u202e") {
		t.Errorf("sent %q", text)
	}
}

func batched(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, each := range batch {
		out = append(out, batched(each)...)
	}
	return out
}

func TestARunnerHearsWhenAPersonStopsUsingThis(t *testing.T) {
	t.Parallel()

	// Arrange
	term := openTerminal(t, "idle.json")
	link := term.app.links[0]
	term.waitUntil("Ivy connected", func() bool { return link.client != nil })
	atFirst := link.toldInUse

	// Act
	term.app.usedAt = time.Now().Add(-inUseFor)
	term.send(tick(time.Now()))

	// Assert
	if !atFirst || link.toldInUse || link.toldTo != link.client {
		t.Errorf("in use %v at first and %v after", atFirst, link.toldInUse)
	}
}
