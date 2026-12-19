package socket

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/protocol"
)

// within fails the test when do takes as long as it would waiting for the client.
func within(t *testing.T, what string, do func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		do()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s waited for the client", what)
	}
}

func TestSendingNeverWaitsForAClientThatStoppedReading(t *testing.T) {
	// Arrange
	raw, client := net.Pipe()
	out := newOutbox(raw)
	big, _ := json.Marshal(strings.Repeat("a", behindAfter/4))
	sent := make(chan struct{})

	// Act
	within(t, "sending", func() {
		for range 8 {
			out.add(outgoing{method: "session/event", params: big})
		}
		out.add(outgoing{sent: func() { close(sent) }})
	})
	wasBehind := out.behind()
	read := 0
	for range 8 {
		body, err := protocol.ReadMessage(client, protocol.MaxMessageSize)
		if err != nil {
			t.Fatal(err)
		}
		var m request
		if json.Unmarshal(body, &m) == nil && m.Method == "session/event" {
			read++
		}
	}
	within(t, "the callback", func() { <-sent })

	// Assert
	if !wasBehind || out.behind() {
		t.Errorf("behind was %v with the messages waiting and %v after", wasBehind, out.behind())
	}
	if read != 8 {
		t.Errorf("the client read %d events, want 8", read)
	}
	_ = client.Close()
	out.finish(time.Second)
}

func TestAClientTooFarBehindIsToldAndItsMessagesDropped(t *testing.T) {
	// Arrange
	raw, client := net.Pipe()
	out := newOutbox(raw)
	closing := make(chan struct{})
	out.tooSlow = func() {
		out.finish(5*time.Second, closingNotice("tooSlow"))
		_ = raw.Close()
		close(closing)
	}
	chunk := make([]byte, 15<<20)

	// Act
	out.add(outgoing{body: chunk})
	// Once its length arrives, the first message is on its way.
	length := make([]byte, 4)
	_, err := io.ReadFull(client, length)
	for range tooSlowAfter/len(chunk) + 2 {
		out.add(outgoing{body: chunk})
	}
	_, errRest := io.ReadFull(client, make([]byte, len(chunk)))
	second, err2 := protocol.ReadMessage(client, protocol.MaxMessageSize)
	_, err3 := protocol.ReadMessage(client, protocol.MaxMessageSize)
	within(t, "closing", func() { <-closing })

	// Assert
	if err != nil || errRest != nil || err2 != nil {
		t.Fatalf("reading answered %v, %v, and %v", err, errRest, err2)
	}
	var m request
	if json.Unmarshal(second, &m) != nil || m.Method != "connection/closing" {
		t.Errorf("after the message on its way came %.80s, want connection/closing", second)
	}
	if !errors.Is(err3, io.EOF) {
		t.Errorf("the connection then gave %v, want its end", err3)
	}
}
