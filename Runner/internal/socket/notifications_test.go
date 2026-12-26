package socket

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
	"github.com/tjdraper/trestle/Runner/internal/notifications"
	"github.com/tjdraper/trestle/Runner/internal/sessions"
)

func TestNotificationsAreEachDevicesOwnAndTheKeyIsNotARunnersToChange(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	f.server.Notifications = notifications.New(context.Background(), f.network.Store, devicekeys.Files{Dir: t.TempDir()}, "Ivy",
		func(sessions.News) bool { return false }, slog.New(slog.DiscardHandler))
	_, code := f.openWindow(t)
	d, _ := f.pairWith(t, code.Token)
	phone, _ := f.signIn(t, d)
	mac := dial(t, f.path)
	send(t, mac, helloInteractive)
	receive(t, mac)
	unsigned := f.dialTLS(t)
	send(t, unsigned, helloInteractive)
	receive(t, unsigned)
	register := map[string]string{"token": strings.Repeat("0a", 32), "environment": "production", "topic": "com.example.Trestle"}

	// Act
	beforeSignIn := call(t, unsigned, 2, "notifications/register", register)
	fromTheSocket := ask(t, mac, 2, "notifications/register", register)
	registered := ask(t, phone, 4, "notifications/register", register)
	changed := result(t, ask(t, phone, 5, "notifications/update", map[string]bool{"finished": false}))
	nothing := ask(t, phone, 6, "notifications/update", map[string]any{})
	macs := result(t, ask(t, mac, 3, "notifications/get", nil))
	noKey := ask(t, phone, 7, "notifications/test", nil)
	if _, err := f.network.Store.RemoveDevice(t.Context(), d.id); err != nil {
		t.Fatal(err)
	}
	_, stillRegistered, err := f.network.Store.NotificationChoices(t.Context(), d.id)

	// Assert
	if errorCode(beforeSignIn) != 1001 || errorCode(fromTheSocket) != -32600 {
		t.Errorf("registering before signing in got %v, and from the socket %v", beforeSignIn, fromTheSocket)
	}
	if registered["error"] != nil || changed["push"].(map[string]any)["registered"] != true {
		t.Errorf("registering got %v, then %v", registered, changed)
	}
	if got := changed["notifications"].(map[string]any); got["needsYou"] != true || got["finished"] != false {
		t.Errorf("the phone's choices are %v", got)
	}
	if got := macs["notifications"].(map[string]any); got["finished"] != true {
		t.Errorf("the phone's choice changed the Mac's to %v", got)
	}
	if errorCode(nothing) != -32602 || errorCode(noKey) != codePushFailed {
		t.Errorf("an empty update got %v, and a test without a key %v", nothing, noKey)
	}
	if err != nil || stillRegistered {
		t.Errorf("a revoked device is registered %v, %v", stillRegistered, err)
	}
}

func TestOnlyAConnectionWithAPersonSaysSomeoneIsAtAComputerAndItEndsWithIt(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	log := &syncedLog{}
	f.server.Notifications = notifications.New(context.Background(), f.network.Store, devicekeys.Files{Dir: t.TempDir()}, "Ivy",
		func(sessions.News) bool { return false }, slog.New(slog.NewTextHandler(log, nil)))
	person, agent := dial(t, f.path), dial(t, f.path)
	send(t, person, helloInteractive)
	receive(t, person)
	send(t, agent, strings.Replace(helloInteractive, `"interactive":true`, `"interactive":false`, 1))
	receive(t, agent)
	unsigned := f.dialTLS(t)
	send(t, unsigned, helloInteractive)
	receive(t, unsigned)

	// Act
	beforeSignIn := call(t, unsigned, 2, "notifications/setAtComputer", map[string]bool{"atComputer": true})
	fromAnAgent := ask(t, agent, 2, "notifications/setAtComputer", map[string]bool{"atComputer": true})
	malformed := ask(t, person, 2, "notifications/setAtComputer", map[string]any{})
	unknownKind := ask(t, person, 4, "notifications/shouldShow", map[string]any{"kind": "all"})
	shown := result(t, ask(t, person, 5, "notifications/shouldShow", map[string]any{"kind": "needsYou"}))
	askedBeforeSignIn := call(t, unsigned, 3, "notifications/shouldShow", map[string]any{"kind": "needsYou"})
	refused := log.String()
	said := ask(t, person, 3, "notifications/setAtComputer", map[string]bool{"atComputer": true})
	_ = person.Close()

	// Assert
	if errorCode(beforeSignIn) != 1001 || errorCode(fromAnAgent) != 1004 || errorCode(malformed) != -32602 || refused != "" {
		t.Errorf("before signing in got %v, an agent %v, and a malformed one %v, which logged %q", beforeSignIn, fromAnAgent, malformed, refused)
	}
	if errorCode(unknownKind) != -32602 || shown["show"] != true || errorCode(askedBeforeSignIn) != 1001 {
		t.Errorf("asking about an unknown kind got %v, about a request %v, and before signing in %v", unknownKind, shown, askedBeforeSignIn)
	}
	if said["error"] != nil {
		t.Errorf("a person's app got %v", said)
	}
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(log.String(), "anyone=false"); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the connection ended, and its person never left: %s", log)
		}
	}
}

// syncedLog is a log the test reads while the server writes it.
type syncedLog struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *syncedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *syncedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}
