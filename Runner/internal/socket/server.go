// Package socket serves the runner's clients: on its Unix socket, for clients on its own computer,
// and over TLS on the addresses its settings choose, for paired devices (Protocol/spec.md §2–§4).
package socket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/attachments"
	"github.com/tjdraper/trestle/Runner/internal/authentication"
	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/downloads"
	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/notifications"
	"github.com/tjdraper/trestle/Runner/internal/protocol"
	"github.com/tjdraper/trestle/Runner/internal/remote"
	"github.com/tjdraper/trestle/Runner/internal/search"
	"github.com/tjdraper/trestle/Runner/internal/sessions"
	"github.com/tjdraper/trestle/Runner/internal/settings"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// protocolVersion is the one major version of the protocol this runner speaks.
const protocolVersion = 1

// featurePieces is opening a session in pieces, with its images left out (spec §9).
const featurePieces = "pieces"

// Runner describes the runner to clients, in hello's and runner/status's answers.
type Runner struct {
	Name    string
	Version string
	// Build is the carrying app's or package's build, and empty outside a release.
	Build string
	OS    string
	Arch  string
	// App is the path of the Trestle.app carrying the runner, and empty outside one.
	App string
}

// Server answers clients on the runner's Unix socket.
type Server struct {
	runner Runner
	log    *slog.Logger
	// Lines are the runner's lines. Set it before Serve.
	Lines *lines.Registry
	// Sessions are the runner's sessions, and Settings its settings. Set them before Serve.
	Sessions *sessions.Coordinator
	Settings *settings.Keeper
	// Search is the runner's search index. Set it before Serve.
	Search *search.Index
	// Attachments keeps uploaded files. Set it before Serve.
	Attachments *attachments.Keeper
	// Downloads reads files on the runner's computer for clients. Set it before Serve.
	Downloads *downloads.Reads
	// Network serves paired devices over TLS. Set it before Serve, or leave it nil to serve
	// only the Unix socket.
	Network *Network
	// Remote is the runners this runner paired with, which clients on its socket reach through
	// it. Set it before Serve.
	Remote *remote.Runners
	// Notifications pushes to paired devices and keeps what each wants. Set it before Serve.
	Notifications *notifications.Notifier
	// Restart starts restarting the runner and returns how many turns are under way. Set it
	// before Serve, or leave it nil to refuse restarting.
	Restart func() int
	// failedPairings are the pairing attempts that failed in the last day, and runnerNotices
	// spaces out the runner/changed they cause.
	failedPairings *failedPairings
	runnerNotices  *runnerNotices
	// uid is the only user whose connections are served: the runner's own.
	uid int

	// signInTimeout and idleTimeout are how long a TLS connection can go without signing in, and
	// without sending anything once it has (spec §4 and §13).
	signInTimeout time.Duration
	idleTimeout   time.Duration
	// networkChanged wakes the listeners when the settings that choose them change.
	networkChanged chan struct{}
	// addresses are the computer's own, and watchAddresses sends when they change, until its context
	// is cancelled. It closes its channel if it stops before that.
	addresses      func() ([]netip.Addr, error)
	watchAddresses func(context.Context) (<-chan struct{}, error)
	// listenAgain fires when it's time to try again what failed.
	listenAgain func() <-chan time.Time

	mu       sync.Mutex
	conns    map[*conn]struct{}
	logins   map[string]*relayedLogin
	stopping bool
	// unauthenticated counts each host's TLS connections that haven't signed in.
	unauthenticated map[string]int
	// listening are the addresses the TLS listeners are bound to.
	listening []string
	wg        sync.WaitGroup
}

