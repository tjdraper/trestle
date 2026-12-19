package socket

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"net"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tjdraper/trestle/Runner/internal/authentication"
	"github.com/tjdraper/trestle/Runner/internal/pairing"
	"github.com/tjdraper/trestle/Runner/internal/protocol"
	"github.com/tjdraper/trestle/Runner/internal/store"
	"github.com/tjdraper/trestle/Runner/internal/tlsidentity"
)

// Network is what the runner needs to serve paired devices over TLS (spec §4 and §12).
type Network struct {
	Identity *tlsidentity.Identity
	Auth     *authentication.Authority
	Windows  *pairing.Windows
	Store    *store.Store
	// AskPerson asks the person at the runner's computer to confirm, and returns nil once they do.
	AskPerson func(ctx context.Context, reason string) error
	// CheckPassword checks the account password of the runner's user, and returns
	// pairing.ErrWrongPassword for a wrong one.
	CheckPassword func(ctx context.Context, password string) error
	// Now tells time, for the times devices are paired and seen.
	Now func() time.Time
}

// The protocol's error codes for signing in and pairing (spec §14).
const (
	codeSignInFailed   = 1002
	codeRateLimited    = 1003
	codeNeedsPerson    = 1004
	codePairingRefused = 1005
)

// describe names the runner, with the key hash session links name it by (spec §17).
func (s *Server) describe() map[string]string {
	about := map[string]string{"name": s.runner.Name, "version": s.runner.Version}
	if s.Network != nil {
		about["keyHash"] = tlsidentity.EncodeKeyHash(s.Network.Identity.KeyHash)
	}
	return about
}

// answerNetwork answers a request about signing in, pairing, or devices, and reports whether it
// was one.
func (s *Server) answerNetwork(c *conn, m request) bool {
	switch m.Method {
	case "auth/challenge", "auth/signIn", "auth/token", "pairing/open", "pairing/close", "pairing/pair", "devices/list", "devices/revoke":
	default:
		return false
	}
	if s.Network == nil {
		c.fail(m.ID, -32601, "The runner doesn't know this method.", nil)
		return true
	}
	switch m.Method {
	case "auth/challenge":
		s.challenge(c, m)
	case "auth/signIn", "auth/token":
		s.signIn(c, m)
	case "pairing/open":
		// Asking the person at the runner's computer can take a minute.
		c.inFlight.Go(func() { s.openPairing(c, m) })
	case "pairing/close":
		var p struct {
			PairingID string `json:"pairingId"`
		}
		if json.Unmarshal(m.Params, &p) != nil || p.PairingID == "" {
			c.fail(m.ID, -32602, "pairing/close needs pairingId.", nil)
			return true
		}
		s.Network.Windows.Close(p.PairingID)
		c.reply(m.ID, struct{}{})
	case "pairing/pair":
		s.pair(c, m)
	case "devices/list":
		s.listDevices(c, m)
	case "devices/revoke":
		s.revokeDevice(c, m)
	}
	return true
}

func (s *Server) challenge(c *conn, m request) {
	var p struct {
		DeviceID string `json:"deviceId"`
		Purpose  string `json:"purpose"`
	}
	if json.Unmarshal(m.Params, &p) != nil || p.DeviceID == "" || len(p.DeviceID) > 64 {
		c.fail(m.ID, -32602, "auth/challenge needs deviceId and purpose.", nil)
		return
	}
	if c.address == "" {
		c.fail(m.ID, -32600, "Only connections over TLS sign in.", nil)
		return
	}
	switch {
	case p.Purpose == authentication.PurposeSignIn:
	case p.Purpose == authentication.PurposePresence && !c.signedIn:
		c.fail(m.ID, protocol.CodeUnauthenticated, "Sign in first.", nil)
		return
	case p.Purpose == authentication.PurposePresence && p.DeviceID == c.signedInDevice().ID:
	default:
		c.fail(m.ID, -32602, "auth/challenge's purpose is signIn, or presence for the device signed in.", nil)
		return
	}
	challenge := s.Network.Auth.Challenge(&c.challenges, p.DeviceID, p.Purpose)
	c.reply(m.ID, map[string]string{"challengeId": challenge.ID, "nonce": challenge.Nonce, "expiresAt": timestamp(challenge.Expires)})
}

