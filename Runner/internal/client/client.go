// Package client is a Go client of the Trestle protocol (Protocol/spec.md), which the CLI and the
// TUI use to reach a runner, the same as any other client.
package client

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/authentication"
	"github.com/tjdraper/trestle/Runner/internal/protocol"
	"github.com/tjdraper/trestle/Runner/internal/tlsidentity"
)

// AppBuild is the build of the app a device runs, as it reports it when it signs in (spec §4).
type AppBuild struct {
	Version string `json:"version"`
	Build   string `json:"build"`
}

// Hello is what the client says about itself when it connects (spec §3).
type Hello struct {
	Name     string
	Version  string
	Platform string
	// Interactive is false when no person can answer at this client.
	Interactive bool
	// App is the app's build, for a client that signs in as the app, since the runner keeps the last
	// one each device names.
	App *AppBuild
	// Features are the additions to the protocol's version the client handles, such as pieces.
	Features []string
}

// Runner names the runner a client connected to.
type Runner struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// KeyHash is the runner's key hash in base64: over TLS the one the connection is pinned to,
	// and on the Unix socket the one the runner reports.
	KeyHash string `json:"keyHash,omitempty"`
}

// Error is a protocol error a runner answered with (spec §14), or one the client refuses with
// itself, such as needsPerson without a terminal.
type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string { return e.Message }

// Notification is a message the runner sent without being asked.
type Notification struct {
	Method string
	Params json.RawMessage
}

// ErrClosed is returned once the connection has closed.
var ErrClosed = errors.New("client: the connection closed")

// Client is one connection to a runner.
type Client struct {
	conn net.Conn
	// pin is the runner's key hash over TLS, which a device signs into.
	pin [32]byte
	app *AppBuild
	// done is closed once the connection has closed.
	done chan struct{}

	writeMu sync.Mutex

	mu      sync.Mutex
	runner  Runner
	nextID  int
	calls   map[string]chan response
	queue   []Notification
	queued  chan struct{}
	readErr error
	// closingReason is why the runner said it closed the connection, in connection/closing.
	closingReason string
	// forward takes every message that isn't an answer to one of this client's calls, once the
	// connection is relayed for another client (spec §12).
	forward func(body []byte)
}

type response struct {
	Result json.RawMessage `json:"result"`
	Error  *Error          `json:"error"`
}

// Dial connects to the runner's Unix socket and says hello.
func Dial(ctx context.Context, socketPath string, hello Hello) (*Client, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("client: connecting to the runner: %w", err)
	}
	return start(ctx, conn, hello)
}

// dialTimeout is how long reaching a runner over the network can take before giving up.
const dialTimeout = 10 * time.Second

// ErrUnreachable is returned when none of a runner's addresses answered.
var ErrUnreachable = errors.New("client: the runner didn't answer at any of its addresses")

// DialTLS connects over TLS 1.3 to whichever of the runner's addresses answers first with the
// pinned key, and says hello. The connection hasn't signed in yet. A runner that shows another key
// is refused before anything is sent, with tlsidentity.ErrWrongKey.
func DialTLS(ctx context.Context, addresses []string, pin [32]byte, hello Hello) (*Client, error) {
	conn, err := dialFirst(ctx, addresses, pin)
	if err != nil {
		return nil, err
	}
	c, err := start(ctx, conn, hello)
	if err != nil {
		return nil, err
	}
	c.pin = pin
	return c, nil
}

// dialFirst tries every address at once, since a runner's LAN address answers only on its LAN and
// its Tailscale address only while Tailscale is up, and keeps the first that answers.
func dialFirst(ctx context.Context, addresses []string, pin [32]byte) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	type attempt struct {
		conn net.Conn
		err  error
	}
	attempts := make(chan attempt, len(addresses))
	for _, address := range addresses {
		go func() {
			d := &tls.Dialer{Config: tlsidentity.ClientConfig(pin)}
			conn, err := d.DialContext(ctx, "tcp", address)
			attempts <- attempt{conn, err}
		}()
	}
	var won net.Conn
	wrongKey := false
	for range addresses {
		a := <-attempts
		switch {
		case a.err != nil:
			wrongKey = wrongKey || errors.Is(a.err, tlsidentity.ErrWrongKey)
		case won == nil:
			won = a.conn
			cancel()
		default:
			_ = a.conn.Close()
		}
	}
	switch {
	case won != nil:
		return won, nil
	case wrongKey:
		return nil, tlsidentity.ErrWrongKey
	default:
		return nil, ErrUnreachable
	}
}

const codeUnsupportedVersion = 1000

// VersionError is a runner whose versions of the protocol don't include this client's.
type VersionError struct{ RunnerIsNewer bool }

func (e VersionError) Error() string {
	if e.RunnerIsNewer {
		return "the runner is newer than this copy of Trestle; update Trestle on this computer"
	}
	return "the runner is too old for this copy of Trestle; update Trestle on its computer"
}