// NewServer makes a server that serves only connections from the runner's own user.
func NewServer(runner Runner, log *slog.Logger) *Server {
	s := &Server{
		runner: runner, log: log, uid: os.Getuid(),
		runnerNotices: &runnerNotices{interval: runnerChangedInterval},
		signInTimeout: 30 * time.Second, idleTimeout: 90 * time.Second, networkChanged: make(chan struct{}, 1),
		addresses: interfaceAddresses, watchAddresses: watchAddresses,
		listenAgain: func() <-chan time.Time { return time.After(listenAgainAfter) },
		conns:       map[*conn]struct{}{}, logins: map[string]*relayedLogin{}, unauthenticated: map[string]int{},
	}
	s.failedPairings = newFailedPairings(func() time.Time {
		if s.Network != nil && s.Network.Now != nil {
			return s.Network.Now()
		}
		return time.Now()
	})
	return s
}

// followers returns every connection that has said hello.
func (s *Server) followers() []sessions.Follower {
	s.mu.Lock()
	defer s.mu.Unlock()
	var fs []sessions.Follower
	for c := range s.conns {
		if c.ready.Load() {
			fs = append(fs, c)
		}
	}
	return fs
}

// broadcast sends a notification to every connection that has said hello.
func (s *Server) broadcast(method string, params any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.conns {
		if c.ready.Load() {
			c.notify(method, params)
		}
	}
}

// Listen creates the socket at path, which only its user can open. The caller removes any socket
// a runner that stopped left behind first.
func Listen(path string) (*net.UnixListener, error) {
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("socket: listening: %w", err)
	}
	// The data directory is already private to the user. This keeps the socket private as well
	// if the directory's mode is ever loosened.
	if err := os.Chmod(path, 0o600); err != nil {
		_ = l.Close()
		return nil, fmt.Errorf("socket: restricting the socket: %w", err)
	}
	return l, nil
}

// Serve accepts connections until ctx is cancelled, then tells each client the runner is
// stopping, closes them, and returns once every connection has finished.
func (s *Server) Serve(ctx context.Context, l *net.UnixListener) error {
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()
	if s.Lines != nil {
		s.Lines.Subscribe(func(line lines.Info) {
			s.broadcast("line/changed", map[string]any{"line": line})
		})
	}
	if s.Sessions != nil {
		s.Sessions.Everyone = s.followers
	}
	if s.Network != nil && s.Settings != nil {
		s.wg.Go(func() { s.listen(ctx) })
	}

	for {
		c, err := l.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				s.closeAll()
				s.wg.Wait()
				return nil
			}
			return fmt.Errorf("socket: accepting a connection: %w", err)
		}
		s.wg.Go(func() { s.serveLocal(c) })
	}
}

func (s *Server) closeAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopping = true
	var closing sync.WaitGroup
	for c := range s.conns {
		var last []outgoing
		if c.ready.Load() {
			last = append(last, closingNotice("runnerStopping"))
		}
		closing.Go(func() {
			// A client that stopped reading would otherwise hold up stopping the runner.
			c.out.finish(time.Second, last...)
			_ = c.raw.Close()
		})
	}
	closing.Wait()
}

func (s *Server) serveLocal(raw *net.UnixConn) {
	uid, err := peerUID(raw)
	if err != nil {
		s.log.Warn("refused a connection whose user couldn't be read")
		_ = raw.Close()
		return
	}
	if uid != s.uid {
		s.log.Warn("refused a connection from another user", "uid", uid)
		_ = raw.Close()
		return
	}
	s.serve(raw, "", "")
}

// serve answers one connection until it ends. address is a TLS connection's remote address, and
// empty on the Unix socket. unauthenticatedHost is the host it's counted against until it signs in.
func (s *Server) serve(raw net.Conn, address, unauthenticatedHost string) {
	started := time.Now()
	defer func() { _ = raw.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := &conn{raw: raw, out: newOutbox(raw), ctx: ctx, address: address, opened: started, unauthenticatedHost: unauthenticatedHost}
	c.out.tooSlow = func() {
		s.log.Warn("closing a connection that fell too far behind")
		s.closeConn(c, "tooSlow")
	}
	// Answers already queued, such as a refusal that ends the connection, still go out.
	defer c.out.finish(time.Second)
	defer s.signedInOrClosed(c)
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return
	}
	s.conns[c] = struct{}{}
	open := len(s.conns)
	s.mu.Unlock()
	s.log.Info("connection opened", "tls", address != "", "open", open)

	ended := s.converse(c)

	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
	c.stopExpiry()
	s.cancelLoginsOf(c)
	// Requests still being answered can make c follow a session, so it stops following only
	// once they're done.
	cancel()
	c.inFlight.Wait()
	if s.Sessions != nil {
		s.Sessions.Disconnected(c)
	}
	if s.Notifications != nil {
		s.Notifications.Disconnected(c)
	}
	s.log.Info("connection closed", "reason", ended, "requests", c.requests, "duration", time.Since(started).Round(time.Millisecond))
}