func (s *Server) signIn(c *conn, m request) {
	var p struct {
		DeviceID    string       `json:"deviceId"`
		ChallengeID string       `json:"challengeId"`
		Signature   string       `json:"signature"`
		Token       string       `json:"token"`
		App         *reportedApp `json:"app"`
	}
	tokenSignIn := m.Method == "auth/token"
	if json.Unmarshal(m.Params, &p) != nil || p.DeviceID == "" || (tokenSignIn && p.Token == "") || (!tokenSignIn && (p.ChallengeID == "" || p.Signature == "")) {
		c.fail(m.ID, -32602, m.Method+"'s parameters are missing or malformed.", nil)
		return
	}
	if c.address == "" {
		c.fail(m.ID, -32600, "Only connections over TLS sign in.", nil)
		return
	}
	if c.signedIn && c.signedInDevice().ID != p.DeviceID {
		c.fail(m.ID, -32602, "This connection is signed in as another device.", nil)
		return
	}

	var session authentication.Session
	var err error
	if tokenSignIn {
		session, err = s.Network.Auth.Token(c.ctx, c.address, p.DeviceID, p.Token)
	} else {
		// A signature that isn't base64 fails like any other wrong signature.
		signature, _ := base64.StdEncoding.DecodeString(p.Signature)
		session, err = s.Network.Auth.SignIn(c.ctx, &c.challenges, c.address, p.DeviceID, p.ChallengeID, signature)
	}
	if !s.refuseAuthentication(c, m, err) {
		return
	}
	if session.Device.Kind == "runner" && !s.allowsRunners() {
		s.log.Warn("refused a runner's sign-in while runners aren't allowed", "address", c.address)
		c.fail(m.ID, codeSignInFailed, "Signing in failed.", nil)
		return
	}

	s.signedIn(c, session)
	if session.Device.Kind != "runner" {
		s.recordApp(c, session.Device.ID, p.App)
	}
	result := map[string]any{"expiresAt": timestamp(session.Expires), "runner": s.describe()}
	if !tokenSignIn {
		result["token"] = session.Token
	}
	c.reply(m.ID, result)
}

// refuseAuthentication answers a failed sign-in, presence proof, or pairing attempt, and returns
// true when err is nil and there's nothing to refuse.
func (s *Server) refuseAuthentication(c *conn, m request, err error) bool {
	var limited *authentication.RateLimitedError
	switch {
	case err == nil:
		return true
	case errors.As(err, &limited):
		s.log.Warn("refused an attempt past its rate limit", "method", m.Method, "address", c.address)
		c.fail(m.ID, codeRateLimited, "Too many attempts. Try again later.",
			map[string]int{"retryAfter": int(math.Ceil(limited.RetryAfter.Seconds()))})
	case errors.Is(err, authentication.ErrFailed):
		s.log.Warn("refused a sign-in", "method", m.Method, "address", c.address)
		c.fail(m.ID, codeSignInFailed, "Signing in failed.", nil)
	default:
		s.log.Error("couldn't check a sign-in", "error", err)
		c.fail(m.ID, -32603, "The runner failed.", nil)
	}
	return false
}

// signedIn marks the connection signed in until the token expires, then closes it, unless it
// signs in again first.
func (s *Server) signedIn(c *conn, session authentication.Session) {
	first := !c.signedIn
	c.signedIn = true
	c.authMu.Lock()
	c.device = session.Device
	wait := time.Until(session.Expires)
	if s.Network.Now != nil {
		wait = session.Expires.Sub(s.Network.Now())
	}
	if c.expiry == nil {
		c.expiry = time.AfterFunc(wait, func() { s.closeConn(c, "tokenExpired") })
	} else {
		c.expiry.Reset(wait)
	}
	c.authMu.Unlock()
	if first {
		c.name = session.Device.Name
		s.signedInOrClosed(c)
		s.log.Info("device signed in", "kind", session.Device.Kind)
		c.ready.Store(true)
	}
}