func start(ctx context.Context, conn net.Conn, hello Hello) (*Client, error) {
	c := &Client{conn: conn, done: make(chan struct{}), calls: map[string]chan response{}, queued: make(chan struct{}, 1)}
	go c.read()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	var answer struct {
		ProtocolVersion int    `json:"protocolVersion"`
		Runner          Runner `json:"runner"`
	}
	err := c.Call(ctx, "hello", map[string]any{
		"protocolVersion": 1,
		"features":        append([]string{}, hello.Features...),
		"client":          map[string]string{"name": hello.Name, "version": hello.Version, "platform": hello.Platform},
		"interactive":     hello.Interactive,
	}, &answer)
	var refused *Error
	switch {
	case err == nil && answer.ProtocolVersion != 1:
		err = VersionError{RunnerIsNewer: answer.ProtocolVersion > 1}
	case errors.As(err, &refused) && refused.Code == codeUnsupportedVersion:
		// Only a runner too new for this client refuses its version.
		err = VersionError{RunnerIsNewer: true}
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	c.runner, c.app = answer.Runner, hello.App
	return c, nil
}

// How often a signed-in connection pings the runner, which closes one it hasn't heard from in 90
// seconds, and how long before its token expires it signs in again (spec §4 and §13).
const (
	pingEvery   = 30 * time.Second
	renewBefore = 5 * time.Minute
)

// SignIn signs a TLS connection in as a paired device, then keeps it alive and signed in for as
// long as it's open.
func (c *Client) SignIn(ctx context.Context, deviceID string, key crypto.Signer) error {
	expires, err := c.signIn(ctx, deviceID, key)
	if err != nil {
		return err
	}
	go c.keepAlive(deviceID, key, expires) //nolint:gosec // G118: it lasts as long as the connection, not the call that signed in.
	return nil
}

// sign answers a challenge, with a key that belongs to the device.
func (c *Client) sign(ctx context.Context, deviceID, purpose, first string, key crypto.Signer, last ...string) (challengeID, signature string, err error) {
	var challenge struct {
		ChallengeID string `json:"challengeId"`
		Nonce       string `json:"nonce"`
	}
	if err := c.Call(ctx, "auth/challenge", map[string]string{"deviceId": deviceID, "purpose": purpose}, &challenge); err != nil {
		return "", "", err
	}
	message := authentication.SignedMessage(first, tlsidentity.EncodeKeyHash(c.pin), append([]string{deviceID, challenge.Nonce}, last...)...)
	signed, err := crypto.SignMessage(key, rand.Reader, message, crypto.SHA256)
	return challenge.ChallengeID, base64.StdEncoding.EncodeToString(signed), err
}

// Presence is the proof that a person is there to open a pairing window, signed with the device's
// presence key (spec §5).
func (c *Client) Presence(ctx context.Context, deviceID string, key crypto.Signer) (map[string]string, error) {
	challengeID, signature, err := c.sign(ctx, deviceID, authentication.PurposePresence, "trestle-presence-v1", key, "pairing/open")
	if err != nil {
		return nil, err
	}
	return map[string]string{"kind": "deviceKey", "challengeId": challengeID, "signature": signature}, nil
}

func (c *Client) signIn(ctx context.Context, deviceID string, key crypto.Signer) (time.Time, error) {
	challengeID, signature, err := c.sign(ctx, deviceID, authentication.PurposeSignIn, "trestle-sign-in-v1", key)
	if err != nil {
		return time.Time{}, err
	}
	var answer struct {
		ExpiresAt time.Time `json:"expiresAt"`
		Runner    Runner    `json:"runner"`
	}
	params := map[string]any{
		"deviceId": deviceID, "challengeId": challengeID, "signature": signature,
	}
	if c.app != nil {
		params["app"] = c.app
	}
	err = c.Call(ctx, "auth/signIn", params, &answer)
	if err != nil {
		return time.Time{}, err
	}
	answer.Runner.KeyHash = tlsidentity.EncodeKeyHash(c.pin)
	c.mu.Lock()
	c.runner = answer.Runner
	c.mu.Unlock()
	return answer.ExpiresAt, nil
}

func (c *Client) keepAlive(deviceID string, key crypto.Signer, expires time.Time) {
	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	renew := time.NewTimer(time.Until(expires) - renewBefore)
	defer renew.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-ping.C:
			ctx, cancel := context.WithTimeout(context.Background(), pingEvery)
			_ = c.Call(ctx, "ping", nil, nil)
			cancel()
		case <-renew.C:
			// When this fails, the runner closes the connection once the token expires, with
			// connection/closing saying so.
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			if next, err := c.signIn(ctx, deviceID, key); err == nil {
				renew.Reset(time.Until(next) - renewBefore)
			}
			cancel()
		}
	}
}

// Runner names the runner, from its answer to hello or to signing in.
func (c *Client) Runner() Runner {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.runner
}

// ClosingReason is why the runner closed the connection, from connection/closing, such as
// revoked, or "" when it didn't say.
func (c *Client) ClosingReason() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closingReason
}

