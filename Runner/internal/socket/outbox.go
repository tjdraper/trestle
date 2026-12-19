package socket

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/protocol"
)

const (
	// behindAfter is how much can wait for a client before its sessions stop sending it live
	// notifications (spec §9, Positions and reconnecting).
	behindAfter = 1 << 20
	// tooSlowAfter is how much can wait before the runner closes the connection. It leaves room for
	// the whole of a long session, which a client without `pieces` gets at once.
	tooSlowAfter = 128 << 20
)

// outbox holds what's waiting to be written to a connection, so nothing that sends to a client
// waits for its network. One goroutine writes it, in order.
type outbox struct {
	raw net.Conn
	// tooSlow is called once, on a goroutine of its own, when too much waits.
	tooSlow func()

	mu      sync.Mutex
	changed *sync.Cond
	items   []outgoing
	// bytes counts items and the message being written.
	bytes    int
	closed   bool
	overfull bool
	written  chan struct{}
}

// outgoing is a whole message in body, or a notification whose params are encoded already. Those
// are shared with the session's stream, so a long replay waits here without being copied.
type outgoing struct {
	body   []byte
	method string
	params json.RawMessage
	// sent, alone, is called once everything before it was written.
	sent func()
}

func (o outgoing) size() int { return len(o.body) + len(o.params) }

func (o outgoing) encoded() []byte {
	if o.body != nil {
		return o.body
	}
	method, _ := json.Marshal(o.method)
	body := make([]byte, 0, len(o.params)+len(method)+48)
	body = append(body, `{"jsonrpc":"2.0","method":`...)
	body = append(body, method...)
	body = append(body, `,"params":`...)
	body = append(body, o.params...)
	return append(body, '}')
}

func newOutbox(raw net.Conn) *outbox {
	o := &outbox{raw: raw, written: make(chan struct{})}
	o.changed = sync.NewCond(&o.mu)
	go o.write()
	return o
}

func (o *outbox) add(item outgoing) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed || o.overfull {
		return
	}
	if o.bytes+item.size() > tooSlowAfter {
		o.overfull = true
		o.items = nil
		if o.tooSlow != nil {
			go o.tooSlow()
		}
		return
	}
	o.items = append(o.items, item)
	o.bytes += item.size()
	o.changed.Broadcast()
}

// addWhenRoom waits until the client isn't behind, for a relay, which can hold up the runner it
// relays from.
func (o *outbox) addWhenRoom(body []byte) {
	o.mu.Lock()
	for o.bytes > behindAfter && !o.closed {
		o.changed.Wait()
	}
	o.mu.Unlock()
	o.add(outgoing{body: body})
}

func (o *outbox) behind() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.bytes > behindAfter
}

// finish writes what's waiting and then last, for at most timeout, and takes nothing more.
func (o *outbox) finish(timeout time.Duration, last ...outgoing) {
	o.mu.Lock()
	if !o.closed {
		o.items = append(o.items, last...)
	}
	o.closed = true
	_ = o.raw.SetWriteDeadline(time.Now().Add(timeout))
	o.changed.Broadcast()
	o.mu.Unlock()
	<-o.written
}

// write writes messages until finish. A failed write shows up as a failed read on the connection,
// which ends it, so the rest is dropped here without saying so.
func (o *outbox) write() {
	defer close(o.written)
	w := bufio.NewWriterSize(o.raw, 64<<10)
	failed := false
	for {
		o.mu.Lock()
		for len(o.items) == 0 && !o.closed {
			o.changed.Wait()
		}
		if len(o.items) == 0 {
			o.mu.Unlock()
			return
		}
		item := o.items[0]
		o.items[0] = outgoing{}
		o.items = o.items[1:]
		last := len(o.items) == 0
		o.mu.Unlock()

		if !failed && item.sent == nil {
			// A message over the limit is left out, and the connection goes on.
			err := protocol.WriteMessage(w, item.encoded())
			failed = err != nil && !errors.Is(err, protocol.ErrMessageTooLarge)
		}
		if !failed && (last || item.sent != nil) {
			failed = w.Flush() != nil
		}
		o.mu.Lock()
		o.bytes -= item.size()
		o.changed.Broadcast()
		o.mu.Unlock()
		if item.sent != nil && !failed {
			item.sent()
		}
	}
}
