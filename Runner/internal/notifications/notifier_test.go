package notifications

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
	"github.com/tjdraper/trestle/Runner/internal/sessions"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

const (
	testKeyID  = "ABC123DEFG"
	testTeamID = "TEAM123456"
	phone      = "d_phone"
	pad        = "d_pad"
	session    = "claude:aaaaaaaa-0000-4000-8000-000000000001"
)

var (
	phoneToken = strings.Repeat("0a", 32)
	padToken   = strings.Repeat("0b", 32)
)

type received struct {
	token  string
	header http.Header
	body   map[string]any
}

// fakeApple is Apple's push service on a loopback port, answering each push as answer says.
type fakeApple struct {
	mu     sync.Mutex
	pushes []received
	answer func(n int, w http.ResponseWriter)
}

func (f *fakeApple) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var decoded map[string]any
	_ = json.Unmarshal(body, &decoded)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pushes = append(f.pushes, received{token: strings.TrimPrefix(r.URL.Path, "/3/device/"), header: r.Header, body: decoded})
	if f.answer != nil {
		f.answer(len(f.pushes), w)
	}
}

func (f *fakeApple) received() []received {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]received(nil), f.pushes...)
}

func refuse(status int, reason string) func(int, http.ResponseWriter) {
	return func(_ int, w http.ResponseWriter) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"reason":"`+reason+`"}`)
	}
}

func newKeyText(t *testing.T, curve elliptic.Curve) (string, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), key
}

type setup struct {
	*Notifier
	apple   *fakeApple
	private *ecdsa.PrivateKey
	keyText string
	log     *bytes.Buffer
	// still is whether nobody has dealt with the news since.
	still atomic.Bool
}

// start makes a notifier with a key and a paired phone and iPad that both registered.
func start(t *testing.T) *setup {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "trestle.db"))
	if err != nil {
		t.Fatal(err)
	}
	s := &setup{apple: &fakeApple{}, log: &bytes.Buffer{}}
	server := httptest.NewServer(s.apple)
	s.Notifier = New(ctx, db, devicekeys.Files{Dir: filepath.Join(t.TempDir(), "push")}, "Ivy",
		func(sessions.News) bool { return s.still.Load() }, slog.New(slog.NewTextHandler(s.log, nil)))
	s.Notifier.apple.client = server.Client()
	s.Notifier.apple.hosts = map[string]string{production: server.URL, sandbox: server.URL}
	s.Notifier.apple.retryAfter = []time.Duration{time.Millisecond, time.Millisecond}
	s.settleDelay = 20 * time.Millisecond
	s.resumeDelay = 20 * time.Millisecond
	s.still.Store(true)
	t.Cleanup(func() {
		cancel()
		s.Wait()
		server.Close()
		_ = db.Close()
	})
	for id, token := range map[string]string{phone: phoneToken, pad: padToken} {
		if err := db.AddDevice(ctx, store.Device{ID: id, Name: id, Kind: "app", Platform: "iOS", PublicKey: []byte{1}}); err != nil {
			t.Fatal(err)
		}
		if err := s.Register(ctx, id, store.PushToken{Token: token, Environment: production, Topic: "com.example.Trestle"}); err != nil {
			t.Fatal(err)
		}
	}
	s.keyText, s.private = newKeyText(t, elliptic.P256())
	if err := s.SetKey(testKeyID, testTeamID, s.keyText); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *setup) tokens() map[string]int {
	tokens := map[string]int{}
	for _, p := range s.apple.received() {
		tokens[p.token]++
	}
	return tokens
}

func TestAPushIsSignedAndHoldsOnlyTheTitleOfTheSession(t *testing.T) {
	// Arrange
	s := start(t)
	if err := s.Choose(t.Context(), pad, store.ChoiceChanges{NeedsYou: new(false)}); err != nil {
		t.Fatal(err)
	}

	// Act
	s.SessionNews(sessions.News{SessionID: session, Title: "Add a README", NeedsYou: true, What: "Needs you"})
	s.Wait()

	// Assert
	pushes := s.apple.received()
	if len(pushes) != 1 || pushes[0].token != phoneToken {
		t.Fatalf("pushed to %v, want only the phone, since the iPad turned it off", s.tokens())
	}
	p := pushes[0]
	got, _ := json.Marshal(p.body)
	want := `{"aps":{"alert":{"body":"Needs you","subtitle":"Ivy","title":"Add a README"},"sound":"default","thread-id":"` + session +
		`"},"trestle":{"deviceId":"d_phone","kind":"needsYou","sessionId":"` + session + `"}}`
	if string(got) != want {
		t.Errorf("payload %s, want %s", got, want)
	}
	if p.header.Get("Apns-Topic") != "com.example.Trestle" || p.header.Get("Apns-Push-Type") != "alert" || len(p.header.Get("Apns-Collapse-Id")) > 64 {
		t.Errorf("headers %v", p.header)
	}
	parts := strings.Split(strings.TrimPrefix(p.header.Get("Authorization"), "bearer "), ".")
	if len(parts) != 3 {
		t.Fatalf("authorization has %d parts, want a JWT's 3", len(parts))
	}
	header, _ := base64.RawURLEncoding.DecodeString(parts[0])
	claims, _ := base64.RawURLEncoding.DecodeString(parts[1])
	if !strings.Contains(string(header), testKeyID) || !strings.Contains(string(claims), testTeamID) {
		t.Errorf("the token's header is %s and its claims %s", header, claims)
	}
	signature, _ := base64.RawURLEncoding.DecodeString(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r, v := new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])
	if len(signature) != 64 || !ecdsa.Verify(&s.private.PublicKey, digest[:], r, v) {
		t.Error("the key doesn't verify the token's signature")
	}
}

