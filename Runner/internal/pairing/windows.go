// Package pairing is the runner's pairing windows, the codes that carry one to a new device, and
// asking the person at the runner's computer before one opens (Protocol/spec.md §5 and §12).
package pairing

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/authentication"
)

// Lifetime is how long a pairing window stays open unused.
const Lifetime = 5 * time.Minute

const codePrefix = "trestle-pair-1."

// Code is what a pairing code carries to the new device.
type Code struct {
	Name      string   `json:"name"`
	Addresses []string `json:"addresses"`
	KeyHash   string   `json:"keyHash"`
	Token     string   `json:"token"`
	ExpiresAt string   `json:"expiresAt"`
}

// String is the code as a person copies it or a QR code carries it.
func (c Code) String() string {
	body, _ := json.Marshal(c)
	return codePrefix + base64.RawURLEncoding.EncodeToString(body)
}

// ErrBadCode is returned for text that isn't a pairing code.
var ErrBadCode = errors.New("pairing: that isn't a Trestle pairing code")

// ParseCode reads a pairing code.
func ParseCode(s string) (Code, error) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(s), codePrefix)
	if !ok {
		return Code{}, ErrBadCode
	}
	body, err := base64.RawURLEncoding.DecodeString(rest)
	if err != nil {
		return Code{}, ErrBadCode
	}
	var c Code
	if json.Unmarshal(body, &c) != nil || c.Token == "" || c.KeyHash == "" || len(c.Addresses) == 0 {
		return Code{}, ErrBadCode
	}
	return c, nil
}

// Window is an open pairing window.
type Window struct {
	ID      string
	Token   string
	Expires time.Time
	// Opener is who opened the window, told when a device pairs through it.
	Opener any
	// ForRunner is whether the window pairs another runner, which then acts as a device.
	ForRunner bool
}

// Windows are the open pairing windows. They're kept in memory only, so restarting the runner
// closes them.
type Windows struct {
	now func() time.Time

	mu   sync.Mutex
	open map[string]Window
}

// NewWindows makes an empty set of windows that tells time with now.
func NewWindows(now func() time.Time) *Windows {
	return &Windows{now: now, open: map[string]Window{}}
}

// Open opens a window with a new one-time token.
func (w *Windows) Open(opener any, forRunner bool) Window {
	win := Window{ID: authentication.ID("pw_"), Token: authentication.Random(), Expires: w.now().Add(Lifetime), Opener: opener, ForRunner: forRunner}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.dropExpired()
	w.open[win.ID] = win
	return win
}

// Close closes a window before it's used.
func (w *Windows) Close(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.open, id)
}

// Find returns the window the token opens, without using it up.
func (w *Windows) Find(token string) (Window, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.find(token)
}

// Take uses up the token, closing its window, and returns the window.
func (w *Windows) Take(token string) (Window, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	win, ok := w.find(token)
	if ok {
		delete(w.open, win.ID)
	}
	return win, ok
}

func (w *Windows) find(token string) (Window, bool) {
	w.dropExpired()
	for _, win := range w.open {
		if subtle.ConstantTimeCompare([]byte(win.Token), []byte(token)) == 1 {
			return win, true
		}
	}
	return Window{}, false
}

func (w *Windows) dropExpired() {
	now := w.now()
	for id, win := range w.open {
		if !now.Before(win.Expires) {
			delete(w.open, id)
		}
	}
}