// Close closes the connection.
func (c *Client) Close() error { return c.conn.Close() }

// Call sends a request and waits for its answer, which it decodes into result unless result is
// nil. A runner's error comes back as *Error.
func (c *Client) Call(ctx context.Context, method string, params, result any) error {
	c.mu.Lock()
	if c.readErr != nil {
		c.mu.Unlock()
		return ErrClosed
	}
	c.nextID++
	id := strconv.Itoa(c.nextID)
	if c.forward != nil {
		id = strconv.Quote(relayIDPrefix + id)
	}
	answered := make(chan response, 1)
	c.calls[id] = answered
	c.mu.Unlock()

	if params == nil {
		params = struct{}{}
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(id), "method": method, "params": params})
	if err != nil {
		return fmt.Errorf("client: encoding %s: %w", method, err)
	}
	c.writeMu.Lock()
	err = protocol.WriteMessage(c.conn, body)
	c.writeMu.Unlock()
	if err != nil {
		return ErrClosed
	}

	select {
	case r, ok := <-answered:
		switch {
		case !ok:
			return ErrClosed
		case r.Error != nil:
			return r.Error
		case result != nil:
			if err := json.Unmarshal(r.Result, result); err != nil {
				return fmt.Errorf("client: decoding the answer to %s: %w", method, err)
			}
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Next returns the next notification, in the order the runner sent it. It returns ErrClosed once
// the connection has closed and every notification before that has been returned.
func (c *Client) Next(ctx context.Context) (Notification, error) {
	for {
		c.mu.Lock()
		if len(c.queue) > 0 {
			n := c.queue[0]
			c.queue = c.queue[1:]
			c.mu.Unlock()
			return n, nil
		}
		closed := c.readErr != nil
		c.mu.Unlock()
		if closed {
			return Notification{}, ErrClosed
		}
		select {
		case <-c.queued:
		case <-ctx.Done():
			return Notification{}, ctx.Err()
		}
	}
}

// read reads every message until the connection closes. Notifications queue without limit, so a
// long replay never holds up the answer to a call.
func (c *Client) read() {
	var err error
	for {
		var body []byte
		body, err = protocol.ReadMessage(c.conn, protocol.MaxMessageSize)
		if err != nil {
			break
		}
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			response
		}
		if err = json.Unmarshal(body, &m); err != nil {
			break
		}
		c.mu.Lock()
		answered := c.calls[string(m.ID)]
		switch {
		case len(m.ID) > 0 && m.Method == "" && answered != nil:
			delete(c.calls, string(m.ID))
			answered <- m.response
		case c.forward != nil:
			if m.Method == "connection/closing" {
				c.closingReason = closingReason(m.Params)
			}
			// Delivered with c.mu held, so the relayed client gets messages in the order they came.
			c.forward(body)
		case m.Method != "":
			if m.Method == "connection/closing" {
				c.closingReason = closingReason(m.Params)
			}
			c.queue = append(c.queue, Notification{Method: m.Method, Params: m.Params})
		}
		c.mu.Unlock()
		c.signal()
	}

	c.mu.Lock()
	c.readErr = err
	for id, answered := range c.calls {
		close(answered)
		delete(c.calls, id)
	}
	c.mu.Unlock()
	c.signal()
	close(c.done)
	_ = c.conn.Close()
}

func closingReason(params json.RawMessage) string {
	var p struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(params, &p)
	return p.Reason
}

// Relay asks the runner on this computer to relay the connection to a runner it paired with
// (spec §12). From then on, every call goes to that runner, which Runner names.
func (c *Client) Relay(ctx context.Context, name string) error {
	var answer struct {
		Runner Runner `json:"runner"`
	}
	if err := c.Call(ctx, "runners/relay", map[string]string{"name": name}, &answer); err != nil {
		return err
	}
	c.mu.Lock()
	c.runner = answer.Runner
	c.mu.Unlock()
	return nil
}

// relayIDPrefix starts the IDs of a relaying client's own requests, which the client it relays
// for never uses (spec §12).
const relayIDPrefix = "relay-"

// Forward relays the connection for another client: from now on, every message the runner sends
// that isn't an answer to this client's own calls goes to deliver, as it came, starting with any
// notifications not yet taken with Next. The client keeps the connection alive and signed in with
// calls of its own, whose IDs start with relay-.
func (c *Client) Forward(deliver func(body []byte)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, n := range c.queue {
		body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": n.Method, "params": n.Params})
		if err == nil {
			deliver(body)
		}
	}
	c.queue = nil
	c.forward = deliver
}

// Send sends a message the client is relaying, as it came.
func (c *Client) Send(body []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := protocol.WriteMessage(c.conn, body); err != nil {
		return ErrClosed
	}
	return nil
}

// Done is closed once the connection has closed.
func (c *Client) Done() <-chan struct{} { return c.done }

func (c *Client) signal() {
	select {
	case c.queued <- struct{}{}:
	default:
	}
}
