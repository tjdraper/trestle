package socket

import "context"

// addressWatch follows the computer's addresses while the settings name some of them.
type addressWatch struct {
	server  *Server
	changes <-chan struct{}
	cancel  context.CancelFunc
	// unavailable is whether the system can't say when they change, so they're looked at on a timer.
	unavailable bool
}

// follow watches only while it's wanted, and returns whether it just started.
func (w *addressWatch) follow(ctx context.Context, wanted bool) bool {
	if !wanted {
		w.stop()
		return false
	}
	if w.changes != nil || w.unavailable {
		return false
	}
	watching, cancel := context.WithCancel(ctx)
	changes, err := w.server.watchAddresses(watching)
	if err != nil {
		cancel()
		w.unavailable = true
		w.server.log.Warn("couldn't watch the computer's addresses, so looking at them every few seconds", "error", err)
		return false
	}
	w.changes, w.cancel = changes, cancel
	return true
}

func (w *addressWatch) stop() {
	if w.cancel != nil {
		w.cancel()
	}
	w.changes, w.cancel, w.unavailable = nil, nil, false
}

// ended is for a watch that stopped on its own.
func (w *addressWatch) ended(ctx context.Context) {
	w.stop()
	if ctx.Err() == nil {
		w.unavailable = true
		w.server.log.Warn("watching the computer's addresses stopped, so looking at them every few seconds")
	}
}

// signal wakes whoever reads changes, once for however many come before it's read.
func signal(changes chan<- struct{}) {
	select {
	case changes <- struct{}{}:
	default:
	}
}
