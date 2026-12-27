package tui

import (
	"context"
	"errors"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
)

// gatherFor is how long notifications gather before they're drawn, so a streaming reply redraws the
// screen a few dozen times a second rather than once a chunk.
const gatherFor = 25 * time.Millisecond

const (
	firstRetry = time.Second
	lastRetry  = 30 * time.Second
)

// runnerLink keeps one runner connected, and passes on what it sends.
type runnerLink struct {
	name    string
	isLocal bool
	// paired is the pairing, for a runner on another computer.
	paired pairedrunners.Runner
	dial   func(context.Context) (*client.Client, error)
	send   chan<- tea.Msg
	// keyHash is the runner's key hash, empty for this computer's own until it answers.
	keyHash string

	// What follows belongs to the program's Update, and changes only with the messages below.
	client   *client.Client
	err      error
	gaveUp   bool
	lines    []line
	projects []project
	sessions map[string]summary
	run      int
	cancel   context.CancelFunc
	// toldTo is the connection that was last told whether a person is using this, and toldInUse
	// what it was told.
	toldTo    *client.Client
	toldInUse bool
	// pairingFailures are nil without any, and dismissedFailure is the latest a person dismissed.
	pairingFailures  *pairingFailures
	dismissedFailure time.Time
	// details are what its settings show, kept from the last time they loaded, and detailsErr is why
	// they didn't.
	details    *runnerDetails
	detailsErr error
	// updates are the harness updates started here, by line.
	updates map[string]*harnessUpdate
	// restarting is from when a person restarts it here until its connection closes.
	restarting bool
}

// start connects, until stop. What an earlier start sent is told apart by its run.
func (l *runnerLink) start(ctx context.Context) {
	ctx, l.cancel = context.WithCancel(ctx)
	l.run++
	go l.keep(ctx, l.run)
}

func (l *runnerLink) stop() {
	if l.cancel != nil {
		l.cancel()
	}
	l.run++
	l.client, l.err, l.gaveUp = nil, nil, false
}

// linkUp comes once a runner is connected, with everything it has.
type linkUp struct {
	link     *runnerLink
	run      int
	client   *client.Client
	lines    []line
	projects []project
	sessions []summary
	forms    []sessionNews
	failures *pairingFailures
}

type linkDown struct {
	link *runnerLink
	run  int
	err  error
	// gaveUp is set when trying again can't help, such as once the runner revoked this computer.
	gaveUp bool
}

type linkNews struct {
	link *runnerLink
	run  int
	list []client.Notification
}

func (l *runnerLink) keep(ctx context.Context, run int) {
	wait := firstRetry
	for ctx.Err() == nil {
		up, err := l.connect(ctx)
		if err == nil {
			wait = firstRetry
			up.run = run
			l.post(ctx, up)
			err = l.pump(ctx, up.client, run)
			_ = up.client.Close()
		}
		var refused pairedrunners.Refused
		gaveUp := errors.As(err, &refused)
		l.post(ctx, linkDown{l, run, err, gaveUp})
		if gaveUp {
			return
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
		}
		wait = min(wait*2, lastRetry)
	}
}

func (l *runnerLink) post(ctx context.Context, msg tea.Msg) {
	select {
	case l.send <- msg:
	case <-ctx.Done():
	}
}

func (l *runnerLink) connect(ctx context.Context) (linkUp, error) {
	c, err := l.dial(ctx)
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
		err = errors.New("the runner isn't running")
	}
	if err != nil {
		return linkUp{}, err
	}
	up := linkUp{link: l, client: c}
	if err := up.fill(ctx); err != nil {
		_ = c.Close()
		return linkUp{}, err
	}
	return up, nil
}

func (up *linkUp) fill(ctx context.Context) error {
	var cursor *string
	for {
		params := map[string]any{"subscribe": true}
		if cursor != nil {
			params["cursor"] = *cursor
		}
		var page struct {
			Sessions   []summary `json:"sessions"`
			NextCursor *string   `json:"nextCursor"`
		}
		if err := up.client.Call(ctx, "sessions/list", params, &page); err != nil {
			return err
		}
		up.sessions = append(up.sessions, page.Sessions...)
		if cursor = page.NextCursor; cursor == nil {
			break
		}
	}
	var projects struct {
		Projects []project `json:"projects"`
	}
	if err := up.client.Call(ctx, "projects/list", nil, &projects); err != nil {
		return err
	}
	var lines struct {
		Lines []line `json:"lines"`
	}
	if err := up.client.Call(ctx, "lines/list", nil, &lines); err != nil {
		return err
	}
	var forms struct {
		Forms []sessionNews `json:"forms"`
	}
	if err := up.client.Call(ctx, "lineForms/list", nil, &forms); err != nil {
		return err
	}
	var status runnerStatus
	if err := up.client.Call(ctx, "runner/status", nil, &status); err != nil {
		return err
	}
	up.projects, up.lines, up.forms, up.failures = projects.Projects, lines.Lines, forms.Forms, status.Runner.PairingFailures
	return nil
}

// pump passes on notifications until the connection closes, and returns why it did.
func (l *runnerLink) pump(ctx context.Context, c *client.Client, run int) error {
	for {
		n, err := c.Next(ctx)
		if err != nil {
			return l.closed(c, err)
		}
		list := []client.Notification{n}
		gather, cancel := context.WithTimeout(ctx, gatherFor)
		for {
			n, err := c.Next(gather)
			if err != nil {
				break
			}
			list = append(list, n)
		}
		cancel()
		l.post(ctx, linkNews{l, run, list})
	}
}

func (l *runnerLink) closed(c *client.Client, err error) error {
	switch c.ClosingReason() {
	case "revoked":
		return pairedrunners.Refused("this computer was revoked there; pair with it again to use it")
	case "runnerStopping":
		return errors.New("the runner is restarting")
	}
	if errors.Is(err, client.ErrClosed) {
		return errors.New("the connection closed")
	}
	return err
}

// callTimeout is how long a request can take. Loading a long session through its harness is the
// slowest.
const callTimeout = 2 * time.Minute

// call sends a request in the background, and turns its answer into a message.
func call[T any](c *client.Client, method string, params any, done func(T, error) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		var result T
		if c == nil {
			return done(result, client.ErrClosed)
		}
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		err := c.Call(ctx, method, params, &result)
		return done(result, err)
	}
}
