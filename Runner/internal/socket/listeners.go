package socket

import (
	"context"
	"crypto/tls"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/settings"
)

const (
	// lookForAddressesEvery is how soon an address that appears after the runner starts, such as
	// Tailscale's after logging in, is listened on.
	lookForAddressesEvery = 5 * time.Second
	handshakeTimeout      = 10 * time.Second
	// maxUnauthenticatedPerHost is how many TLS connections one host can hold before signing in.
	maxUnauthenticatedPerHost = 8
)

// listen keeps a TLS listener on each address the settings choose that the computer has, until
// ctx is cancelled.
func (s *Server) listen(ctx context.Context) {
	listeners := map[string]net.Listener{}
	ended := make(chan net.Listener)
	failed := map[string]string{}
	ticker := time.NewTicker(lookForAddressesEvery)
	defer ticker.Stop()
	for {
		s.reconcileListeners(ctx, listeners, ended, failed)
		select {
		case <-ctx.Done():
			for _, l := range listeners {
				_ = l.Close()
			}
			return
		case <-ticker.C:
		case <-s.networkChanged:
		case l := <-ended:
			for key, open := range listeners {
				if open == l {
					delete(listeners, key)
				}
			}
		}
	}
}

func (s *Server) reconcileListeners(ctx context.Context, listeners map[string]net.Listener, ended chan<- net.Listener, failed map[string]string) {
	want := s.wantedListeners()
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
			// Logged once until it changes, since it's tried again every few seconds.
			if failed[key] != err.Error() {
				s.log.Warn("couldn't listen", "address", key, "error", err)
				failed[key] = err.Error()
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

// wantedListeners are the addresses to listen on: those chosen that the computer has now.
func (s *Server) wantedListeners() []string {
	chosen := s.Settings.Get()
	port := strconv.Itoa(chosen.ListenPort)
	if slices.Contains(chosen.ListenAddresses, settings.ListenEverywhere) {
		return []string{net.JoinHostPort("", port)}
	}
	have := interfaceAddresses()
	var want []string
	for _, a := range chosen.ListenAddresses {
		if ip, err := netip.ParseAddr(a); err == nil && slices.Contains(have, ip) {
			want = append(want, net.JoinHostPort(a, port))
		}
	}
	return want
}

func interfaceAddresses() []netip.Addr {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var ips []netip.Addr
	for _, a := range addrs {
		if prefix, err := netip.ParsePrefix(a.String()); err == nil {
			ips = append(ips, prefix.Addr().Unmap())
		}
	}
	return ips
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
		for _, ip := range interfaceAddresses() {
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