func TestEachDeviceGetsOnlyWhatItChose(t *testing.T) {
	// Arrange
	s := start(t)
	if err := s.Choose(t.Context(), phone, store.ChoiceChanges{Finished: new(false)}); err != nil {
		t.Fatal(err)
	}

	// Act
	s.SessionNews(sessions.News{SessionID: session, What: "Finished"})
	s.Wait()
	finished := s.tokens()
	s.SessionNews(sessions.News{SessionID: session, NeedsYou: true, What: "Needs you"})
	s.Wait()
	both := s.tokens()

	// Assert
	if finished[phoneToken] != 0 || finished[padToken] != 1 {
		t.Errorf("a finished session went to %v, want only the iPad", finished)
	}
	if both[phoneToken] != 1 || both[padToken] != 2 {
		t.Errorf("after it needed a person too, pushes went to %v, want it on both", both)
	}
}

func TestASessionSomeoneWatchesPushesOnlyWhatStaysUnanswered(t *testing.T) {
	for _, c := range []struct {
		name    string
		news    sessions.News
		waiting bool
		want    int
	}{
		{"finished", sessions.News{Watched: true}, false, 0},
		{"answered in time", sessions.News{Watched: true, NeedsYou: true}, false, 0},
		{"left unanswered", sessions.News{Watched: true, NeedsYou: true}, true, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Arrange
			s := start(t)
			s.still.Store(c.waiting)
			c.news.SessionID = session

			// Act
			s.SessionNews(c.news)
			s.Wait()

			// Assert
			if got := len(s.apple.received()); got != c.want {
				t.Errorf("%d pushes, want %d", got, c.want)
			}
		})
	}
}

func TestWhileSomeoneIsAtAComputerAFinishedSessionWaitsUntilTheyLeave(t *testing.T) {
	for _, stillUnread := range []bool{true, false} {
		// Arrange
		s := start(t)
		s.SetAtComputer("mac", Place{}, true)
		s.SetAtComputer("linux", Place{}, true)

		// Act
		s.SessionNews(sessions.News{SessionID: session, What: "Finished"})
		time.Sleep(10 * s.settleDelay)
		s.SetAtComputer("linux", Place{}, false)
		time.Sleep(10 * s.settleDelay)
		whileThere := len(s.apple.received())
		s.still.Store(stillUnread)
		s.SetAtComputer("mac", Place{}, false)
		s.Wait()

		// Assert
		want := 0
		if stillUnread {
			want = 2
		}
		if got := len(s.apple.received()); whileThere != 0 || got != want {
			t.Errorf("unread %v: %d pushes while someone was there and %d once they left, want 0 and %d", stillUnread, whileThere, got, want)
		}
	}
}

// stopWhileHolding has another run of the runner get news while someone is at a computer, then stop.
func stopWhileHolding(t *testing.T, s *setup, news ...sessions.News) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	before := New(ctx, s.store, s.keys, "Ivy", s.stillNews, s.Notifier.log)
	before.settleDelay = time.Millisecond
	before.SetAtComputer("mac", Place{}, true)
	for _, n := range news {
		before.SessionNews(n)
	}
	stop()
	before.Wait()
}

