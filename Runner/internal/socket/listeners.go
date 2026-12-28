package socket

import (
	"context"
	"crypto/tls"
	"maps"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/settings"
)

const (
	listenAgainAfter = 5 * time.Second
	// readingAddresses is reading the computer's addresses, among what failed.
	readingAddresses = "addresses"
	// addressesSettle is how long changes to the computer's addresses are gathered, since several
	// come together, such as when a VPN connects.
	addressesSettle  = 250 * time.Millisecond
	handshakeTimeout = 10 * time.Second
	// maxUnauthenticatedPerHost is how many TLS connections one host can hold before signing in.
	maxUnauthenticatedPerHost = 8
)

// listen keeps a TLS listener on each address the settings choose that the computer has, until
// ctx is cancelled.
func (s *Server) listen(ctx context.Context) {
	listeners := map[string]net.Listener{}
	ended := make(chan net.Listener)
	failed := map[string]string{}
	watch := addressWatch{server: s}
	defer watch.stop()
	for {
		s.reconcileListeners(ctx, listeners, ended, failed)
		if watch.follow(ctx, s.choosesAddresses()) {
			// Listening doesn't wait for the watch to start, so this looks again for what changed
			// before it did.
			continue
		}
		var again <-chan time.Time
		if len(failed) > 0 || watch.unavailable {
			again = s.listenAgain()
		}
		select {
		case <-ctx.Done():
			for _, l := range listeners {
				_ = l.Close()
			}
			return
		case <-again:
		case <-s.networkChanged:
		case _, ok := <-watch.changes:
			if !ok {
				watch.ended(ctx)
				continue
			}
			select {
			case <-ctx.Done():
			case <-time.After(addressesSettle):
			}
		case l := <-ended:
			for key, open := range listeners {
				if open == l {
					delete(listeners, key)
				}
			}
		}
	}
}

// choosesAddresses is whether the settings name addresses the computer can gain or lose. A listener
// on every address already covers new ones.
func (s *Server) choosesAddresses() bool {
	chosen := s.Settings.Get().ListenAddresses
	return len(chosen) > 0 && !slices.Contains(chosen, settings.ListenEverywhere)
}

func (s *Server) reconcileListeners(ctx context.Context, listeners map[string]net.Listener, ended chan<- net.Listener, failed map[string]string) {
	want, err := s.wantedListeners(listeners)
	// One that's no longer wanted has nothing to try again.
	maps.DeleteFunc(failed, func(key, _ string) bool {
		return !slices.Contains(want, key) && (key != readingAddresses || err == nil)
	})
	if err != nil && isNews(failed, readingAddresses, err) {
		s.log.Warn("couldn't read the computer's addresses", "error", err)
	}
	for key, l := range listeners {
		if !slices.Contains(want, key) {
			_ = l.Close()
			delete(listeners, key)
			s.log.Info("stopped listening", "address", key)
		}
	}
	for _, key := range want {
		if _, ok := listeners[key]; ok {
			continue
		}
		l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", key)
		if err != nil {
			if isNews(failed, key, err) {
				s.log.Warn("couldn't listen", "address", key, "error", err)
			}
			continue
		}
		delete(failed, key)
		listeners[key] = l
		s.log.Info("listening", "address", key)
		s.wg.Go(func() { s.acceptTLS(ctx, l, ended) })
	}

	keys := make([]string, 0, len(listeners))
	for key := range listeners {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	s.mu.Lock()
	s.listening = keys
	s.mu.Unlock()
}

// isNews records what failed, to try again, and is whether to log it: once until it changes.
func isNews(failed map[string]string, key string, err error) bool {
	if failed[key] == err.Error() {
		return false
	}
	failed[key] = err.Error()
	return true
}

// wantedListeners are the addresses to listen on: those chosen that the computer has now. When its
// addresses can't be read, they're the chosen ones already open, since nothing says those went away.
func (s *Server) wantedListeners(listeners map[string]net.Listener) ([]string, error) {
	chosen := s.Settings.Get()
	port := strconv.Itoa(chosen.ListenPort)
	if slices.Contains(chosen.ListenAddresses, settings.ListenEverywhere) {
		return []string{net.JoinHostPort("", port)}, nil
	}
	if len(chosen.ListenAddresses) == 0 {
		return nil, nil
	}
	have, err := s.addresses()
	var want []string
	for _, a := range chosen.ListenAddresses {
		key := net.JoinHostPort(a, port)
		_, open := listeners[key]
		if ip, parseErr := netip.ParseAddr(a); parseErr == nil && (slices.Contains(have, ip) || (err != nil && open)) {
			want = append(want, key)
		}
	}
	return want, err
}

func interfaceAddresses() ([]netip.Addr, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var ips []netip.Addr
	for _, a := range addrs {
		if prefix, err := netip.ParsePrefix(a.String()); err == nil {
			ips = append(ips, prefix.Addr().Unmap())
		}
	}
	return ips, nil
}

// advertisedAddresses are where a new device can reach the runner, for a pairing code. A listener
// on every address offers each of the computer's addresses that another computer could reach.
func (s *Server) advertisedAddresses() []string {
	s.mu.Lock()
	listening := slices.Clone(s.listening)
	s.mu.Unlock()
	var addresses []string
	for _, key := range listening {
		host, port, _ := net.SplitHostPort(key)
		if host != "" {
			addresses = append(addresses, key)
			continue
		}
		have, err := s.addresses()
		if err != nil {
			s.log.Warn("couldn't read the computer's addresses", "error", err)
		}
		for _, ip := range have {
			if !ip.IsLoopback() && !ip.IsLinkLocalUnicast() {
				addresses = append(addresses, net.JoinHostPort(ip.String(), port))
			}
		}
	}
	return addresses
}

func (s *Server) acceptTLS(ctx context.Context, l net.Listener, ended chan<- net.Listener) {
	for {
		raw, err := l.Accept()
		if err != nil {
			select {
			case ended <- l:
			case <-ctx.Done():
			}
			return
		}
		s.wg.Go(func() { s.serveTLS(raw) })
	}
}

// serveTLS refuses a host already holding the most connections that haven't signed in, then
// completes the TLS handshake and serves the connection.
func (s *Server) serveTLS(raw net.Conn) {
	host := hostOf(raw.RemoteAddr())
	s.mu.Lock()
	admitted := !s.stopping && s.unauthenticated[host] < maxUnauthenticatedPerHost
	if admitted {
		s.unauthenticated[host]++
	}
	s.mu.Unlock()
	if !admitted {
		s.log.Warn("refused a connection from a host holding too many that haven't signed in", "address", host)
		_ = raw.Close()
		return
	}

	conn := tls.Server(raw, s.Network.Identity.ServerConfig())
	ctx, cancel := context.WithTimeout(context.Background(), handshakeTimeout)
	defer cancel()
	if err := conn.HandshakeContext(ctx); err != nil {
		s.mu.Lock()
		s.releaseUnauthenticated(host)
		s.mu.Unlock()
		_ = raw.Close()
		return
	}
	s.serve(conn, raw.RemoteAddr().String(), host)
}

// listenersChanged wakes the listeners after the settings that choose them change.
func (s *Server) listenersChanged() {
	select {
	case s.networkChanged <- struct{}{}:
	default:
	}
}
