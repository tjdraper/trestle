package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

// failingAfter serves the bytes it holds, then fails, so a test can tell whether a reader
// went past them.
type failingAfter struct{ data []byte }

func (f *failingAfter) Read(p []byte) (int, error) {
	if len(f.data) == 0 {
		return 0, errors.New("read past the length prefix")
	}
	n := copy(p, f.data)
	f.data = f.data[n:]
	return n, nil
}

func prefix(size uint32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], size)
	return b[:]
}

func TestReadMessageRefusesAnOversizedMessageWithoutReadingIt(t *testing.T) {
	// Arrange
	r := &failingAfter{data: prefix(MaxUnauthenticatedMessageSize + 1)}

	// Act
	_, err := ReadMessage(r, MaxUnauthenticatedMessageSize)

	// Assert
	if !errors.Is(err, ErrMessageTooLarge) {
		t.Errorf("got %v, want ErrMessageTooLarge", err)
	}
}

func TestReadMessageAcceptsAMessageAtTheLimit(t *testing.T) {
	// Arrange
	body := bytes.Repeat([]byte(" "), MaxUnauthenticatedMessageSize)
	r := bytes.NewReader(append(prefix(MaxUnauthenticatedMessageSize), body...))

	// Act
	got, err := ReadMessage(r, MaxUnauthenticatedMessageSize)

	// Assert
	if err != nil || len(got) != len(body) {
		t.Errorf("got %d bytes and %v, want %d bytes", len(got), err, len(body))
	}
}

func TestReadMessageRefusesAnEmptyMessage(t *testing.T) {
	// Arrange
	r := bytes.NewReader(prefix(0))

	// Act
	_, err := ReadMessage(r, MaxMessageSize)

	// Assert
	if !errors.Is(err, ErrEmptyMessage) {
		t.Errorf("got %v, want ErrEmptyMessage", err)
	}
}

func TestReadMessageReportsATruncatedBody(t *testing.T) {
	// Arrange
	r := bytes.NewReader(append(prefix(10), []byte("{}")...))

	// Act
	_, err := ReadMessage(r, MaxMessageSize)

	// Assert
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("got %v, want io.ErrUnexpectedEOF", err)
	}
}

func TestReadMessageReadsMessagesInTurn(t *testing.T) {
	// Arrange
	var wire bytes.Buffer
	for _, body := range []string{`{"a":1}`, `{"b":2}`} {
		if err := WriteMessage(&wire, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}

	// Act
	first, err1 := ReadMessage(&wire, MaxMessageSize)
	second, err2 := ReadMessage(&wire, MaxMessageSize)

	// Assert
	if err1 != nil || err2 != nil || string(first) != `{"a":1}` || string(second) != `{"b":2}` {
		t.Errorf("got %q (%v) and %q (%v)", first, err1, second, err2)
	}
}
