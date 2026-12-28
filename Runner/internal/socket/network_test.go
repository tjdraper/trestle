package socket

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/authentication"
	"github.com/tjdraper/trestle/Runner/internal/pairing"
	"github.com/tjdraper/trestle/Runner/internal/settings"
	"github.com/tjdraper/trestle/Runner/internal/store"
	"github.com/tjdraper/trestle/Runner/internal/tlsidentity"
)

const helloInteractive = `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"protocolVersion":1,"features":[],"client":{"name":"test","version":"0","platform":"macOS"},"interactive":true}}`

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type networkFixture struct {
	path    string
	address string
	keyHash string
	pin     [32]byte
	windows *testClock
	network *Network
	server  *Server
	// askPerson is what the person at the runner's computer answers.
	askPerson func() error
	// passwordsChecked counts the passwords given to the account's check, whose one right
	// password is "right".
	passwordsChecked atomic.Int32
}

// startNetwork serves a runner with its network on a free loopback port. With listen false, it
// listens on no address, as a runner nobody has set up.
func startNetwork(t *testing.T, listen bool) *networkFixture {
	t.Helper()
	f := startNetworkWith(t, listen, func(*Server) {})
	if listen {
		waitUntil(t, func() bool { return f.reachable() })
	}
	return f
}

func startNetworkWith(t *testing.T, listen bool, configure func(*Server)) *networkFixture {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "trestle.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	keeper, err := settings.Load(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	port := freePort(t)
	changes := map[string]json.RawMessage{"listenPort": json.RawMessage(strconv.Itoa(port))}
	if listen {
		changes["listenAddresses"] = json.RawMessage(`["127.0.0.1"]`)
	}
	if _, err := keeper.Update(ctx, changes); err != nil {
		t.Fatal(err)
	}
	identity, err := tlsidentity.Load(tlsidentity.FileStore{Path: filepath.Join(t.TempDir(), "identity.key")})
	if err != nil {
		t.Fatal(err)
	}
	keyHash := tlsidentity.EncodeKeyHash(identity.KeyHash)
	f := &networkFixture{
		address: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), keyHash: keyHash, pin: identity.KeyHash,
		windows: &testClock{t: time.Now()}, askPerson: func() error { return nil },
	}
	f.network = &Network{
		Identity:  identity,
		Auth:      authentication.New(db, keyHash, authentication.NewLimiter(time.Now), time.Now),
		Windows:   pairing.NewWindows(f.windows.now),
		Store:     db,
		AskPerson: func(context.Context, string) error { return f.askPerson() },
		CheckPassword: func(_ context.Context, password string) error {
			f.passwordsChecked.Add(1)
			if password != "right" {
				return pairing.ErrWrongPassword
			}
			return nil
		},
		Now: time.Now,
	}
	f.path, _ = start(t, func(s *Server) {
		s.Settings = keeper
		s.Network = f.network
		f.server = s
		configure(s)
	})
	return f
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	for range 100 {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timed out waiting")
}