func TestAPushHeldWhenTheRunnerStopsGoesOutAfterItStartsAgain(t *testing.T) {
	// Arrange
	s := start(t)
	failed := sessions.News{SessionID: session, Title: "As it was", What: "Failed", At: time.Now()}
	stopWhileHolding(t, s, failed, sessions.News{SessionID: "claude:other", NeedsYou: true, What: "Needs you", At: time.Now()})
	s.SetAtComputer("mac", Place{}, true)

	// Act
	s.ResumeHeld(func(string) string { return "As it's called now" })
	time.Sleep(10 * s.resumeDelay)
	whileThere := len(s.apple.received())
	s.SetAtComputer("mac", Place{}, false)
	s.Wait()

	// Assert
	pushes := s.apple.received()
	if whileThere != 0 || len(pushes) != 2 {
		t.Fatalf("%d pushes while someone was there and %d once they left, want 0, and the failed session's to both devices", whileThere, len(pushes))
	}
	alert := pushes[0].body["aps"].(map[string]any)["alert"].(map[string]any)
	if alert["title"] != "As it's called now" || alert["body"] != "Failed" {
		t.Errorf("alert %v, want the title it has now and how it ended", alert)
	}
	if left, err := s.store.HeldPushes(t.Context()); err != nil || len(left) != 0 {
		t.Errorf("still holding %v after pushing (%v)", left, err)
	}
}

func TestAPushIsntKeptOnceItsOldNews(t *testing.T) {
	now := time.Now()
	finished := sessions.News{SessionID: session, What: "Finished", At: now}
	for name, later := range map[string]sessions.News{
		"read as it finished again": {SessionID: session, What: "Finished", Watched: true, At: now.Add(time.Second)},
		"asked a person since":      {SessionID: session, What: "Needs you", NeedsYou: true, At: now.Add(time.Second)},
	} {
		// Arrange
		s := start(t)

		// Act
		stopWhileHolding(t, s, finished, later)

		// Assert
		if kept, err := s.store.HeldPushes(t.Context()); err != nil || len(kept) != 0 {
			t.Errorf("%s: kept %v (%v), want nothing", name, kept, err)
		}
	}
}

func TestAnAppThatReconnectsDoesntLookLikeSomeoneLeaving(t *testing.T) {
	// Arrange
	p := newPeople()
	p.set("before", Place{}, true)
	away := make(chan bool, 1)

	// Act
	go func() { away <- p.waitUntilAway(t.Context(), 200*time.Millisecond) }()
	p.set("before", Place{}, false)
	time.Sleep(20 * time.Millisecond)
	here := p.anyone(200 * time.Millisecond)
	p.set("after", Place{}, true)
	var early bool
	select {
	case <-away:
		early = true
	case <-time.After(400 * time.Millisecond):
	}
	p.set("after", Place{}, false)

	// Assert
	if !here || early {
		t.Errorf("someone was there %v in the gap, and counted as gone %v while reconnected", here, early)
	}
	if !early && !<-away {
		t.Error("they never counted as gone")
	}
}

func TestARequestWaitsAMomentWhileSomeoneIsAtAComputer(t *testing.T) {
	for _, c := range []struct {
		name           string
		there, waiting bool
		atOnce, atLast int
	}{
		{"nobody there", false, true, 2, 2},
		{"left unanswered", true, true, 0, 2},
		{"answered in time", true, false, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Arrange
			s := start(t)
			s.settleDelay = 500 * time.Millisecond
			s.still.Store(c.waiting)
			s.SetAtComputer("mac", Place{}, c.there)

			// Act
			s.SessionNews(sessions.News{SessionID: session, NeedsYou: true, What: "Needs you"})
			time.Sleep(200 * time.Millisecond)
			atOnce := len(s.apple.received())
			s.Wait()

			// Assert
			if atLast := len(s.apple.received()); atOnce != c.atOnce || atLast != c.atLast {
				t.Errorf("%d pushes at once and %d in the end, want %d and %d", atOnce, atLast, c.atOnce, c.atLast)
			}
		})
	}
}