// signedInOrClosed stops counting a TLS connection against its host's limit on connections that
// haven't signed in.
func (s *Server) signedInOrClosed(c *conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.unauthenticatedHost != "" {
		s.releaseUnauthenticated(c.unauthenticatedHost)
		c.unauthenticatedHost = ""
	}
}

func (s *Server) releaseUnauthenticated(host string) {
	if s.unauthenticated[host]--; s.unauthenticated[host] <= 0 {
		delete(s.unauthenticated, host)
	}
}

func closingNotice(reason string) outgoing {
	params, _ := json.Marshal(map[string]string{"reason": reason})
	return outgoing{method: "connection/closing", params: params}
}

// closeConn tells the client why, then closes its connection.
func (s *Server) closeConn(c *conn, reason string) {
	c.out.finish(time.Second, closingNotice(reason))
	_ = c.raw.Close()
}

func (c *conn) signedInDevice() store.Device {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	return c.device
}

func (c *conn) stopExpiry() {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	if c.expiry != nil {
		c.expiry.Stop()
	}
}

func (s *Server) openPairing(c *conn, m request) {
	var p struct {
		ByPerson  bool `json:"byPerson"`
		ForRunner bool `json:"forRunner"`
		Presence  struct {
			Kind        string `json:"kind"`
			ChallengeID string `json:"challengeId"`
			Signature   string `json:"signature"`
			Password    string `json:"password"`
		} `json:"presence"`
	}
	if json.Unmarshal(m.Params, &p) != nil {
		c.fail(m.ID, -32602, "pairing/open's parameters are malformed.", nil)
		return
	}
	if !p.ByPerson || !c.Interactive() {
		s.log.Warn("refused a pairing window without a person")
		c.fail(m.ID, codeNeedsPerson, "Opening a pairing window needs a person at this device.", nil)
		return
	}
	if p.ForRunner && (s.Settings == nil || !s.Settings.Get().AllowRunners) {
		c.fail(m.ID, -32602, "This runner doesn't let other runners drive it. Turn allowRunners on first.", nil)
		return
	}
	addresses := s.advertisedAddresses()
	if len(addresses) == 0 {
		c.fail(m.ID, -32602, "The runner isn't listening on any network address. Choose one in its settings first.", nil)
		return
	}

	switch p.Presence.Kind {
	case "runner":
		if c.address != "" {
			c.fail(m.ID, codeNeedsPerson, "Only a client on the runner's own computer can ask the person there.", nil)
			return
		}
		if err := s.Network.AskPerson(c.ctx, "open a pairing window, so another device can use this computer's sessions"); err != nil {
			s.log.Warn("refused a pairing window nobody confirmed")
			c.fail(m.ID, codeNeedsPerson, "Nobody confirmed at the runner's computer.", nil)
			return
		}
	case "password":
		if !s.checkPassword(c, m, p.Presence.Password) {
			return
		}
	case "deviceKey":
		if c.address == "" || p.Presence.ChallengeID == "" {
			c.fail(m.ID, -32602, "A presence key proves a person is there only over TLS, with a challenge.", nil)
			return
		}
		signature, _ := base64.StdEncoding.DecodeString(p.Presence.Signature)
		err := s.Network.Auth.CheckPresence(&c.challenges, c.address, c.signedInDevice(), p.Presence.ChallengeID, signature, "pairing/open")
		if !s.refuseAuthentication(c, m, err) {
			return
		}
	default:
		c.fail(m.ID, -32602, "pairing/open needs presence, of kind runner, password, or deviceKey.", nil)
		return
	}

	window := s.Network.Windows.Open(c, p.ForRunner)
	code := pairing.Code{
		Name:      s.runner.Name,
		Addresses: addresses,
		KeyHash:   tlsidentity.EncodeKeyHash(s.Network.Identity.KeyHash),
		Token:     window.Token,
		ExpiresAt: timestamp(window.Expires),
	}
	s.log.Info("pairing window opened", "presence", p.Presence.Kind, "forRunner", p.ForRunner, "addresses", len(addresses))
	c.reply(m.ID, map[string]string{"pairingId": window.ID, "code": code.String(), "expiresAt": timestamp(window.Expires)})
}

// localAddress is what the rate limiter counts the Unix socket's failed passwords against, so an
// agent on the socket can't guess its way in (spec §5).
const localAddress = "unix"