// converse reads and answers messages until the connection ends, and returns why it ended.
func (s *Server) converse(c *conn) string {
	for {
		limit := protocol.MaxMessageSize
		if c.address != "" {
			deadline := time.Now().Add(s.idleTimeout)
			if !c.signedIn {
				deadline = c.opened.Add(s.signInTimeout)
				limit = protocol.MaxUnauthenticatedMessageSize
			}
			_ = c.raw.SetReadDeadline(deadline)
		}
		body, err := protocol.ReadMessage(c.raw, limit)
		if err == nil && c.relay != nil {
			if c.relay.Send(body) != nil {
				return "relayClosed"
			}
			continue
		}
		switch {
		case errors.Is(err, io.EOF), errors.Is(err, net.ErrClosed):
			return "closed"
		case errors.Is(err, os.ErrDeadlineExceeded):
			return "timedOut"
		case errors.Is(err, protocol.ErrEmptyMessage), errors.Is(err, protocol.ErrMessageTooLarge):
			return "badLength"
		case err != nil:
			return "readFailed"
		}

		var m request
		if body[0] != '{' || json.Unmarshal(body, &m) != nil {
			return "notJSON"
		}
		if !c.saidHello && m.Method != "hello" {
			return "noHello"
		}
		if len(m.ID) == 0 {
			// The client sends only requests, and unknown notifications are ignored (§1).
			continue
		}
		c.requests++
		if !c.signedIn && m.Method != "hello" {
			// The gate: before signing in, only the methods spec §4 lists are routed, and the rest
			// are refused with nothing read beyond the envelope.
			if message, ok := protocol.LookUp(m.Method); !ok || !message.BeforeSignIn {
				c.fail(m.ID, protocol.CodeUnauthenticated, "Sign in first.", nil)
				continue
			}
		}
		if s.refuseByPlace(c, m) {
			continue
		}
		if !s.answer(c, m) {
			return "unsupportedVersion"
		}
	}
}

// answer answers one request, and returns false when the connection has to close after it.
func (s *Server) answer(c *conn, m request) bool {
	switch m.Method {
	case "":
		c.fail(m.ID, -32600, "The message isn't a valid request.", nil)
	case "hello":
		if c.saidHello {
			c.fail(m.ID, -32600, "This connection already said hello.", nil)
			return true
		}
		return s.hello(c, m)
	case "health", "ping":
		c.reply(m.ID, struct{}{})
	case "runner/status":
		s.status(c, m)
	case "runner/restart":
		s.restart(c, m)
	case "lines/list":
		s.listLines(c, m)
	case "line/login/start":
		s.startLogin(c, m)
	case "line/login/input":
		s.loginInput(c, m)
	case "line/login/cancel":
		s.cancelLogin(c, m)
	case "line/harness/update":
		s.updateHarness(c, m)
	default:
		if s.answerNetwork(c, m) || s.answerNotifications(c, m) || s.answerRunners(c, m) || s.answerAttachments(c, m) || s.answerFiles(c, m) || s.answerSessions(c, m) {
			return true
		}
		c.fail(m.ID, -32601, "The runner doesn't know this method.", nil)
	}
	return true
}