func TestNewerNewsReplacesAPushHeldBack(t *testing.T) {
	// Arrange
	s := start(t)
	s.settleDelay = 100 * time.Millisecond

	// Act
	s.SessionNews(sessions.News{SessionID: session, NeedsYou: true, Watched: true, What: "Needs you"})
	s.SessionNews(sessions.News{SessionID: session, What: "Finished"})
	s.Wait()

	// Assert
	for _, p := range s.apple.received() {
		if kind := p.body["trestle"].(map[string]any)["kind"]; kind != "finished" {
			t.Errorf("pushed %v, want only finished", kind)
		}
	}
	if got := len(s.apple.received()); got != 2 {
		t.Errorf("%d pushes, want one to each device", got)
	}
}

func TestADeadTokenIsForgottenAndABusyServiceIsTriedAgain(t *testing.T) {
	for _, c := range []struct {
		name       string
		answer     func(int, http.ResponseWriter)
		pushes     int
		registered bool
	}{
		{"unregistered", refuse(http.StatusGone, "Unregistered"), 1, false},
		{"bad token", refuse(http.StatusBadRequest, "BadDeviceToken"), 1, false},
		{"wrong key", refuse(http.StatusForbidden, "InvalidProviderToken"), 1, true},
		{"busy", refuse(http.StatusServiceUnavailable, "ServiceUnavailable"), 3, true},
		{"busy once", func(n int, w http.ResponseWriter) {
			if n == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
			}
		}, 2, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Arrange
			s := start(t)
			if _, err := s.store.RemoveDevice(t.Context(), pad); err != nil {
				t.Fatal(err)
			}
			s.apple.answer = c.answer

			// Act
			s.SessionNews(sessions.News{SessionID: session, What: "Finished"})
			s.Wait()

			// Assert
			status, err := s.Status(t.Context(), phone)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(s.apple.received()); got != c.pushes || status.Push.Registered != c.registered {
				t.Errorf("%d pushes and registered %v, want %d and %v", got, status.Push.Registered, c.pushes, c.registered)
			}
		})
	}
}

func TestATokenRegisteredAgainLeavesTheOldPairing(t *testing.T) {
	// Arrange
	s := start(t)

	// Act
	err := s.Register(t.Context(), pad, store.PushToken{Token: phoneToken, Environment: sandbox, Topic: "com.example.Trestle"})
	s.SessionNews(sessions.News{SessionID: session, What: "Finished"})
	s.Wait()

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if got := s.tokens(); len(got) != 1 || got[phoneToken] != 1 {
		t.Errorf("pushes went to %v, want the token once", got)
	}
}

func TestMalformedRegistrationsAndKeysAreRefused(t *testing.T) {
	// Arrange
	s := start(t)
	good := store.PushToken{Token: phoneToken, Environment: production, Topic: "com.example.Trestle"}
	traversal, host, header := good, good, good
	traversal.Token = "../../" + phoneToken
	host.Environment = "https://example.com"
	header.Topic = "com.example\r\nX: y"
	wrongCurve, _ := newKeyText(t, elliptic.P384())

	for name, act := range map[string]func() error{
		"a token with a path":          func() error { return s.Register(t.Context(), phone, traversal) },
		"an environment that's a host": func() error { return s.Register(t.Context(), phone, host) },
		"a topic with a header":        func() error { return s.Register(t.Context(), phone, header) },
		"a key on another curve":       func() error { return s.SetKey(testKeyID, testTeamID, wrongCurve) },
		"text that isn't a key":        func() error { return s.SetKey(testKeyID, testTeamID, "hello") },
		"a malformed key ID":           func() error { return s.SetKey("abc", testTeamID, s.keyText) },
	} {
		// Act
		err := act()

		// Assert
		if invalid := (*InvalidError)(nil); !errors.As(err, &invalid) {
			t.Errorf("%s got %v, want it refused", name, err)
		}
	}
}

func TestTheKeyIsKeptAcrossRestartsAndForgottenWhenRemoved(t *testing.T) {
	// Arrange
	s := start(t)
	restarted := New(t.Context(), s.store, s.keys, "Ivy", s.stillNews, s.Notifier.log)

	// Act
	kept, keptErr := restarted.Status(t.Context(), phone)
	removeErr := restarted.RemoveKey()
	removed, removedErr := restarted.Status(t.Context(), phone)
	testErr := restarted.Test(t.Context(), phone)

	// Assert
	if err := errors.Join(keptErr, removeErr, removedErr); err != nil {
		t.Fatal(err)
	}
	if kept.Push.KeyID == nil || *kept.Push.KeyID != testKeyID || removed.Push.KeyID != nil {
		t.Errorf("the key's ID was %v after a restart and %v once removed", kept.Push.KeyID, removed.Push.KeyID)
	}
	if failed := (*TestError)(nil); !errors.As(testErr, &failed) || failed.Reason != "noKey" {
		t.Errorf("a test without a key got %v", testErr)
	}
}

