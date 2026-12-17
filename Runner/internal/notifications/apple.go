package notifications

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/store"
)

// The environments a push token belongs to: TestFlight builds use production, and Debug builds
// the sandbox.
const (
	production = "production"
	sandbox    = "sandbox"
)

var appleHosts = map[string]string{
	production: "https://api.push.apple.com",
	sandbox:    "https://api.sandbox.push.apple.com",
}

// rejectedError is Apple refusing a push, with the reason it gave.
type rejectedError struct {
	status int
	reason string
}

func (e *rejectedError) Error() string {
	return "Apple's push service answered " + strconv.Itoa(e.status) + " " + e.reason
}

// deadToken is whether Apple says the push token will never work again.
func (e *rejectedError) deadToken() bool {
	return e.status == http.StatusGone || e.reason == "BadDeviceToken" || e.reason == "DeviceTokenNotForTopic"
}

func (e *rejectedError) temporary() bool {
	return e.status == http.StatusTooManyRequests || e.status >= 500
}

// tokenLife is how long a provider token is used. Apple takes one for an hour, and refuses a
// sender that makes a new one more than every 20 minutes.
const tokenLife = 40 * time.Minute

// keepFor is how long Apple holds a push for a device it can't reach, such as a phone that's off.
const keepFor = 24 * time.Hour

// apple sends pushes to Apple's push service over HTTP/2.
type apple struct {
	client *http.Client
	hosts  map[string]string
	now    func() time.Time
	// retryAfter are the waits before trying again when Apple can't be reached or is busy.
	retryAfter []time.Duration

	mu       sync.Mutex
	signedBy *Key
	signedAt time.Time
	token    string
}

func newApple() *apple {
	return &apple{
		client: &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			ForceAttemptHTTP2: true,
			TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS13},
			IdleConnTimeout:   10 * time.Minute,
		}},
		hosts:      appleHosts,
		now:        time.Now,
		retryAfter: []time.Duration{2 * time.Second, 15 * time.Second, time.Minute},
	}
}

// providerToken returns the token to send with key, reusing the last one while it's fresh.
func (a *apple) providerToken(key *Key) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if a.signedBy == key && now.Sub(a.signedAt) < tokenLife {
		return a.token, nil
	}
	token, err := key.token(now)
	if err != nil {
		return "", err
	}
	a.signedBy, a.signedAt, a.token = key, now, token
	return token, nil
}

// send pushes payload to a device, trying again when Apple can't be reached or is busy. A push
// with the same collapseID replaces the one before it.
func (a *apple) send(ctx context.Context, key *Key, to store.PushToken, collapseID string, payload []byte, retry bool) error {
	for attempt := 0; ; attempt++ {
		err := a.post(ctx, key, to, collapseID, payload)
		var rejected *rejectedError
		if err == nil || !retry || attempt >= len(a.retryAfter) || errors.As(err, &rejected) && !rejected.temporary() {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(a.retryAfter[attempt]):
		}
	}
}

func (a *apple) post(ctx context.Context, key *Key, to store.PushToken, collapseID string, payload []byte) error {
	token, err := a.providerToken(key)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.hosts[to.Environment]+"/3/device/"+to.Token, bytes.NewReader(payload))
	if err != nil {
		return errors.New("making a push request failed")
	}
	req.Header.Set("Authorization", "bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Apns-Topic", to.Topic)
	req.Header.Set("Apns-Push-Type", "alert")
	req.Header.Set("Apns-Priority", "10")
	req.Header.Set("Apns-Expiration", strconv.FormatInt(a.now().Add(keepFor).Unix(), 10))
	req.Header.Set("Apns-Collapse-Id", collapseID)
	res, err := a.client.Do(req)
	if err != nil {
		// The error's own text has the URL, which holds the device's push token.
		return fmt.Errorf("reaching Apple's push service: %w", withoutURL(err))
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusOK {
		return nil
	}
	var answer struct {
		Reason string `json:"reason"`
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	_ = json.Unmarshal(body, &answer)
	return &rejectedError{status: res.StatusCode, reason: answer.Reason}
}
