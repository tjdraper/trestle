// Package notifications tells paired devices when a session needs a person or finishes, through
// Apple's push service, and keeps which notifications each device wants (Protocol/spec.md §12).
package notifications

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
	"github.com/tjdraper/trestle/Runner/internal/sessions"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// settleDelay is how long most news waits before it's pushed, for someone to see it where they are or
// for another turn to start. It's also how long someone who left a computer still counts as there.
const settleDelay = 30 * time.Second

// Notifier pushes what happens in sessions to the devices that want it.
type Notifier struct {
	ctx    context.Context
	store  *store.Store
	keys   devicekeys.Keys
	runner string
	log    *slog.Logger
	apple  *apple
	// stillNews is whether nobody has dealt with what news is about since it was told.
	stillNews   func(sessions.News) bool
	people      *people
	settleDelay time.Duration
	now         func() time.Time
	// buildsChanged asks the build watcher to look again.
	buildsChanged chan struct{}

	wg sync.WaitGroup

	mu  sync.Mutex
	key *Key
	// held stops the push held back for each session, and each form outside any session, by the
	// news's subject.
	held map[string]context.CancelFunc
}

// New makes a notifier for the runner named runner, which keeps its key in keys. stillNews is whether
// nobody has dealt with what news is about since it was told.
func New(ctx context.Context, db *store.Store, keys devicekeys.Keys, runner string, stillNews func(sessions.News) bool, log *slog.Logger) *Notifier {
	return &Notifier{
		ctx: ctx, store: db, keys: keys, runner: runner, log: log, apple: newApple(), stillNews: stillNews,
		people: newPeople(), settleDelay: settleDelay, now: time.Now, buildsChanged: make(chan struct{}, 1), held: map[string]context.CancelFunc{},
	}
}

// Wait waits for pushes under way to stop, once the notifier's context is cancelled.
func (n *Notifier) Wait() { n.wg.Wait() }

// SetAtComputer says whether a person is at the computer at the other end of connection, where the
// app shows notifications of its own. A connection that ends has nobody there.
func (n *Notifier) SetAtComputer(connection any, isThere bool) {
	if n.people.set(connection, isThere) {
		n.log.Info("whether anyone is at a computer changed", "anyone", isThere)
	}
}

// SessionNews pushes news of a session, or of a form outside any session, to every device that
// wants it. While someone is at a computer, a session that needs them waits a moment, and one that
// finished waits until they leave. It returns at once, since a session calls it while it's locked.
func (n *Notifier) SessionNews(news sessions.News) {
	subject := news.Subject()
	n.mu.Lock()
	defer n.mu.Unlock()
	// Whatever was held back for the session is old news now.
	if stop := n.held[subject]; stop != nil {
		stop()
		delete(n.held, subject)
	}
	if news.Watched && !news.NeedsYou {
		return
	}
	// A window left open doesn't mean anyone is at it, so what's watched is pushed too.
	if news.NeedsYou && !news.Watched && !n.people.anyone(n.settleDelay) {
		n.wg.Go(func() { n.push(news) })
		return
	}
	ctx, stop := context.WithCancel(n.ctx)
	n.held[subject] = stop
	n.wg.Go(func() {
		defer stop()
		n.pushLater(ctx, news)
	})
}

func (n *Notifier) pushLater(ctx context.Context, news sessions.News) {
	started := time.Now()
	select {
	case <-ctx.Done():
		return
	case <-time.After(n.settleDelay):
	}
	if !news.NeedsYou && !n.people.waitUntilAway(ctx, n.settleDelay) {
		return
	}
	isStillNews := n.stillNews(news)
	n.log.Info("held a push", "needsYou", news.NeedsYou, "duration", time.Since(started).Round(time.Second), "stillNews", isStillNews)
	if isStillNews && ctx.Err() == nil {
		n.push(news)
	}
}