func TestATestSaysWhyAppleRefusedIt(t *testing.T) {
	// Arrange
	s := start(t)

	// Act
	worked := s.Test(t.Context(), phone)
	s.apple.answer = refuse(http.StatusForbidden, "InvalidProviderToken")
	refused := s.Test(t.Context(), phone)
	local := s.Test(t.Context(), store.LocalDevice)

	// Assert
	if worked != nil {
		t.Errorf("a test Apple took got %v", worked)
	}
	if failed := (*TestError)(nil); !errors.As(refused, &failed) || failed.Reason != "rejected" || failed.Apple != "InvalidProviderToken" {
		t.Errorf("a test Apple refused got %v", refused)
	}
	if failed := (*TestError)(nil); !errors.As(local, &failed) || failed.Reason != "notRegistered" {
		t.Errorf("a test to the runner's own computer got %v", local)
	}
}

func TestNoLogHoldsATokenAKeyOrATitle(t *testing.T) {
	// Arrange
	s := start(t)
	s.Notifier.apple.hosts = map[string]string{production: "http://127.0.0.1:1"}

	// Act
	s.SessionNews(sessions.News{SessionID: session, Title: "Secret title", What: "Finished"})
	s.Wait()
	_ = s.Test(t.Context(), phone)

	// Assert
	log := s.log.String()
	if !strings.Contains(log, "couldn't push a notification") {
		t.Fatalf("the log doesn't say a push failed: %s", log)
	}
	for _, secret := range []string{phoneToken, padToken, "Secret title", "PRIVATE KEY", "bearer", session} {
		if strings.Contains(log, secret) {
			t.Errorf("the log holds %q: %s", secret, log)
		}
	}
}

func TestPushesGoOnlyOverTLS13(t *testing.T) {
	for version, want := range map[uint16]int{tls.VersionTLS12: 0, tls.VersionTLS13: 1} {
		// Arrange
		received := &fakeApple{}
		server := httptest.NewUnstartedServer(received)
		server.EnableHTTP2 = true
		server.TLS = &tls.Config{MinVersion: version, MaxVersion: version}
		server.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
		server.StartTLS()
		a := newApple()
		pool := x509.NewCertPool()
		pool.AddCert(server.Certificate())
		a.client.Transport.(*http.Transport).TLSClientConfig.RootCAs = pool
		a.hosts = map[string]string{production: server.URL}
		text, _ := newKeyText(t, elliptic.P256())
		key, err := ParseKey(testKeyID, testTeamID, text)
		if err != nil {
			t.Fatal(err)
		}

		// Act
		err = a.send(t.Context(), key, store.PushToken{Token: phoneToken, Environment: production, Topic: "com.example.Trestle"}, "c", []byte("{}"), false)

		// Assert
		if got := len(received.received()); got != want || (err == nil) != (want == 1) {
			t.Errorf("over %s, %d pushes arrived with error %v, want %d", tls.VersionName(version), got, err, want)
		}
		a.client.CloseIdleConnections()
		server.Close()
	}
}

func TestAFormOutsideAnySessionPushesItsLineAndFormOnlyWhileUnanswered(t *testing.T) {
	for _, waiting := range []bool{true, false} {
		// Arrange
		s := start(t)
		s.still.Store(waiting)

		// Act
		s.SessionNews(sessions.News{LineID: "claude", FormID: "fm_1", Title: "Claude", NeedsYou: true, What: "Needs you", Watched: true})
		s.Wait()

		// Assert
		pushes := s.apple.received()
		if !waiting {
			if len(pushes) != 0 {
				t.Errorf("an answered form pushed %d times", len(pushes))
			}
			continue
		}
		if len(pushes) != 2 {
			t.Fatalf("%d pushes, want one to each device", len(pushes))
		}
		got, _ := json.Marshal(pushes[0].body)
		want := `{"aps":{"alert":{"body":"Needs you","subtitle":"Ivy","title":"Claude"},"sound":"default"},` +
			`"trestle":{"deviceId":"` + pushes[0].body["trestle"].(map[string]any)["deviceId"].(string) + `","formId":"fm_1","kind":"needsYou","lineId":"claude"}}`
		if string(got) != want {
			t.Errorf("payload %s, want %s", got, want)
		}
	}
}