func (s *Server) hello(c *conn, m request) bool {
	var params struct {
		ProtocolVersion *int     `json:"protocolVersion"`
		Features        []string `json:"features"`
		Interactive     bool     `json:"interactive"`
		Client          struct {
			Name     string `json:"name"`
			Platform string `json:"platform"`
		} `json:"client"`
	}
	if err := json.Unmarshal(m.Params, &params); err != nil || params.ProtocolVersion == nil {
		c.fail(m.ID, -32602, "hello needs protocolVersion.", nil)
		return true
	}
	if *params.ProtocolVersion < protocolVersion {
		s.log.Info("refused a client speaking an older protocol", "clientVersion", *params.ProtocolVersion)
		c.fail(m.ID, 1000, "The runner is newer than this client. Update the client.",
			map[string]any{"supported": []int{protocolVersion, protocolVersion}})
		return false
	}
	c.saidHello = true
	c.interactive = params.Interactive
	c.pieces = slices.Contains(params.Features, featurePieces)
	c.name = strings.TrimSpace(params.Client.Name + " on " + params.Client.Platform)
	answer := map[string]any{"protocolVersion": protocolVersion, "features": []string{featurePieces}, "signedIn": false}
	// On the Unix socket, being the runner's own user is the check. Over TLS, a connection learns
	// nothing about the runner and gets no notifications until it signs in.
	if c.address == "" {
		c.signedIn = true
		answer["signedIn"] = true
		answer["runner"] = s.describe()
		defer c.ready.Store(true)
	}
	c.reply(m.ID, answer)
	return true
}

type request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type conn struct {
	raw net.Conn
	out *outbox
	// ctx is cancelled once the connection has closed.
	ctx context.Context
	// address is a TLS connection's remote address, and empty on the Unix socket.
	address string
	opened  time.Time
	// inFlight counts the requests being answered on goroutines of their own.
	inFlight sync.WaitGroup

	// Set by hello, before any request that reads them is answered.
	interactive bool
	pieces      bool
	name        string

	// Only the connection's own goroutine reads these.
	saidHello bool
	requests  int
	signedIn  bool
	// unauthenticatedHost is the host a TLS connection counts against until it signs in.
	unauthenticatedHost string
	// challenges are the sign-in and presence challenges this connection asked for.
	challenges authentication.Challenges

	// authMu guards the device a TLS connection signed in as, which revoking reads.
	authMu sync.Mutex
	device store.Device
	expiry *time.Timer

	// ready is set once hello is answered, so notifications from other goroutines come after it.
	ready atomic.Bool
	// relay is the paired runner a client on the Unix socket is relayed to, once it asked to be.
	// Only the connection's own goroutine sets it.
	relay *client.Client
}

func (c *conn) reply(id json.RawMessage, result any) {
	c.write(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (c *conn) fail(id json.RawMessage, code int, message string, data any) {
	e := map[string]any{"code": code, "message": message}
	if data != nil {
		e["data"] = data
	}
	c.write(map[string]any{"jsonrpc": "2.0", "id": id, "error": e})
}

// Notify sends a notification, for the sessions the connection follows.
func (c *conn) Notify(method string, params any) {
	c.notify(method, params)
}

// Interactive is whether a person can answer at this connection, as its hello said. A runner
// acting as a device never is, whatever it says (spec §5).
func (c *conn) Interactive() bool {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	return c.interactive && c.device.Kind != "runner"
}

// Name names the connection's client to other devices.
func (c *conn) Name() string { return c.name }

// Pieces is whether the client can open a session in pieces and ask for its images.
func (c *conn) Pieces() bool { return c.pieces }

// Behind is whether so much waits to be sent that live notifications should stop.
func (c *conn) Behind() bool { return c.out.behind() }

// AfterSent calls sent once everything sent so far was written. It's never called when the
// connection ends first.
func (c *conn) AfterSent(sent func()) { c.out.add(outgoing{sent: sent}) }

func (c *conn) notify(method string, params any) {
	raw, ok := params.(json.RawMessage)
	if !ok {
		var err error
		if raw, err = json.Marshal(params); err != nil {
			return
		}
	}
	c.out.add(outgoing{method: method, params: raw})
}

// write sends one message, without waiting for the client to take it.
func (c *conn) write(message any) {
	body, err := json.Marshal(message)
	if err != nil {
		return
	}
	c.out.add(outgoing{body: body})
}