func (n *Notifier) push(news sessions.News) {
	devices, err := n.store.PushDevices(n.ctx)
	if err != nil {
		n.log.Error("couldn't list the devices to notify", "error", err)
		return
	}
	kind := "finished"
	if news.NeedsYou {
		kind = "needsYou"
	}
	var wanting []store.PushDevice
	for _, d := range devices {
		if news.NeedsYou && d.Choices.NeedsYou || !news.NeedsYou && d.Choices.Finished {
			wanting = append(wanting, d)
		}
	}
	if len(wanting) == 0 {
		return
	}
	key, err := n.currentKey()
	if err != nil {
		n.log.Error("couldn't read the push key", "error", err)
		return
	}
	if key == nil {
		n.log.Info("didn't push, since the runner has no push key", "kind", kind, "devices", len(wanting))
		return
	}
	// A harness titles a session from its first prompt, which can run to several lines.
	title := strings.Join(strings.Fields(news.Title), " ")
	if title == "" {
		title = "Untitled Session"
	}
	about := map[string]string{"sessionId": news.SessionID}
	if news.FormID != "" {
		about = map[string]string{"lineId": news.LineID, "formId": news.FormID}
	}
	for _, d := range wanting {
		n.wg.Go(func() {
			started := time.Now()
			err := n.apple.send(n.ctx, key, d.Push, collapseID(news.Subject()), n.payload(d.DeviceID, kind, title, news.What, maps.Clone(about)), true)
			n.sent(d, kind, err, time.Since(started))
		})
	}
}

// sent logs how a push went, and forgets a push token Apple says is dead.
func (n *Notifier) sent(d store.PushDevice, kind string, err error, took time.Duration) {
	var rejected *rejectedError
	switch {
	case err == nil:
		n.log.Info("pushed a notification", "kind", kind, "duration", took.Round(time.Millisecond))
	case n.ctx.Err() != nil:
	case errors.As(err, &rejected):
		n.log.Warn("Apple refused a push", "kind", kind, "status", rejected.status, "reason", rejected.reason)
		if rejected.deadToken() {
			if err := n.store.ForgetPush(n.ctx, d.DeviceID, d.Push.Token); err != nil {
				n.log.Error("couldn't forget a push token", "error", err)
			}
		}
	default:
		n.log.Warn("couldn't push a notification", "kind", kind, "error", err)
	}
}

// maxTitle keeps the payload well under Apple's 4 KiB.
const maxTitle = 200

// payload is a push's body, with about added to its trestle fields.
func (n *Notifier) payload(deviceID, kind, title, what string, about map[string]string) []byte {
	if runes := []rune(title); len(runes) > maxTitle {
		title = string(runes[:maxTitle-1]) + "…"
	}
	if about == nil {
		about = map[string]string{}
	}
	about["deviceId"], about["kind"] = deviceID, kind
	aps := map[string]any{"alert": map[string]string{"title": title, "subtitle": n.runner, "body": what}, "sound": "default"}
	if sessionID := about["sessionId"]; sessionID != "" {
		aps["thread-id"] = sessionID
	}
	body, _ := json.Marshal(map[string]any{"aps": aps, "trestle": about})
	return body
}

// collapseID is the same for every push about a session or form. Apple allows 64 bytes, and a
// harness can name its sessions as it likes.
func collapseID(subject string) string {
	sum := sha256.Sum256([]byte(subject))
	return hex.EncodeToString(sum[:16])
}

// Status is what notifications/get answers.
type Status struct {
	Notifications store.NotificationChoices `json:"notifications"`
	Push          PushStatus                `json:"push"`
}

// PushStatus is what the runner has for pushing to a device.
type PushStatus struct {
	KeyID      *string `json:"keyId"`
	Registered bool    `json:"registered"`
}