func TestAnAppAndATerminalShowAnAlertOnce(t *testing.T) {
	app, terminal := Place{DeviceID: "app"}, Place{DeviceID: "terminal", IsTerminal: true}
	for _, c := range []struct {
		name string
		// does is what happens at each, in order.
		does                              func(s *setup)
		reading                           string
		wantApp, wantTerminal, isFinished bool
	}{
		{name: "nobody was at either", wantTerminal: true},
		{name: "someone is at the app", does: func(s *setup) { s.SetAtComputer("app", app, true) }, wantApp: true},
		{name: "someone is at both", does: func(s *setup) {
			s.SetAtComputer("app", app, true)
			s.SetAtComputer("terminal", terminal, true)
		}, wantApp: true},
		{name: "someone is at the terminal, reading it", does: func(s *setup) {
			s.SetAtComputer("app", app, true)
			s.SetAtComputer("terminal", terminal, true)
		}, reading: "terminal"},
		{name: "the terminal was used last", does: func(s *setup) {
			s.SetAtComputer("app", app, true)
			s.SetAtComputer("app", app, false)
			s.SetAtComputer("terminal", terminal, true)
			s.SetAtComputer("terminal", terminal, false)
		}, wantTerminal: true},
		{name: "the app was used last", does: func(s *setup) {
			s.SetAtComputer("terminal", terminal, true)
			s.SetAtComputer("app", app, true)
			s.SetAtComputer("terminal", terminal, false)
			s.SetAtComputer("app", app, false)
		}, wantApp: true},
		{name: "the app someone is at doesn't want it", does: func(s *setup) {
			s.SetAtComputer("app", app, true)
			off := false
			if err := s.Choose(t.Context(), "app", store.ChoiceChanges{Finished: &off}); err != nil {
				t.Fatal(err)
			}
		}, isFinished: true, wantTerminal: true},
		{name: "the terminal closed", does: func(s *setup) {
			s.SetAtComputer("terminal", terminal, true)
			s.Disconnected("terminal")
		}, wantApp: true, wantTerminal: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Arrange
			s := start(t)
			s.SetAtComputer("app", app, false)
			s.SetAtComputer("terminal", terminal, false)
			if c.does != nil {
				c.does(s)
			}
			isReading := func(connection any) bool { return connection == c.reading }

			// Act
			byApp, appErr := s.ShouldShow(t.Context(), "app", app, !c.isFinished, isReading)
			byTerminal, terminalErr := s.ShouldShow(t.Context(), "terminal", terminal, !c.isFinished, isReading)

			// Assert
			if appErr != nil || terminalErr != nil || byApp != c.wantApp || byTerminal != c.wantTerminal {
				t.Errorf("the app shows it %v and the terminal %v, want %v and %v (%v, %v)", byApp, byTerminal, c.wantApp, c.wantTerminal, appErr, terminalErr)
			}
		})
	}
}

func TestOnlyTheTerminalUsedLastShowsAnAlertAndEveryAppDoes(t *testing.T) {
	// Arrange
	s := start(t)
	for _, name := range []string{"first", "second"} {
		s.SetAtComputer(name, Place{DeviceID: "terminals", IsTerminal: true}, true)
	}
	apps := start(t)
	apps.SetAtComputer("mac", Place{DeviceID: "mac"}, true)
	apps.SetAtComputer("linux", Place{DeviceID: "linux"}, false)
	shows := func(s *setup, connection string, place Place) bool {
		show, err := s.ShouldShow(t.Context(), connection, place, true, func(any) bool { return false })
		if err != nil {
			t.Fatal(err)
		}
		return show
	}

	// Act
	first := shows(s, "first", Place{DeviceID: "terminals", IsTerminal: true})
	second := shows(s, "second", Place{DeviceID: "terminals", IsTerminal: true})
	mac, linux := shows(apps, "mac", Place{DeviceID: "mac"}), shows(apps, "linux", Place{DeviceID: "linux"})

	// Assert
	if first || !second {
		t.Errorf("the first terminal shows it %v and the second %v, want only the second", first, second)
	}
	if !mac || !linux {
		t.Errorf("the Mac shows it %v and Linux %v, want both", mac, linux)
	}
}
