package socket

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/acp/acptest"
	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/protocol"
	"github.com/tjdraper/trestle/Runner/internal/sessions"
	"github.com/tjdraper/trestle/Runner/internal/settings"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

const (
	longSession  = "claude:aaaaaaaa-0000-4000-8000-000000000001"
	smallSession = "claude:bbbbbbbb-0000-4000-8000-000000000002"
)

// longSessionUpdates is a session of a few megabytes, most of it images. Set
// TRESTLE_MEASURE_SESSION to a file of what `trestle show --json` prints to use a real one, which
// is sent over the slow link measured in F8, with -v to see how long each part takes.
func longSessionUpdates(t *testing.T) []json.RawMessage {
	t.Helper()
	var updates []json.RawMessage
	if path := os.Getenv("TRESTLE_MEASURE_SESSION"); path != "" {
		data, err := os.ReadFile(path) //nolint:gosec // G304: the file the person measuring names.
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(data)) {
			var m struct {
				Params struct {
					Update json.RawMessage `json:"update"`
				} `json:"params"`
			}
			if json.Unmarshal([]byte(line), &m) == nil && m.Params.Update != nil {
				updates = append(updates, m.Params.Update)
			}
		}
		return updates
	}
	image := base64.StdEncoding.EncodeToString(make([]byte, 600<<10))
	for i := range 300 {
		updates = append(updates, json.RawMessage(`{"sessionUpdate":"agent_message_chunk","messageId":"m`+strconv.Itoa(i)+
			`","content":{"type":"text","text":"`+strings.Repeat("a", 1000)+`"}}`))
		if i%100 == 50 {
			updates = append(updates, json.RawMessage(`{"sessionUpdate":"tool_call_update","toolCallId":"t`+strconv.Itoa(i)+
				`","content":[{"type":"content","content":{"type":"image","mimeType":"image/png","data":"`+image+`"}}]}`))
		}
	}
	return updates
}