// Status returns a device's choices, and what the runner has for pushing to it.
func (n *Notifier) Status(ctx context.Context, deviceID string) (Status, error) {
	choices, registered, err := n.store.NotificationChoices(ctx, deviceID)
	if err != nil {
		return Status{}, err
	}
	key, err := n.currentKey()
	if err != nil {
		return Status{}, err
	}
	status := Status{Notifications: choices, Push: PushStatus{Registered: registered}}
	if key != nil {
		status.Push.KeyID = &key.KeyID
	}
	return status, nil
}

// Choose changes which notifications a device gets.
func (n *Notifier) Choose(ctx context.Context, deviceID string, changes store.ChoiceChanges) error {
	return n.store.ChooseNotifications(ctx, deviceID, changes)
}

var (
	pushToken = regexp.MustCompile(`^([0-9a-fA-F]{2}){16,100}$`)
	bundleID  = regexp.MustCompile(`^[A-Za-z0-9.-]{1,255}$`)
)

// Register keeps where Apple's push service reaches a device. Each part goes into a request to
// Apple, so nothing but the form it should have gets through.
func (n *Notifier) Register(ctx context.Context, deviceID string, push store.PushToken) error {
	if !pushToken.MatchString(push.Token) || !bundleID.MatchString(push.Topic) || push.Environment != production && push.Environment != sandbox {
		return &InvalidError{"notifications/register needs token in hexadecimal, environment production or sandbox, and topic."}
	}
	return n.store.RegisterPush(ctx, deviceID, push)
}

// SetKey keeps the key the runner signs in to Apple's push service with, replacing any it had.
func (n *Notifier) SetKey(keyID, teamID, text string) error {
	key, err := ParseKey(keyID, teamID, text)
	if err != nil {
		return err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := saveKey(n.keys, key); err != nil {
		return err
	}
	n.key = key
	n.log.Info("push key set")
	return nil
}

// RemoveKey forgets the runner's push key.
func (n *Notifier) RemoveKey() error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.keys.Delete(keyName); err != nil {
		return err
	}
	n.key = nil
	n.log.Info("push key removed")
	return nil
}

// currentKey returns the runner's push key, reading it the first time it's needed, or nil when
// there's none.
func (n *Notifier) currentKey() (*Key, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.key == nil {
		key, err := loadKey(n.keys)
		if err != nil {
			return nil, err
		}
		n.key = key
	}
	return n.key, nil
}

// TestError is why a test notification didn't go out, as pushFailed's data carries it.
type TestError struct {
	Message string `json:"-"`
	Reason  string `json:"reason"`
	Apple   string `json:"apple,omitempty"`
}

func (e *TestError) Error() string { return e.Message }

// Test pushes a notification to one device, and returns once Apple has taken it.
func (n *Notifier) Test(ctx context.Context, deviceID string) error {
	devices, err := n.store.PushDevices(ctx)
	if err != nil {
		return err
	}
	var device *store.PushDevice
	for _, d := range devices {
		if d.DeviceID == deviceID {
			device = &d
		}
	}
	if device == nil {
		return &TestError{Message: "This device hasn't registered for push notifications.", Reason: "notRegistered"}
	}
	key, err := n.currentKey()
	if err != nil {
		return err
	}
	if key == nil {
		return &TestError{Message: "This runner has no key for Apple's push service.", Reason: "noKey"}
	}
	started := time.Now()
	err = n.apple.send(ctx, key, device.Push, "test", n.payload(deviceID, "test", "Notifications work", "This is a test.", nil), false)
	n.sent(*device, "test", err, time.Since(started))
	var rejected *rejectedError
	switch {
	case errors.As(err, &rejected):
		return &TestError{Message: "Apple refused the notification: " + rejected.reason + ".", Reason: "rejected", Apple: rejected.reason}
	case err != nil:
		return &TestError{Message: "The runner couldn't reach Apple's push service.", Reason: "unreachable"}
	}
	return nil
}

// withoutURL is an HTTP client's error without the URL it names.
func withoutURL(err error) error {
	var failed *url.Error
	if errors.As(err, &failed) {
		return failed.Err
	}
	return err
}
