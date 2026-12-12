package authentication

import (
	"net/netip"
	"sync"
	"time"
)

// Failures past maxFailures within failureWindow lock an address out until the window's first
// failure ages out of it.
const (
	maxFailures   = 5
	failureWindow = 15 * time.Minute
	// maxCounters bounds the memory a flood of addresses can make the runner use.
	maxCounters = 4096
)

// Limiter counts failed sign-ins and pairing attempts per address and per device, never for
// everyone at once, so nobody on the network can lock the real devices out (spec §4).
type Limiter struct {
	now func() time.Time

	mu        sync.Mutex
	addresses map[string][]time.Time
	devices   map[string][]time.Time
}

// NewLimiter makes a limiter that tells time with now.
func NewLimiter(now func() time.Time) *Limiter {
	return &Limiter{now: now, addresses: map[string][]time.Time{}, devices: map[string][]time.Time{}}
}

// AddressBlocked reports how long the address has to wait, or zero when it doesn't.
func (l *Limiter) AddressBlocked(address string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.blocked(l.addresses, addressKey(address))
}

// DeviceBlocked reports how long the device has to wait, or zero when it doesn't.
func (l *Limiter) DeviceBlocked(deviceID string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.blocked(l.devices, deviceID)
}

func (l *Limiter) blocked(counters map[string][]time.Time, key string) time.Duration {
	failures := l.recent(counters, key)
	if len(failures) < maxFailures {
		return 0
	}
	return failures[0].Add(failureWindow).Sub(l.now())
}

// Failed counts a failure for the address, and for the device when it's one the runner knows,
// since counters for made-up device IDs would let anyone fill the limiter.
func (l *Limiter) Failed(address, knownDeviceID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.count(l.addresses, addressKey(address))
	if knownDeviceID != "" {
		l.count(l.devices, knownDeviceID)
	}
}

func (l *Limiter) count(counters map[string][]time.Time, key string) {
	failures := append(l.recent(counters, key), l.now())
	if _, ok := counters[key]; !ok && len(counters) >= maxCounters {
		l.dropOldest(counters)
	}
	counters[key] = failures
}

// recent drops the failures that have aged out of the window, and returns the rest.
func (l *Limiter) recent(counters map[string][]time.Time, key string) []time.Time {
	failures := counters[key]
	cutoff := l.now().Add(-failureWindow)
	for len(failures) > 0 && !failures[0].After(cutoff) {
		failures = failures[1:]
	}
	if len(failures) == 0 {
		delete(counters, key)
		return nil
	}
	counters[key] = failures
	return failures
}

func (l *Limiter) dropOldest(counters map[string][]time.Time) {
	var oldestKey string
	var oldest time.Time
	for key, failures := range counters {
		last := failures[len(failures)-1]
		if oldestKey == "" || last.Before(oldest) {
			oldestKey, oldest = key, last
		}
	}
	delete(counters, oldestKey)
}

// addressKey counts an IPv4 address on its own, and an IPv6 address by its /64, since one
// computer usually holds a whole /64. An IPv4 address mapped into IPv6 counts as IPv4.
func addressKey(address string) string {
	ap, err := netip.ParseAddrPort(address)
	var ip netip.Addr
	if err == nil {
		ip = ap.Addr()
	} else if ip, err = netip.ParseAddr(address); err != nil {
		return address
	}
	ip = ip.Unmap()
	if ip.Is4() {
		return ip.String()
	}
	prefix, err := ip.Prefix(64)
	if err != nil {
		return ip.String()
	}
	return prefix.String()
}
