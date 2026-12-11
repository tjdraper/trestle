// Package protocol holds the Trestle protocol's framing and its list of messages, as
// Protocol/spec.md defines them.
package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	// MaxMessageSize is the largest message on a local or signed-in connection.
	MaxMessageSize = 16 << 20

	// MaxUnauthenticatedMessageSize is the largest message on a TLS connection that hasn't
	// signed in, so a stranger can't make the runner read much.
	MaxUnauthenticatedMessageSize = 64 << 10
)

var (
	// ErrEmptyMessage is returned for a message whose length is zero.
	ErrEmptyMessage = errors.New("protocol: empty message")

	// ErrMessageTooLarge is returned for a message over the limit, before its body is read.
	ErrMessageTooLarge = errors.New("protocol: message too large")
)

// ReadMessage reads one length-prefixed message of at most limit bytes. It checks the
// length before reading the body, so a message over the limit is never read.
func ReadMessage(r io.Reader, limit int) ([]byte, error) {
	var prefix [4]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return nil, fmt.Errorf("protocol: reading a message's length: %w", err)
	}
	size := binary.BigEndian.Uint32(prefix[:])
	if size == 0 {
		return nil, ErrEmptyMessage
	}
	if int64(size) > int64(limit) {
		return nil, fmt.Errorf("%w: %d bytes, limit %d", ErrMessageTooLarge, size, limit)
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, fmt.Errorf("protocol: reading a %d-byte message: %w", size, err)
	}
	return body, nil
}

// WriteMessage writes body with its length prefix, refusing one the other side would refuse.
func WriteMessage(w io.Writer, body []byte) error {
	if len(body) == 0 {
		return ErrEmptyMessage
	}
	if len(body) > MaxMessageSize {
		return fmt.Errorf("%w: %d bytes, limit %d", ErrMessageTooLarge, len(body), MaxMessageSize)
	}
	framed := make([]byte, 4+len(body))
	binary.BigEndian.PutUint32(framed, uint32(len(body))) //nolint:gosec // G115: checked against MaxMessageSize above.
	copy(framed[4:], body)
	if _, err := w.Write(framed); err != nil {
		return fmt.Errorf("protocol: writing a %d-byte message: %w", len(body), err)
	}
	return nil
}