// checkPassword checks the account password a client on the runner's own computer gave to open a
// pairing window, and returns true when it's right. Neither the password nor its length is logged.
func (s *Server) checkPassword(c *conn, m request, password string) bool {
	if c.address != "" {
		c.fail(m.ID, codeNeedsPerson, "Only a client on the runner's own computer can give the account password.", nil)
		return false
	}
	limiter := s.Network.Auth.Limiter()
	if wait := limiter.AddressBlocked(localAddress); wait > 0 {
		return s.refuseAuthentication(c, m, &authentication.RateLimitedError{RetryAfter: wait})
	}
	err := s.Network.CheckPassword(c.ctx, password)
	switch {
	case err == nil:
		return true
	case errors.Is(err, pairing.ErrWrongPassword):
		limiter.Failed(localAddress, "")
		return s.refuseAuthentication(c, m, authentication.ErrFailed)
	default:
		s.log.Error("couldn't check the account password", "error", err)
		c.fail(m.ID, codeNeedsPerson, "The runner couldn't check the account password.", nil)
		return false
	}
}

func (s *Server) pair(c *conn, m request) {
	limiter := s.Network.Auth.Limiter()
	if wait := limiter.AddressBlocked(c.address); wait > 0 {
		s.pairingFailed()
		s.refuseAuthentication(c, m, &authentication.RateLimitedError{RetryAfter: wait})
		return
	}
	var p struct {
		Token  string `json:"token"`
		Device struct {
			Name     string `json:"name"`
			Kind     string `json:"kind"`
			Platform string `json:"platform"`
		} `json:"device"`
		PublicKey   string `json:"publicKey"`
		PresenceKey string `json:"presenceKey"`
	}
	malformed := json.Unmarshal(m.Params, &p) != nil || p.Token == ""
	// A wrong token is refused before anything else is checked, so its answer says nothing more.
	window, open := s.Network.Windows.Find(p.Token)
	if malformed || !open {
		limiter.Failed(c.address, "")
		s.log.Warn("refused a pairing attempt", "address", c.address)
		s.pairingFailed()
		c.fail(m.ID, codePairingRefused, "Pairing isn't open, or the code is wrong or used.", nil)
		return
	}
	publicKey, keyOK := p256Key(p.PublicKey)
	presenceKey, presenceOK := p256Key(p.PresenceKey)
	if p.PresenceKey == "" {
		presenceKey, presenceOK = nil, true
	}
	// A device's kind comes from the window it pairs through, never from what it says (spec §5).
	kind, kindOK := p.Device.Kind, p.Device.Kind == "app" || p.Device.Kind == "cli"
	if window.ForRunner {
		kind, kindOK = "runner", true
	}
	if !keyOK || !presenceOK || !label(p.Device.Name, 64) || !label(p.Device.Platform, 32) || !kindOK {
		c.fail(m.ID, -32602, "pairing/pair needs a device name, kind app or cli, platform, and P-256 public keys. A runner pairs only through a window opened for a runner.", nil)
		return
	}
	window, ok := s.Network.Windows.Take(p.Token)
	if !ok {
		s.pairingFailed()
		c.fail(m.ID, codePairingRefused, "Pairing isn't open, or the code is wrong or used.", nil)
		return
	}

	now := s.Network.Now().UTC()
	device := store.Device{
		ID: authentication.ID("d_"), Name: p.Device.Name, Kind: kind, Platform: p.Device.Platform,
		PublicKey: publicKey, PresenceKey: presenceKey, PairedAt: now, LastSeenAt: now,
	}
	if err := s.Network.Store.AddDevice(c.ctx, device); err != nil {
		s.log.Error("couldn't record a paired device", "error", err)
		c.fail(m.ID, -32603, "The runner failed.", nil)
		return
	}
	s.log.Info("device paired", "kind", device.Kind, "presenceKey", presenceKey != nil)
	c.reply(m.ID, map[string]any{"deviceId": device.ID, "runner": map[string]string{"name": s.runner.Name}})
	if opener, ok := window.Opener.(*conn); ok && s.isOpen(opener) {
		opener.notify("pairing/completed", map[string]any{"pairingId": window.ID, "device": deviceInfo(device, false)})
	}
}