func (f *networkFixture) reachable() bool {
	c, err := (&net.Dialer{Timeout: time.Second}).DialContext(context.Background(), "tcp", f.address)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func (f *networkFixture) dialTLS(t *testing.T) net.Conn {
	t.Helper()
	d := &tls.Dialer{Config: tlsidentity.ClientConfig(f.pin)}
	c, err := d.DialContext(t.Context(), "tcp", f.address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	return c
}

func call(t *testing.T, c net.Conn, id int, method string, params any) map[string]any {
	t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	send(t, c, string(body))
	return receive(t, c)
}

func result(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	r, ok := m["result"].(map[string]any)
	if !ok {
		t.Fatalf("got %v, want a result", m)
	}
	return r
}

// openWindow opens a pairing window from an interactive client on the runner's computer, and
// returns that client's connection and the window's code.
func (f *networkFixture) openWindow(t *testing.T) (net.Conn, pairing.Code) {
	t.Helper()
	mac := dial(t, f.path)
	send(t, mac, helloInteractive)
	receive(t, mac)
	opened := result(t, call(t, mac, 2, "pairing/open", map[string]any{"byPerson": true, "presence": map[string]string{"kind": "runner"}}))
	code, err := pairing.ParseCode(opened["code"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return mac, code
}

type device struct {
	id       string
	key      *ecdsa.PrivateKey
	presence *ecdsa.PrivateKey
}

func newKey(t *testing.T) (*ecdsa.PrivateKey, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := key.PublicKey.Bytes()
	return key, base64.StdEncoding.EncodeToString(raw)
}

func (f *networkFixture) pairWith(t *testing.T, token string) (device, map[string]any) {
	t.Helper()
	return f.pairAs(t, token, "cli")
}

// pairAs pairs a device that says it's of kind.
func (f *networkFixture) pairAs(t *testing.T, token, kind string) (device, map[string]any) {
	t.Helper()
	key, public := newKey(t)
	presence, presencePublic := newKey(t)
	c := f.dialTLS(t)
	send(t, c, helloInteractive)
	receive(t, c)
	answer := call(t, c, 2, "pairing/pair", map[string]any{
		"token": token, "device": map[string]string{"name": "Laptop", "kind": kind, "platform": "Linux"},
		"publicKey": public, "presenceKey": presencePublic,
	})
	paired, _ := answer["result"].(map[string]any)
	id, _ := paired["deviceId"].(string)
	return device{id: id, key: key, presence: presence}, answer
}

func (f *networkFixture) sign(t *testing.T, key *ecdsa.PrivateKey, first string, rest ...string) string {
	t.Helper()
	digest := sha256.Sum256(authentication.SignedMessage(first, f.keyHash, rest...))
	sig, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(sig)
}

// signIn connects over TLS and signs in as d, returning the connection and the answer.
func (f *networkFixture) signIn(t *testing.T, d device) (net.Conn, map[string]any) {
	t.Helper()
	return f.signInReporting(t, d, nil)
}

// signInReporting signs in as d, reporting app as the build it runs when it isn't nil.
func (f *networkFixture) signInReporting(t *testing.T, d device, app any) (net.Conn, map[string]any) {
	t.Helper()
	c := f.dialTLS(t)
	send(t, c, helloInteractive)
	receive(t, c)
	challenge := result(t, call(t, c, 2, "auth/challenge", map[string]string{"deviceId": d.id, "purpose": "signIn"}))
	params := map[string]any{
		"deviceId": d.id, "challengeId": challenge["challengeId"].(string),
		"signature": f.sign(t, d.key, "trestle-sign-in-v1", d.id, challenge["nonce"].(string)),
	}
	if app != nil {
		params["app"] = app
	}
	return c, call(t, c, 3, "auth/signIn", params)
}

func TestUnauthenticatedTLSConnectionReachesOnlyTheSignInMethods(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	c := f.dialTLS(t)

	// Act
	helloAnswer := result(t, call(t, c, 1, "hello", json.RawMessage(`{"protocolVersion":1,"interactive":true}`)))
	health := call(t, c, 2, "health", struct{}{})
	refused := map[string]map[string]any{}
	for i, method := range []string{"sessions/list", "runner/status", "ping", "devices/list", "devices/revoke", "pairing/open", "permission/answer", "settings/update", "made/up"} {
		refused[method] = call(t, c, 10+i, method, json.RawMessage(`{"byPerson":true,"settings":{"listenAddresses":["all"]}}`))
	}
	presence := call(t, c, 30, "auth/challenge", map[string]string{"deviceId": "d_x", "purpose": "presence"})
	pairNoWindow := call(t, c, 31, "pairing/pair", map[string]any{"token": "pt_guessed"})
	var guesses []map[string]any
	for i := range 4 {
		guesses = append(guesses, call(t, c, 40+i, "auth/token", map[string]string{"deviceId": "d_x", "token": "t_guessed"}))
	}
	locked := call(t, c, 50, "auth/signIn", map[string]string{"deviceId": "d_x", "challengeId": "c_x", "signature": "AA=="})

	// Assert
	if helloAnswer["signedIn"] != false || helloAnswer["runner"] != nil {
		t.Errorf("hello answered %v, want signedIn false and no runner", helloAnswer)
	}
	if health["result"] == nil {
		t.Errorf("health answered %v", health)
	}
	for method, answer := range refused {
		if errorCode(answer) != 1001 {
			t.Errorf("%s before signing in got %v, want unauthenticated", method, answer)
		}
	}
	if errorCode(presence) != 1001 {
		t.Errorf("a presence challenge before signing in got %v, want unauthenticated", presence)
	}
	if errorCode(pairNoWindow) != 1005 {
		t.Errorf("pairing with no window open got %v, want pairingRefused", pairNoWindow)
	}
	for _, g := range guesses {
		if errorCode(g) != 1002 {
			t.Errorf("a guessed token got %v, want signInFailed", g)
		}
	}
	if errorCode(locked) != 1003 {
		t.Errorf("the sixth failure got %v, want rateLimited", locked)
	}
}

func TestOversizedMessageBeforeSignInClosesWithoutReading(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	c := f.dialTLS(t)
	send(t, c, helloInteractive)
	receive(t, c)
	var prefix [4]byte
	binary.BigEndian.PutUint32(prefix[:], 64<<10+1)

	// Act
	if _, err := c.Write(prefix[:]); err != nil {
		t.Fatal(err)
	}

	// Assert
	assertClosedWithoutAnswer(t, c)
}

func TestConnectionThatDoesNotSignInIsClosed(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	f.server.signInTimeout = 200 * time.Millisecond
	c := f.dialTLS(t)

	// Act
	send(t, c, helloInteractive)
	receive(t, c)

	// Assert
	assertClosedWithoutAnswer(t, c)
}

func TestDevicePairsSignsInAndIsClosedWhenRevoked(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	mac, code := f.openWindow(t)

	// Act
	laptop, paired := f.pairWith(t, code.Token)
	completed := receive(t, mac)
	c, signedIn := f.signIn(t, laptop)
	devices := result(t, call(t, c, 4, "devices/list", struct{}{}))
	token := result(t, signedIn)["token"].(string)
	revoked := call(t, mac, 3, "devices/revoke", map[string]string{"deviceId": laptop.id})
	closing := receive(t, c)
	_, again := f.signIn(t, laptop)
	withToken := f.dialTLS(t)
	send(t, withToken, helloInteractive)
	receive(t, withToken)
	tokenAgain := call(t, withToken, 2, "auth/token", map[string]string{"deviceId": laptop.id, "token": token})

	// Assert
	if code.KeyHash != f.keyHash || len(code.Addresses) != 1 || code.Addresses[0] != f.address || code.Name != "Ivy" {
		t.Errorf("the code carries %+v", code)
	}
	if result(t, paired)["runner"].(map[string]any)["name"] != "Ivy" {
		t.Errorf("pairing answered %v", paired)
	}
	if completed["method"] != "pairing/completed" {
		t.Errorf("the opener got %v, want pairing/completed", completed)
	}
	list := devices["devices"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["current"] != true || list[0].(map[string]any)["kind"] != "cli" {
		t.Errorf("devices/list answered %v", devices)
	}
	if revoked["result"] == nil {
		t.Errorf("devices/revoke answered %v", revoked)
	}
	if closing["method"] != "connection/closing" || closing["params"].(map[string]any)["reason"] != "revoked" {
		t.Errorf("the revoked device got %v, want connection/closing revoked", closing)
	}
	assertClosedWithoutAnswer(t, c)
	if errorCode(again) != 1002 || errorCode(tokenAgain) != 1002 {
		t.Errorf("after revoking, signing in got %v and its token %v, want signInFailed", again, tokenAgain)
	}
}

func TestASignInRecordsTheBuildTheDeviceRunsAndLeavesOutOneItCantRead(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	_, code := f.openWindow(t)
	phone, _ := f.pairAs(t, code.Token, "app")
	build := map[string]any{"version": "2026.3", "build": "11", "expiresAt": "2027-03-01T12:00:00Z"}
	unreadable := map[string]any{"version": "2026.3\n", "build": "12", "expiresAt": "2027-03-01T12:00:00Z"}
	badDate := map[string]any{"version": "2026.3", "build": "12", "expiresAt": "next March"}

	// Act
	reported, signedIn := f.signInReporting(t, phone, build)
	listed := result(t, call(t, reported, 4, "devices/list", struct{}{}))
	var refusedLists []map[string]any
	var refusedSignIns []map[string]any
	for _, app := range []map[string]any{unreadable, badDate} {
		c, answer := f.signInReporting(t, phone, app)
		refusedSignIns = append(refusedSignIns, answer)
		refusedLists = append(refusedLists, result(t, call(t, c, 4, "devices/list", struct{}{})))
	}

	// Assert
	result(t, signedIn)
	app, _ := listed["devices"].([]any)[0].(map[string]any)["app"].(map[string]any)
	if app["version"] != "2026.3" || app["build"] != "11" || app["expiresAt"] != "2027-03-01T12:00:00Z" {
		t.Errorf("devices/list gave the build %v", app)
	}
	for i, answer := range refusedSignIns {
		result(t, answer)
		if app, ok := refusedLists[i]["devices"].([]any)[0].(map[string]any)["app"]; ok {
			t.Errorf("after reporting a build it can't read, the device's build is %v, want none", app)
		}
	}
}

func TestPairingCodeWorksOnceAndNotAfterItExpires(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	_, used := f.openWindow(t)
	if _, first := f.pairWith(t, used.Token); first["result"] == nil {
		t.Fatalf("the first pairing failed: %v", first)
	}
	_, expired := f.openWindow(t)

	// Act
	_, reused := f.pairWith(t, used.Token)
	f.windows.advance(pairing.Lifetime)
	_, late := f.pairWith(t, expired.Token)

	// Assert
	if errorCode(reused) != 1005 || errorCode(late) != 1005 {
		t.Errorf("a used code got %v and an expired one %v, want pairingRefused", reused, late)
	}
}

func TestPairingWindowNeedsAPersonThere(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	asked := 0
	f.askPerson = func() error {
		asked++
		return pairing.ErrNobodyConfirmed
	}
	agent := dial(t, f.path)
	send(t, agent, hello)
	receive(t, agent)
	person := dial(t, f.path)
	send(t, person, helloInteractive)
	receive(t, person)
	runnerPresence := map[string]string{"kind": "runner"}

	// Act
	nonInteractive := call(t, agent, 2, "pairing/open", map[string]any{"byPerson": true, "presence": runnerPresence})
	notByPerson := call(t, person, 2, "pairing/open", map[string]any{"byPerson": false, "presence": runnerPresence})
	askedBefore := asked
	nobodyConfirmed := call(t, person, 3, "pairing/open", map[string]any{"byPerson": true, "presence": runnerPresence})

	// Assert
	for name, answer := range map[string]map[string]any{"non-interactive": nonInteractive, "not by a person": notByPerson, "nobody confirmed": nobodyConfirmed} {
		if errorCode(answer) != 1004 {
			t.Errorf("%s got %v, want needsPerson", name, answer)
		}
	}
	if askedBefore != 0 || asked != 1 {
		t.Errorf("asked the person %d times before and %d after, want 0 and 1", askedBefore, asked)
	}
}

func TestPairingWindowWithTheAccountPassword(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	_, code := f.openWindow(t)
	laptop, _ := f.pairWith(t, code.Token)
	overTLS, _ := f.signIn(t, laptop)
	local := dial(t, f.path)
	send(t, local, helloInteractive)
	receive(t, local)
	open := func(c net.Conn, id int, password string) map[string]any {
		return call(t, c, id, "pairing/open", map[string]any{"byPerson": true, "presence": map[string]string{"kind": "password", "password": password}})
	}

	// Act
	fromTLS := open(overTLS, 10, "right")
	checkedFromTLS := f.passwordsChecked.Load()
	right := open(local, 20, "right")
	var wrong []map[string]any
	for i := range 5 {
		wrong = append(wrong, open(local, 30+i, "wrong"))
	}
	checkedBeforeLockout := f.passwordsChecked.Load()
	lockedOut := open(local, 40, "right")

	// Assert
	if errorCode(fromTLS) != 1004 || checkedFromTLS != 0 {
		t.Errorf("a password over TLS got %v after %d checks, want needsPerson without checking", fromTLS, checkedFromTLS)
	}
	if right["result"] == nil {
		t.Errorf("the right password got %v, want a window", right)
	}
	for i, w := range wrong {
		if errorCode(w) != 1002 {
			t.Errorf("wrong password %d got %v, want signInFailed", i+1, w)
		}
	}
	if errorCode(lockedOut) != 1003 || f.passwordsChecked.Load() != checkedBeforeLockout {
		t.Errorf("the right password after 5 wrong ones got %v, want rateLimited without checking it", lockedOut)
	}
}

func TestPairedDeviceOpensAWindowOnlyWithItsPresenceKey(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	_, code := f.openWindow(t)
	phone, _ := f.pairWith(t, code.Token)
	c, _ := f.signIn(t, phone)
	open := func(id int, key *ecdsa.PrivateKey, presence map[string]string) map[string]any {
		challenge := result(t, call(t, c, id, "auth/challenge", map[string]string{"deviceId": phone.id, "purpose": "presence"}))
		if presence == nil {
			presence = map[string]string{"kind": "deviceKey", "challengeId": challenge["challengeId"].(string),
				"signature": f.sign(t, key, "trestle-presence-v1", phone.id, challenge["nonce"].(string), "pairing/open")}
		}
		return call(t, c, id+1, "pairing/open", map[string]any{"byPerson": true, "presence": presence})
	}

	// Act
	withSignInKey := open(10, phone.key, nil)
	askingTheRunner := open(20, nil, map[string]string{"kind": "runner"})
	withPresenceKey := open(30, phone.presence, nil)

	// Assert
	if errorCode(withSignInKey) != 1002 {
		t.Errorf("a proof signed with the sign-in key got %v, want signInFailed", withSignInKey)
	}
	if errorCode(askingTheRunner) != 1004 {
		t.Errorf("asking the runner's computer over TLS got %v, want needsPerson", askingTheRunner)
	}
	if withPresenceKey["result"] == nil {
		t.Errorf("a good presence proof got %v, want a window", withPresenceKey)
	}
}

func TestConnectionIsClosedWhenItsTokenExpires(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	_, code := f.openWindow(t)
	laptop, _ := f.pairWith(t, code.Token)
	f.network.Now = func() time.Time { return time.Now().Add(authentication.TokenLifetime - 200*time.Millisecond) }

	// Act
	c, _ := f.signIn(t, laptop)
	closing := receive(t, c)

	// Assert
	if closing["method"] != "connection/closing" || closing["params"].(map[string]any)["reason"] != "tokenExpired" {
		t.Errorf("got %v, want connection/closing tokenExpired", closing)
	}
}

func TestListensOnlyOnTheAddressesChosen(t *testing.T) {
	// Arrange
	f := startNetwork(t, false)
	mac := dial(t, f.path)
	send(t, mac, helloInteractive)
	receive(t, mac)
	time.Sleep(100 * time.Millisecond)
	before := f.reachable()
	noAddress := call(t, mac, 2, "pairing/open", map[string]any{"byPerson": true, "presence": map[string]string{"kind": "runner"}})

	// Act
	chosen := call(t, mac, 3, "settings/update", map[string]any{"settings": map[string]any{"listenAddresses": []string{"127.0.0.1"}}})
	receive(t, mac)
	waitUntil(t, f.reachable)
	call(t, mac, 4, "settings/update", map[string]any{"settings": map[string]any{"listenAddresses": []string{}}})

	// Assert
	if before {
		t.Error("the runner listened before an address was chosen")
	}
	if errorCode(noAddress) != -32602 {
		t.Errorf("a pairing window with no address got %v, want invalid params", noAddress)
	}
	if chosen["error"] != nil {
		t.Errorf("choosing an address got %v", chosen)
	}
	waitUntil(t, func() bool { return !f.reachable() })
}

func TestTooManyConnectionsThatHaveNotSignedInFromOneHost(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	// Checking that the runner listens opened connections of its own, which have to be let go.
	waitUntil(t, func() bool {
		f.server.mu.Lock()
		defer f.server.mu.Unlock()
		return len(f.server.unauthenticated) == 0
	})
	for range maxUnauthenticatedPerHost {
		f.dialTLS(t)
	}

	// Act
	d := &tls.Dialer{Config: tlsidentity.ClientConfig(f.pin)}
	_, err := d.DialContext(t.Context(), "tcp", f.address)

	// Assert
	if err == nil {
		t.Error("a ninth connection that hasn't signed in got through the handshake")
	}
}

// ask sends a request and returns its answer, past any notifications that come first.
func ask(t *testing.T, c net.Conn, id int, method string, params any) map[string]any {
	t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	send(t, c, string(body))
	return receiveUntil(t, c, isAnswerTo(float64(id)))
}

func TestRunnersPairOnlyWhenAllowedAndNeverActForAPerson(t *testing.T) {
	// Arrange
	f := startNetwork(t, true)
	mac := dial(t, f.path)
	send(t, mac, helloInteractive)
	receive(t, mac)
	agent := dial(t, f.path)
	send(t, agent, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"protocolVersion":1,"features":[],"client":{"name":"agent","version":"0","platform":"macOS"},"interactive":false}}`)
	receive(t, agent)
	presence := map[string]string{"kind": "runner"}
	allow := func(on bool) map[string]any {
		return map[string]any{"settings": map[string]bool{"allowRunners": on}, "byPerson": true}
	}

	// Act
	windowWhileOff := ask(t, mac, 2, "pairing/open", map[string]any{"byPerson": true, "forRunner": true, "presence": presence})
	allowedByAgent := ask(t, agent, 2, "settings/update", allow(true))
	allowedWithoutSaying := ask(t, mac, 3, "settings/update", map[string]any{"settings": map[string]bool{"allowRunners": true}})
	allowed := ask(t, mac, 4, "settings/update", allow(true))
	deviceWindow := result(t, ask(t, mac, 5, "pairing/open", map[string]any{"byPerson": true, "presence": presence}))
	deviceCode, _ := pairing.ParseCode(deviceWindow["code"].(string))
	_, claimsRunner := f.pairAs(t, deviceCode.Token, "runner")
	runnerWindow := result(t, ask(t, mac, 6, "pairing/open", map[string]any{"byPerson": true, "forRunner": true, "presence": presence}))
	runnerCode, _ := pairing.ParseCode(runnerWindow["code"].(string))
	clu, _ := f.pairAs(t, runnerCode.Token, "cli")
	conn, signedIn := f.signIn(t, clu)
	listed := ask(t, conn, 4, "devices/list", nil)
	settingsFromRunner := ask(t, conn, 5, "settings/update", map[string]any{"settings": map[string]int{"closeIdleSessionsAfter": 60}, "byPerson": true})
	revokeFromRunner := ask(t, conn, 6, "devices/revoke", map[string]string{"deviceId": clu.id})
	relayFromRunner := ask(t, conn, 7, "runners/relay", map[string]string{"name": "Ivy"})
	restartFromRunner := ask(t, conn, 8, "runner/restart", nil)
	updateFromRunner := ask(t, conn, 9, "line/harness/update", map[string]any{"lineId": "claude", "byPerson": true})
	setKeyFromRunner := ask(t, conn, 10, "notifications/setKey", map[string]string{"keyId": "ABC123DEFG", "teamId": "TEAM123456", "key": ""})
	removeKeyFromRunner := ask(t, conn, 11, "notifications/removeKey", nil)
	importsOverTLS := map[string]map[string]any{}
	for i, method := range []string{"imports/list", "import/start", "import/append", "import/finish"} {
		importsOverTLS[method] = ask(t, conn, 12+i, method, map[string]any{"source": "amp"})
	}
	disallowed := ask(t, mac, 7, "settings/update", allow(false))
	closing := receiveUntil(t, conn, isMethod("connection/closing"))
	_, afterDisallowing := f.signIn(t, clu)

	// Assert
	if errorCode(windowWhileOff) != -32602 {
		t.Errorf("a window for a runner while runners aren't allowed got %v", windowWhileOff)
	}
	for name, m := range map[string]map[string]any{"a client no person is at": allowedByAgent, "a client that didn't say a person chose it": allowedWithoutSaying} {
		if errorCode(m) != codeNeedsPerson {
			t.Errorf("allowing runners from %s got %v, want needsPerson", name, m)
		}
	}
	if result(t, allowed)["settings"].(map[string]any)["allowRunners"] != true {
		t.Fatalf("allowing runners by a person got %v", allowed)
	}
	if errorCode(claimsRunner) != -32602 {
		t.Errorf("a device saying it's a runner through a window for devices got %v, want it refused", claimsRunner)
	}
	if signedIn["error"] != nil {
		t.Fatalf("the runner's sign-in got %v", signedIn)
	}
	devices := result(t, listed)["devices"].([]any)
	if kind := devices[len(devices)-1].(map[string]any)["kind"]; kind != "runner" {
		t.Errorf("a device that paired through a window for a runner, saying it's a cli, is a %v", kind)
	}
	for name, m := range map[string]map[string]any{
		"settings/update": settingsFromRunner, "devices/revoke": revokeFromRunner,
		"runner/restart": restartFromRunner, "line/harness/update": updateFromRunner,
		"notifications/setKey": setKeyFromRunner, "notifications/removeKey": removeKeyFromRunner,
	} {
		if errorCode(m) != codeNeedsPerson {
			t.Errorf("%s from a runner got %v, want needsPerson", name, m)
		}
	}
	if errorCode(relayFromRunner) != -32600 {
		t.Errorf("relaying over TLS got %v, want it refused", relayFromRunner)
	}
	for method, m := range importsOverTLS {
		if errorCode(m) != -32600 {
			t.Errorf("%s over TLS got %v, want it refused", method, m)
		}
	}
	if disallowed["error"] != nil || closing["params"].(map[string]any)["reason"] != "runnersNotAllowed" {
		t.Errorf("turning runners off got %v, and the runner's connection was told %v", disallowed, closing)
	}
	if errorCode(afterDisallowing) != codeSignInFailed {
		t.Errorf("a runner signing in while runners aren't allowed got %v", afterDisallowing)
	}
}