// startWithLongSession serves a runner whose line has a long session and a small one.
func startWithLongSession(t *testing.T) string {
	t.Helper()
	agentSession := func(id string) string { return strings.TrimPrefix(id, "claude:") }
	step := func(from string, message map[string]any) acptest.Step {
		message["jsonrpc"] = "2.0"
		raw, err := json.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		return acptest.Step{From: from, Message: raw}
	}
	run := []acptest.Step{
		step("client", map[string]any{"id": 1, "method": "initialize", "params": map[string]any{}}),
		step("agent", map[string]any{"id": 1, "result": map[string]any{"protocolVersion": 1, "agentCapabilities": map[string]any{"loadSession": true}}}),
		step("client", map[string]any{"id": 2, "method": "session/new", "params": map[string]any{}}),
		step("agent", map[string]any{"id": 2, "result": map[string]any{"sessionId": agentSession(longSession)}}),
		step("client", map[string]any{"id": 3, "method": "session/new", "params": map[string]any{}}),
		step("agent", map[string]any{"id": 3, "result": map[string]any{"sessionId": agentSession(smallSession)}}),
		step("client", map[string]any{"id": 4, "method": "session/prompt", "params": map[string]any{}}),
	}
	for _, update := range longSessionUpdates(t) {
		run = append(run, step("agent", map[string]any{"method": "session/update", "params": map[string]any{
			"sessionId": agentSession(longSession), "update": update,
		}}))
	}
	run = append(run, step("agent", map[string]any{"id": 4, "result": map[string]any{"stopReason": "end_turn"}}))
	recording, err := json.Marshal(acptest.Recording{Runs: [][]acptest.Step{run}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "recording.json"), recording, 0o600); err != nil {
		t.Fatal(err)
	}
	agent := acptest.New(t, filepath.Join(dir, "recording.json"))
	manifest, _ := json.Marshal(map[string]any{
		"id": "claude", "name": "Claude", "agent": map[string]any{"command": agent.Command, "env": agent.Env},
		"oversight": map[string]any{"modes": []string{"default"}},
	})
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	mf, err := lines.ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	log := slog.New(slog.DiscardHandler)
	registry := lines.NewRegistry(ctx, []lines.Manifest{mf}, lines.Options{
		Version: "test", Log: log, RestartDelay: time.Second,
		Environment: func(context.Context) ([]string, error) { return []string{"PATH=/usr/bin:/bin"}, nil },
	})
	db, err := store.Open(ctx, filepath.Join(dir, "trestle.db"))
	if err != nil {
		t.Fatal(err)
	}
	keeper, err := settings.Load(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	coordinator := sessions.New(ctx, registry, db, keeper, log)
	t.Cleanup(func() {
		cancel()
		coordinator.Wait()
		registry.Close()
		_ = db.Close()
	})
	path, _ := start(t, func(s *Server) {
		s.Lines, s.Sessions, s.Settings = registry, coordinator, keeper
	})

	c := newTestClient(t, dial(t, path), false)
	for range 2 {
		c.call("session/new", map[string]any{"lineId": "claude", "cwd": dir})
	}
	c.call("session/prompt", map[string]any{
		"sessionId": longSession, "idempotencyKey": "go", "prompt": []any{map[string]any{"type": "text", "text": "go"}},
	})
	c.until("the end of the turn", func(m testMessage) bool {
		return m.Method == "session/state" && m.Params["state"] == "idle"
	})
	return path
}

type testMessage struct {
	ID     any            `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
	Result map[string]any `json:"result"`
	Error  any            `json:"error"`
	size   int
}

// testClient reads what the runner sends as it arrives.
type testClient struct {
	t        *testing.T
	raw      net.Conn
	nextID   int
	messages chan testMessage
	events   int
}

func newTestClient(t *testing.T, raw net.Conn, pieces bool) *testClient {
	t.Helper()
	// dial's deadline is for a few messages, and until has its own.
	_ = raw.SetDeadline(time.Time{})
	c := &testClient{t: t, raw: raw, messages: make(chan testMessage, 100_000)}
	go func() {
		defer close(c.messages)
		for {
			body, err := protocol.ReadMessage(raw, protocol.MaxMessageSize)
			if err != nil {
				return
			}
			m := testMessage{size: len(body)}
			if json.Unmarshal(body, &m) == nil {
				c.messages <- m
			}
		}
	}()
	features := []string{}
	if pieces {
		features = []string{"pieces"}
	}
	c.call("hello", map[string]any{"protocolVersion": 1, "features": features, "interactive": true})
	return c
}

func (c *testClient) send(method string, params map[string]any) float64 {
	c.t.Helper()
	c.nextID++
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": c.nextID, "method": method, "params": params})
	if err := protocol.WriteMessage(c.raw, body); err != nil {
		c.t.Fatal(err)
	}
	return float64(c.nextID)
}

func (c *testClient) until(what string, match func(testMessage) bool) testMessage {
	c.t.Helper()
	deadline := time.After(10 * time.Minute)
	if os.Getenv("TRESTLE_MEASURE_SESSION") == "" {
		deadline = time.After(30 * time.Second)
	}
	for {
		select {
		case m, open := <-c.messages:
			if !open {
				c.t.Fatalf("the connection ended before %s", what)
			}
			if m.Method == "session/event" {
				c.events++
			}
			if match(m) {
				return m
			}
		case <-deadline:
			c.t.Fatalf("never got %s", what)
		}
	}
}

func (c *testClient) answer(id float64) testMessage {
	c.t.Helper()
	return c.until("an answer", func(m testMessage) bool { return m.ID == id })
}

func (c *testClient) call(method string, params map[string]any) map[string]any {
	c.t.Helper()
	m := c.answer(c.send(method, params))
	if m.Error != nil {
		c.t.Fatalf("%s answered %v", method, m.Error)
	}
	return m.Result
}

func caughtUp(id string) func(testMessage) bool {
	return func(m testMessage) bool { return m.Method == "session/caughtUp" && m.Params["sessionId"] == id }
}

// slowLink relays a connection to the runner, giving the client only so many bytes a second, each
// after a delay.
func slowLink(t *testing.T, path string, bytesPerSecond int, delay time.Duration) net.Conn {
	t.Helper()
	client, near := net.Pipe()
	far := dial(t, path)
	_ = far.SetDeadline(time.Time{})
	t.Cleanup(func() { _, _ = client.Close(), far.Close() })
	go func() {
		buffer := make([]byte, 64<<10)
		for {
			n, err := near.Read(buffer)
			if err != nil {
				return
			}
			time.Sleep(delay / 2)
			if _, err := far.Write(buffer[:n]); err != nil {
				return
			}
		}
	}()
	type part struct {
		data []byte
		due  time.Time
	}
	parts := make(chan part, 1000)
	go func() {
		defer close(parts)
		const tick = 20 * time.Millisecond
		for {
			data := make([]byte, int(float64(bytesPerSecond)*tick.Seconds()))
			n, err := far.Read(data)
			if err != nil {
				return
			}
			time.Sleep(tick * time.Duration(n) / time.Duration(len(data)))
			parts <- part{data[:n], time.Now().Add(delay / 2)}
		}
	}()
	go func() {
		for p := range parts {
			time.Sleep(time.Until(p.due))
			if _, err := near.Write(p.data); err != nil {
				return
			}
		}
		_ = near.Close()
	}()
	return client
}

func TestALongSessionOnASlowLinkShowsItsEndFirstAndHoldsUpNobody(t *testing.T) {
	// Arrange
	path := startWithLongSession(t)
	speed, delay := 1_000_000, 20*time.Millisecond
	if os.Getenv("TRESTLE_MEASURE_SESSION") != "" {
		speed, delay = 70_000, 1500*time.Millisecond
	}
	old := newTestClient(t, slowLink(t, path, speed, delay), false)
	phone := newTestClient(t, slowLink(t, path, speed, delay), true)
	mac := newTestClient(t, dial(t, path), false)

	// Act
	began := time.Now()
	oldOpened := old.send("session/open", map[string]any{"sessionId": longSession, "readOnly": true})
	old.answer(oldOpened)
	opened := phone.call("session/open", map[string]any{"sessionId": longSession, "readOnly": true, "tail": 64 << 10})
	answered := time.Since(began)
	phone.until("the end of the session", caughtUp(longSession))
	end := time.Since(began)

	// The Mac opens the same session, while the older app is still being sent all of it.
	macBegan := time.Now()
	mac.call("session/open", map[string]any{"sessionId": longSession, "readOnly": true})
	mac.until("the whole session", caughtUp(longSession))
	macTook := time.Since(macBegan)
	oldStillLoading := len(old.messages) < mac.events

	// A second session opens behind one piece of the first.
	before := opened["earlier"]
	secondBegan := time.Now()
	piece := phone.send("session/earlier", map[string]any{"sessionId": longSession, "before": before, "limit": 128 << 10})
	phone.send("session/open", map[string]any{"sessionId": smallSession, "readOnly": true, "tail": 64 << 10})
	first := phone.answer(piece)
	phone.until("the second session", caughtUp(smallSession))
	second := time.Since(secondBegan)

	count, pieces, bytes := phone.events+len(first.Result["events"].([]any)), 1, first.size
	for earlier := first.Result["earlier"]; earlier != nil; pieces++ {
		m := phone.answer(phone.send("session/earlier", map[string]any{"sessionId": longSession, "before": earlier, "limit": 128 << 10}))
		count, bytes, earlier = count+len(m.Result["events"].([]any)), bytes+m.size, m.Result["earlier"]
	}
	whole := time.Since(began)
	t.Logf("the end: answered in %v, all in %v; the Mac's copy: %v; a second session behind a piece: %v; the rest: %d pieces, %d bytes, done at %v",
		answered, end, macTook, second, pieces, bytes, whole)
	old.until("the whole session", caughtUp(longSession))

	// Assert
	if !oldStillLoading {
		t.Error("the link wasn't slow enough to show the Mac waiting")
	}
	if count != mac.events || old.events != mac.events {
		t.Errorf("the pieces held %d events and the older app got %d, want %d", count, old.events, mac.events)
	}
	if took := time.Since(began); end > took/3 {
		t.Errorf("the end took %v of the %v the whole session takes", end, took)
	}
}