func (s *Server) isOpen(c *conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.conns[c]
	return ok
}

func (s *Server) listDevices(c *conn, m request) {
	devices, err := s.Network.Store.Devices(c.ctx)
	if err != nil {
		s.log.Error("couldn't list devices", "error", err)
		c.fail(m.ID, -32603, "The runner failed.", nil)
		return
	}
	current := c.signedInDevice().ID
	list := []map[string]any{}
	for _, d := range devices {
		list = append(list, deviceInfo(d, d.ID == current))
	}
	c.reply(m.ID, map[string]any{"devices": list})
}

func (s *Server) revokeDevice(c *conn, m request) {
	var p struct {
		DeviceID string `json:"deviceId"`
	}
	if json.Unmarshal(m.Params, &p) != nil || p.DeviceID == "" {
		c.fail(m.ID, -32602, "devices/revoke needs deviceId.", nil)
		return
	}
	removed, err := s.Network.Store.RemoveDevice(c.ctx, p.DeviceID)
	if err != nil {
		s.log.Error("couldn't revoke a device", "error", err)
		c.fail(m.ID, -32603, "The runner failed.", nil)
		return
	}
	if !removed {
		c.fail(m.ID, codeNotFound, "There's no such device.", map[string]string{"kind": "device"})
		return
	}
	s.Network.Auth.Revoke(p.DeviceID)

	s.mu.Lock()
	var theirs []*conn
	for other := range s.conns {
		if other.signedInDevice().ID == p.DeviceID {
			theirs = append(theirs, other)
		}
	}
	s.mu.Unlock()
	self := false
	for _, other := range theirs {
		if other == c {
			self = true
			continue
		}
		s.closeConn(other, "revoked")
	}
	s.log.Info("device revoked", "connections", len(theirs))
	c.reply(m.ID, struct{}{})
	if self {
		s.closeConn(c, "revoked")
	}
}

func deviceInfo(d store.Device, current bool) map[string]any {
	info := map[string]any{
		"deviceId": d.ID, "name": d.Name, "kind": d.Kind, "platform": d.Platform,
		"pairedAt": timestamp(d.PairedAt), "lastSeenAt": timestamp(d.LastSeenAt), "current": current,
	}
	if d.App != nil {
		app := map[string]any{"version": d.App.Version, "build": d.App.Build, "expiresAt": nil}
		if d.App.ExpiresAt != nil {
			app["expiresAt"] = timestamp(*d.App.ExpiresAt)
		}
		info["app"] = app
	}
	return info
}

// reportedApp is the build of the app a device signs in with (spec §4).
type reportedApp struct {
	Version   string  `json:"version"`
	Build     string  `json:"build"`
	ExpiresAt *string `json:"expiresAt"`
}

// recordApp keeps the build a device signed in with. Its version and build go into warnings sent
// through Apple, so a build that isn't short, printable text is left out, and the sign-in goes
// ahead.
func (s *Server) recordApp(c *conn, deviceID string, reported *reportedApp) {
	var app *store.AppBuild
	if reported != nil && label(reported.Version, 32) && label(reported.Build, 32) {
		app = &store.AppBuild{Version: reported.Version, Build: reported.Build}
		if reported.ExpiresAt != nil {
			if at, err := time.Parse(time.RFC3339, *reported.ExpiresAt); err == nil {
				app.ExpiresAt = &at
			} else {
				app = nil
			}
		}
	}
	if reported != nil && app == nil {
		s.log.Warn("left out a build a device reported that the runner can't read")
	}
	if err := s.Network.Store.DeviceApp(c.ctx, deviceID, app); err != nil {
		s.log.Error("couldn't record a device's build", "error", err)
		return
	}
	if s.Notifications != nil {
		s.Notifications.BuildsChanged()
	}
}

func p256Key(encoded string) ([]byte, bool) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, false
	}
	if _, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw); err != nil {
		return nil, false
	}
	return raw, true
}

// label is a name for display: present, short, and without control characters.
func label(s string, maxRunes int) bool {
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxRunes {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func timestamp(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

// hostOf is the host part of a remote address, for counting connections per host.
func hostOf(addr net.Addr) string {
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return host
}
