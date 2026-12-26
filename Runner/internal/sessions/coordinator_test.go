package sessions

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/acp/acptest"
	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/settings"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

func TestMain(m *testing.M) {
	acptest.Main()
	os.Exit(m.Run())
}

const (
	sessionA = "claude:aaaaaaaa-0000-4000-8000-000000000001"
	sessionB = "claude:bbbbbbbb-0000-4000-8000-000000000002"
	sessionC = "claude:cccccccc-0000-4000-8000-000000000003"
)

// startCoordinator runs a coordinator whose one line, claude, plays the recording in testdata.
func startCoordinator(t *testing.T, recording string) *Coordinator {
	t.Helper()
	return startCoordinatorWithMeta(t, recording, nil)
}

// startCoordinatorWithMeta is startCoordinator for a line whose manifest has sessionMeta.
func startCoordinatorWithMeta(t *testing.T, recording string, sessionMeta map[string]any) *Coordinator {
	t.Helper()
	return startCoordinatorWith(t, recording, lineSetup{sessionMeta: sessionMeta})
}

// lineSetup is what startCoordinatorWith gives the line beyond its recording.
type lineSetup struct {
	sessionMeta map[string]any
	// harnessVersion, when set, gives the line a fake harness that says it.
	harnessVersion string
	// offer is what the store kept the line offering before the runner started.
	offer *store.LineOffer
	// log, when set, gets what the coordinator logs.
	log *slog.Logger
	// agent, when set, is given the line's fake agent, so a test can release its holds.
	agent *acptest.Agent
}

// startCoordinatorWith is startCoordinator for a line set up as setup says.
func startCoordinatorWith(t *testing.T, recording string, setup lineSetup) *Coordinator {
	t.Helper()
	agent := acptest.New(t, filepath.Join("testdata", recording))
	if setup.agent != nil {
		*setup.agent = agent
	}
	lineDir := t.TempDir()
	path := "PATH=/usr/bin:/bin"
	var harness map[string]any
	if setup.harnessVersion != "" {
		bin := t.TempDir()
		script := "#!/bin/sh\necho '" + setup.harnessVersion + " (Claude Code)'\n"
		if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: a script the test runs.
			t.Fatal(err)
		}
		path = "PATH=" + bin + ":/usr/bin:/bin"
		harness = map[string]any{"command": "claude", "versionArgs": []string{"--version"}}
	}
	manifest, _ := json.Marshal(map[string]any{
		"id": "claude", "name": "Claude",
		"agent":            map[string]any{"command": agent.Command, "env": agent.Env},
		"harness":          harness,
		"oversight":        map[string]any{"modes": []string{"plan", "default", "bypassPermissions"}},
		"settingsCommands": []string{"plugin"},
		"sessionMeta":      setup.sessionMeta,
	})
	if err := os.WriteFile(filepath.Join(lineDir, "manifest.json"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	mf, err := lines.ReadManifest(lineDir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	registry := lines.NewRegistry(ctx, []lines.Manifest{mf}, lines.Options{
		Version:      "test",
		Log:          slog.New(slog.DiscardHandler),
		Environment:  func(context.Context) ([]string, error) { return []string{path}, nil },
		RestartDelay: 10 * time.Millisecond,
	})
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "trestle.db"))
	if err != nil {
		t.Fatal(err)
	}
	if setup.offer != nil {
		if err := db.SetLineOffer(ctx, "claude", *setup.offer); err != nil {
			t.Fatal(err)
		}
	}
	keeper, err := settings.Load(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	log := setup.log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	m := New(ctx, registry, db, keeper, log)
	m.OfferFolder = filepath.Join(t.TempDir(), "offers")
	m.pollEvery = time.Hour
	t.Cleanup(func() {
		cancel()
		m.Wait()
		registry.Close()
		_ = db.Close()
	})
	return m
}

// follower records what it's sent, as a connection would.
type follower struct {
	name        string
	interactive bool

	mu       sync.Mutex
	received []message
	pieces   bool
	behind   bool
	whenSent []func()
}

type message struct {
	Method string
	Params map[string]any
}

func newFollower(name string, interactive bool) *follower {
	return &follower{name: name, interactive: interactive}
}

func (f *follower) Notify(method string, params any) {
	body, _ := json.Marshal(params)
	var p map[string]any
	_ = json.Unmarshal(body, &p)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.received = append(f.received, message{method, p})
}

func (f *follower) Interactive() bool { return f.interactive }
func (f *follower) Name() string      { return f.name }
func (f *follower) Pieces() bool      { return f.pieces }

func (f *follower) Behind() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.behind
}

func (f *follower) AfterSent(sent func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.behind {
		f.whenSent = append(f.whenSent, sent)
		return
	}
	go sent()
}

// caughtUp has the follower take everything that waited for it.
func (f *follower) caughtUp() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.behind = false
	for _, sent := range f.whenSent {
		go sent()
	}
	f.whenSent = nil
}

func (f *follower) messages() []message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.received)
}

// waitFor waits until one of the follower's messages matches, and returns it.
func (f *follower) waitFor(t *testing.T, what string, match func(message) bool) message {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, m := range f.messages() {
			if match(m) {
				return m
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s never got %s; it got %v", f.name, what, f.messages())
	return message{}
}

// texts are the texts of the follower's events of kind, for the session.
func (f *follower) texts(sessionID, kind string) []string {
	var texts []string
	for _, m := range f.messages() {
		if m.Method != "session/event" || m.Params["sessionId"] != sessionID {
			continue
		}
		u, _ := m.Params["update"].(map[string]any)
		content, _ := u["content"].(map[string]any)
		if u["sessionUpdate"] == kind {
			texts = append(texts, content["text"].(string))
		}
	}
	return texts
}

func isState(sessionID, state string) func(message) bool {
	return func(m message) bool {
		return m.Method == "session/state" && m.Params["sessionId"] == sessionID && m.Params["state"] == state
	}
}

// call runs an operation and returns how it answered.
func call(op func(Answer)) (any, *Error) {
	var result any
	var err *Error
	op(func(r any, e *Error) { result, err = r, e })
	return result, err
}

func prompt(text string) PromptParams {
	block, _ := json.Marshal(map[string]string{"type": "text", "text": text})
	return PromptParams{Prompt: []json.RawMessage{block}, IdempotencyKey: "k_" + text}
}

func TestTwoSessionsStreamAtOnceEachToItsOwnFollowers(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "two-sessions.json")
	ctx := context.Background()
	x, y := newFollower("x", true), newFollower("y", true)
	for _, f := range []*follower{x, y} {
		if _, err := call(func(a Answer) { m.New(ctx, f, "claude", t.TempDir(), a) }); err != nil {
			t.Fatalf("session/new: %v", err)
		}
	}

	// Act
	pa, pb := prompt("go A"), prompt("go B")
	pa.SessionID, pb.SessionID = sessionA, sessionB
	_, errA := call(func(a Answer) { m.Prompt(ctx, x, pa, a) })
	_, errB := call(func(a Answer) { m.Prompt(ctx, y, pb, a) })
	x.waitFor(t, "the end of A's turn", isState(sessionA, StateIdle))
	y.waitFor(t, "the end of B's turn", isState(sessionB, StateIdle))

	// Assert
	if errA != nil || errB != nil {
		t.Fatalf("prompts answered %v and %v", errA, errB)
	}
	if got := x.texts(sessionA, "agent_message_chunk"); !slices.Equal(got, []string{"A one ", "A two"}) {
		t.Errorf("x got A's reply %q", got)
	}
	if got := y.texts(sessionB, "agent_message_chunk"); !slices.Equal(got, []string{"B one ", "B two"}) {
		t.Errorf("y got B's reply %q", got)
	}
	if got := x.texts(sessionB, "agent_message_chunk"); got != nil {
		t.Errorf("x, which follows only A, got B's reply %q", got)
	}
	if got := x.texts(sessionA, "user_message_chunk"); !slices.Equal(got, []string{"go A"}) {
		t.Errorf("x got A's echoed prompt %q", got)
	}
}

func TestFirstAnswerToAPermissionRequestWins(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "permission.json")
	ctx := context.Background()
	mac, phone, agent := newFollower("Trestle on macOS", true), newFollower("Trestle on iOS", true), newFollower("trestle on CLI", false)
	if _, err := call(func(a Answer) { m.New(ctx, mac, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	for _, f := range []*follower{phone, agent} {
		if _, err := call(func(a Answer) { m.Open(ctx, f, OpenParams{SessionID: sessionA}, a) }); err != nil {
			t.Fatal(err)
		}
	}
	p := prompt("clean up")
	p.SessionID = sessionA
	if _, err := call(func(a Answer) { m.Prompt(ctx, mac, p, a) }); err != nil {
		t.Fatal(err)
	}
	requested := phone.waitFor(t, "the permission request", func(m message) bool { return m.Method == "permission/requested" })
	id, _ := requested.Params["permissionId"].(string)
	answer := func(f *follower, option string, byPerson bool) *Error {
		outcome, _ := json.Marshal(map[string]string{"outcome": "selected", "optionId": option})
		_, err := call(func(a Answer) {
			m.AnswerRequest(ctx, f, AnswerParams{PermissionID: id, Outcome: outcome, ByPerson: byPerson}, false, a)
		})
		return err
	}

	// Act
	fromAgent := answer(agent, "allow-once", true)
	notOffered := answer(mac, "allow-always", true)
	first := answer(mac, "allow-once", true)
	second := answer(phone, "reject-once", true)
	mac.waitFor(t, "the end of the turn", isState(sessionA, StateIdle))

	// Assert
	if fromAgent == nil || fromAgent.Code != codeNeedsPerson {
		t.Errorf("an answer from a client no person is at got %v, want needsPerson", fromAgent)
	}
	if notOffered == nil || notOffered.Code != codeInvalidParams {
		t.Errorf("an option the request didn't offer got %v, want invalid params", notOffered)
	}
	if first != nil {
		t.Errorf("the first answer got %v", first)
	}
	if second == nil || second.Code != codeAlreadyAnswered {
		t.Fatalf("the second answer got %v, want alreadyAnswered", second)
	}
	if by := second.Data.(map[string]any)["answeredBy"]; by.(map[string]string)["name"] != "Trestle on macOS" {
		t.Errorf("alreadyAnswered names %v, want the Mac", by)
	}
	for _, f := range []*follower{mac, phone, agent} {
		resolved := f.waitFor(t, "permission/resolved", func(m message) bool { return m.Method == "permission/resolved" })
		if o := resolved.Params["outcome"].(map[string]any); o["optionId"] != "allow-once" {
			t.Errorf("%s was told the outcome was %v", f.name, o)
		}
	}
	mac.waitFor(t, "waitingOnPerson", isState(sessionA, StateWaitingOnPerson))
}

func TestPromptSentDuringATurnIsQueuedUntilItEnds(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "queued.json")
	ctx := context.Background()
	mac, agent := newFollower("Trestle on macOS", true), newFollower("trestle on CLI", false)
	if _, err := call(func(a Answer) { m.New(ctx, mac, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	if _, err := call(func(a Answer) { m.Open(ctx, agent, OpenParams{SessionID: sessionA}, a) }); err != nil {
		t.Fatal(err)
	}
	first := prompt("clean up")
	first.SessionID = sessionA
	if _, err := call(func(a Answer) { m.Prompt(ctx, mac, first, a) }); err != nil {
		t.Fatal(err)
	}
	requested := mac.waitFor(t, "the permission request", func(m message) bool { return m.Method == "permission/requested" })
	report := prompt("the report")
	report.SessionID = sessionA

	// Act
	queued, err := call(func(a Answer) { m.Prompt(ctx, agent, report, a) })
	mac.waitFor(t, "the queued count", func(m message) bool { return isState(sessionA, StateWaitingOnPerson)(m) && m.Params["queued"] == 1.0 })
	echoedWhileBusy := mac.texts(sessionA, "user_message_chunk")
	outcome, _ := json.Marshal(map[string]string{"outcome": "selected", "optionId": "allow-once"})
	id, _ := requested.Params["permissionId"].(string)
	if _, err := call(func(a Answer) {
		m.AnswerRequest(ctx, mac, AnswerParams{PermissionID: id, Outcome: outcome, ByPerson: true}, false, a)
	}); err != nil {
		t.Fatal(err)
	}
	agent.waitFor(t, "the queued prompt's reply", func(message) bool {
		return slices.Contains(agent.texts(sessionA, "agent_message_chunk"), "Got the report.")
	})
	agent.waitFor(t, "the end of the second turn", func(m message) bool {
		return isState(sessionA, StateIdle)(m) && m.Params["queued"] == nil
	})

	// Assert
	if err != nil || queued.(map[string]any)["queued"] != true {
		t.Fatalf("a prompt during the turn answered %v, %v, want queued", queued, err)
	}
	if want := []string{"clean up"}; !slices.Equal(echoedWhileBusy, want) {
		t.Errorf("echoed %q while the turn ran, want only %q: a queued prompt is echoed once it's sent", echoedWhileBusy, want)
	}
	var order []string
	for _, msg := range agent.messages() {
		u, _ := msg.Params["update"].(map[string]any)
		switch {
		case msg.Method == "session/state":
			order = append(order, msg.Params["state"].(string))
		case msg.Method == "session/event" && u["sessionUpdate"] == "user_message_chunk":
			content, _ := u["content"].(map[string]any)
			order = append(order, "echo of "+content["text"].(string))
		}
	}
	if i, j := slices.Index(order, StateIdle), slices.Index(order, "echo of the report"); i < 0 || j < i {
		t.Errorf("states and echoes came as %v, want the queued prompt echoed after the first turn ended", order)
	}
}

// timeline is the follower's states, echoed prompts, and replies for the session, in order.
func (f *follower) timeline(sessionID string) []string {
	var order []string
	for _, m := range f.messages() {
		if m.Params["sessionId"] != sessionID {
			continue
		}
		u, _ := m.Params["update"].(map[string]any)
		content, _ := u["content"].(map[string]any)
		switch {
		case m.Method == "session/state":
			order = append(order, "state "+m.Params["state"].(string))
		case m.Method == "session/event" && u["sessionUpdate"] == "user_message_chunk":
			order = append(order, "echo "+content["text"].(string))
		case m.Method == "session/event" && u["sessionUpdate"] == "agent_message_chunk":
			order = append(order, "reply "+content["text"].(string))
		}
	}
	return order
}

func TestPersonsPromptDuringATurnGoesIntoItAndAnAgentsWaits(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "steered.json")
	var turnsEnded atomic.Int32
	m.TurnEnded = func(string) { turnsEnded.Add(1) }
	ctx := context.Background()
	mac, agent := newFollower("Trestle on macOS", true), newFollower("trestle on CLI", false)
	if _, err := call(func(a Answer) { m.New(ctx, mac, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	if _, err := call(func(a Answer) { m.Open(ctx, agent, OpenParams{SessionID: sessionA}, a) }); err != nil {
		t.Fatal(err)
	}
	first := prompt("clean up")
	first.SessionID = sessionA
	if _, err := call(func(a Answer) { m.Prompt(ctx, mac, first, a) }); err != nil {
		t.Fatal(err)
	}
	mac.waitFor(t, "the turn", isState(sessionA, StateRunning))
	steer, report := prompt("use main instead"), prompt("the report")
	steer.SessionID, report.SessionID = sessionA, sessionA

	// Act
	steered, steerErr := call(func(a Answer) { m.Prompt(ctx, mac, steer, a) })
	requested := mac.waitFor(t, "the permission request", func(m message) bool { return m.Method == "permission/requested" })
	queued, queueErr := call(func(a Answer) { m.Prompt(ctx, agent, report, a) })
	outcome, _ := json.Marshal(map[string]string{"outcome": "selected", "optionId": "allow-once"})
	id, _ := requested.Params["permissionId"].(string)
	if _, err := call(func(a Answer) {
		m.AnswerRequest(ctx, mac, AnswerParams{PermissionID: id, Outcome: outcome, ByPerson: true}, false, a)
	}); err != nil {
		t.Fatal(err)
	}
	mac.waitFor(t, "the queued prompt's reply", func(message) bool {
		return slices.Contains(mac.texts(sessionA, "agent_message_chunk"), "Got the report.")
	})
	mac.waitFor(t, "the end of the second turn", func(m message) bool {
		return isState(sessionA, StateIdle)(m) && m.Params["queued"] == nil
	})

	// Assert
	if steerErr != nil || steered != (struct{}{}) {
		t.Errorf("a person's prompt during the turn answered %v, %v, want {}", steered, steerErr)
	}
	if queueErr != nil || queued.(map[string]any)["queued"] != true {
		t.Errorf("an agent's prompt during the turn answered %v, %v, want queued", queued, queueErr)
	}
	order := slices.DeleteFunc(mac.timeline(sessionA), func(s string) bool { return s == "state "+StateWaitingOnPerson })
	want := []string{
		"echo clean up", "state running", "echo use main instead", "state running", "reply Changed course.",
		"state idle", "echo the report", "state running", "reply Got the report.", "state idle",
	}
	if !slices.Equal(order, want) {
		t.Errorf("the session went %q, want %q", order, want)
	}
	if got := turnsEnded.Load(); got != 2 {
		t.Errorf("%d turns ended, want 2: the steered turn ends once", got)
	}
}

func TestPromptThatMissesTheTurnItWouldSteerGoesOnItsOwn(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "steered-as-the-turn-ends.json")
	ctx := context.Background()
	mac := newFollower("Trestle on macOS", true)
	if _, err := call(func(a Answer) { m.New(ctx, mac, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	first, second := prompt("clean up"), prompt("and again")
	first.SessionID, second.SessionID = sessionA, sessionA
	if _, err := call(func(a Answer) { m.Prompt(ctx, mac, first, a) }); err != nil {
		t.Fatal(err)
	}
	// Until the agent has the first prompt, the second could reach it first.
	mac.waitFor(t, "the first turn under way", func(m message) bool {
		u, _ := m.Params["update"].(map[string]any)
		return u["sessionUpdate"] == "tool_call"
	})

	// Act
	_, err := call(func(a Answer) { m.Prompt(ctx, mac, second, a) })
	mac.waitFor(t, "the second prompt's reply", func(message) bool {
		return slices.Contains(mac.texts(sessionA, "agent_message_chunk"), "Again.")
	})
	mac.waitFor(t, "the end of the second turn", func(m message) bool {
		return isState(sessionA, StateIdle)(m) && m.Params["queued"] == nil && slices.Contains(mac.texts(sessionA, "agent_message_chunk"), "Again.")
	})

	// Assert
	if err != nil {
		t.Fatalf("the prompt answered %v", err)
	}
	if got, want := mac.texts(sessionA, "user_message_chunk"), []string{"clean up", "and again"}; !slices.Equal(got, want) {
		t.Errorf("echoed %q, want %q", got, want)
	}
}

func TestPromptSentAfterStoppingWaitsForTheTurnToEnd(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "stopped-and-sent.json")
	ctx := context.Background()
	mac := newFollower("Trestle on macOS", true)
	if _, err := call(func(a Answer) { m.New(ctx, mac, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	first, again := prompt("clean up"), prompt("start over")
	first.SessionID, again.SessionID = sessionA, sessionA
	if _, err := call(func(a Answer) { m.Prompt(ctx, mac, first, a) }); err != nil {
		t.Fatal(err)
	}
	mac.waitFor(t, "the long command", func(m message) bool {
		u, _ := m.Params["update"].(map[string]any)
		return u["sessionUpdate"] == "tool_call"
	})

	// Act
	if _, err := call(func(a Answer) { m.Cancel(ctx, sessionA, a) }); err != nil {
		t.Fatal(err)
	}
	queued, err := call(func(a Answer) { m.Prompt(ctx, mac, again, a) })
	if _, err := call(func(a Answer) { m.SetTitle(ctx, sessionA, "Clean up", a) }); err != nil {
		t.Fatal(err)
	}
	mac.waitFor(t, "the reply to the prompt sent after stopping", func(message) bool {
		return slices.Contains(mac.texts(sessionA, "agent_message_chunk"), "Starting over.")
	})

	// Assert
	if err != nil || queued.(map[string]any)["queued"] != true {
		t.Fatalf("the prompt answered %v, %v, want queued", queued, err)
	}
	if got, want := mac.texts(sessionA, "user_message_chunk"), []string{"clean up", "start over"}; !slices.Equal(got, want) {
		t.Errorf("echoed %q, want %q", got, want)
	}
	var ids []any
	for _, msg := range mac.messages() {
		if u, _ := msg.Params["update"].(map[string]any); u["sessionUpdate"] == "user_message_chunk" {
			ids = append(ids, u["messageId"])
		}
	}
	if len(ids) != 2 || ids[0] == nil || ids[0] == ids[1] {
		t.Errorf("the echoes had message IDs %v, want one of its own for each prompt", ids)
	}
}

func TestReconnectGetsOnlyWhatItMissed(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "two-sessions.json")
	ctx := context.Background()
	x, y := newFollower("x", true), newFollower("y", true)
	for _, f := range []*follower{x, y} {
		if _, err := call(func(a Answer) { m.New(ctx, f, "claude", t.TempDir(), a) }); err != nil {
			t.Fatal(err)
		}
	}
	pa, pb := prompt("go A"), prompt("go B")
	pa.SessionID, pb.SessionID = sessionA, sessionB
	_, _ = call(func(a Answer) { m.Prompt(ctx, x, pa, a) })
	_, _ = call(func(a Answer) { m.Prompt(ctx, y, pb, a) })
	x.waitFor(t, "the end of A's turn", isState(sessionA, StateIdle))
	var positions []string
	for _, msg := range x.messages() {
		if msg.Method == "session/event" {
			positions = append(positions, msg.Params["position"].(string))
		}
	}
	m.Disconnected(x)
	again, stranger := newFollower("x again", true), newFollower("stranger", true)

	// Act
	resumed, err := call(func(a Answer) { m.Open(ctx, again, OpenParams{SessionID: sessionA, After: positions[1]}, a) })
	full, err2 := call(func(a Answer) { m.Open(ctx, stranger, OpenParams{SessionID: sessionA, After: "s0000000000:9"}, a) })

	// Assert
	if err != nil || err2 != nil {
		t.Fatalf("session/open answered %v and %v", err, err2)
	}
	if r := resumed.(map[string]any)["replay"]; r != "resumed" {
		t.Errorf("reopening after a position the runner holds replayed %v, want resumed", r)
	}
	if got := again.texts(sessionA, "agent_message_chunk"); !slices.Equal(got, []string{"A two"}) {
		t.Errorf("the reconnected client got %q, want only what it missed", got)
	}
	if r := full.(map[string]any)["replay"]; r != "full" {
		t.Errorf("reopening after an unknown position replayed %v, want full", r)
	}
	if got := stranger.texts(sessionA, "agent_message_chunk"); !slices.Equal(got, []string{"A one ", "A two"}) {
		t.Errorf("the full replay was %q", got)
	}
	caughtUp := again.waitFor(t, "caughtUp", func(m message) bool { return m.Method == "session/caughtUp" })
	if caughtUp.Params["position"] != positions[len(positions)-1] {
		t.Errorf("caughtUp is at %v, want the last event %v", caughtUp.Params["position"], positions[len(positions)-1])
	}
}

func TestAPersonFollowingReadsASessionAndAnAgentDoesNot(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "two-sessions.json")
	ctx := context.Background()
	anHourAgo := strconv.FormatInt(time.Now().Add(-time.Hour).UnixMilli(), 10)
	if err := m.store.SetSettings(ctx, map[string]string{"readSince": anHourAgo}); err != nil {
		t.Fatal(err)
	}
	person, agent := newFollower("person", true), newFollower("agent", false)
	for _, f := range []*follower{person, agent} {
		if _, err := call(func(a Answer) { m.New(ctx, f, "claude", t.TempDir(), a) }); err != nil {
			t.Fatal(err)
		}
	}
	pa, pb := prompt("go A"), prompt("go B")
	pa.SessionID, pb.SessionID = sessionA, sessionB
	_, _ = call(func(a Answer) { m.Prompt(ctx, person, pa, a) })
	_, _ = call(func(a Answer) { m.Prompt(ctx, agent, pb, a) })
	person.waitFor(t, "the end of A's turn", isState(sessionA, StateIdle))
	agent.waitFor(t, "the end of B's turn", isState(sessionB, StateIdle))
	// The agent opening a session shows it as it is, since an agent never reads one.
	asTheAgentSees := func(id string) map[string]any {
		t.Helper()
		r, err := call(func(a Answer) { m.Open(ctx, agent, OpenParams{SessionID: id}, a) })
		if err != nil {
			t.Fatalf("session/open: %v", err)
		}
		return r.(map[string]any)["session"].(map[string]any)
	}
	organize := func(p OrganizeParams) {
		t.Helper()
		if _, err := call(func(a Answer) { m.Organize(ctx, p, a) }); err != nil {
			t.Fatalf("session/organize: %v", err)
		}
	}
	open := func(p OpenParams) {
		t.Helper()
		if _, err := call(func(a Answer) { m.Open(ctx, person, p, a) }); err != nil {
			t.Fatalf("session/open: %v", err)
		}
	}

	// Act
	whileThePersonFollows := asTheAgentSees(sessionA)["unread"]
	followedOnlyByTheAgent := asTheAgentSees(sessionB)["unread"]
	m.Unfollow(person, sessionA)
	onceThePersonLeft := asTheAgentSees(sessionA)["unread"]
	organize(OrganizeParams{SessionID: sessionA, Read: new(false)})
	open(OpenParams{SessionID: sessionA, After: "s0000000000:1"})
	markedThenReconnected := asTheAgentSees(sessionA)["unread"]
	open(OpenParams{SessionID: sessionA})
	markedThenOpened := asTheAgentSees(sessionA)["unread"]

	organize(OrganizeParams{SessionID: sessionB, Archived: new(true)})
	justArchived := asTheAgentSees(sessionB)["archived"]
	if err := m.store.Organize(ctx, sessionB, store.Organizing{Archived: new(true), At: time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	archivedBeforeItsTurn := asTheAgentSees(sessionB)["archived"]

	// Assert
	if whileThePersonFollows != false || onceThePersonLeft != false {
		t.Errorf("unread while a person followed %v and once they left %v, want false and false", whileThePersonFollows, onceThePersonLeft)
	}
	if followedOnlyByTheAgent != true {
		t.Errorf("a turn only an agent followed is unread %v, want true", followedOnlyByTheAgent)
	}
	if markedThenReconnected != true || markedThenOpened != false {
		t.Errorf("marked unread, it's unread %v after a reconnect and %v after opening, want true and false", markedThenReconnected, markedThenOpened)
	}
	if justArchived != true || archivedBeforeItsTurn != false {
		t.Errorf("archived %v when just archived and %v when archived before its last turn, want true and false", justArchived, archivedBeforeItsTurn)
	}
}

func TestAPersonFollowingWithoutReadingLeavesASessionUnread(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "two-sessions.json")
	ctx := context.Background()
	anHourAgo := strconv.FormatInt(time.Now().Add(-time.Hour).UnixMilli(), 10)
	if err := m.store.SetSettings(ctx, map[string]string{"readSince": anHourAgo}); err != nil {
		t.Fatal(err)
	}
	person, agent := newFollower("person", true), newFollower("agent", false)
	for range 2 {
		if _, err := call(func(a Answer) { m.New(ctx, agent, "claude", t.TempDir(), a) }); err != nil {
			t.Fatal(err)
		}
	}
	pa, pb := prompt("go A"), prompt("go B")
	pa.SessionID, pb.SessionID = sessionA, sessionB
	_, _ = call(func(a Answer) { m.Prompt(ctx, agent, pa, a) })
	_, _ = call(func(a Answer) { m.Prompt(ctx, agent, pb, a) })
	agent.waitFor(t, "the end of B's turn", isState(sessionB, StateIdle))
	m.Unfollow(agent, sessionA)
	unread := func() any {
		t.Helper()
		r, err := call(func(a Answer) { m.Open(ctx, agent, OpenParams{SessionID: sessionB}, a) })
		if err != nil {
			t.Fatalf("session/open: %v", err)
		}
		return r.(map[string]any)["session"].(map[string]any)["unread"]
	}
	setReading := func(reading bool) {
		t.Helper()
		if _, err := call(func(a Answer) { m.SetReading(ctx, person, sessionB, reading, a) }); err != nil {
			t.Fatalf("session/setReading: %v", err)
		}
	}

	// Act
	if _, err := call(func(a Answer) { m.Open(ctx, person, OpenParams{SessionID: sessionB, Reading: new(false)}, a) }); err != nil {
		t.Fatal(err)
	}
	inABackgroundTab := unread()
	setReading(true)
	onceSelected := unread()
	setReading(false)
	if _, err := call(func(a Answer) { m.Organize(ctx, OrganizeParams{SessionID: sessionB, Read: new(false)}, a) }); err != nil {
		t.Fatal(err)
	}
	markedInABackgroundTab := unread()
	_, notFollowed := call(func(a Answer) { m.SetReading(ctx, person, sessionA, true, a) })

	// Assert
	if inABackgroundTab != true || onceSelected != false {
		t.Errorf("unread %v in a background tab and %v once selected, want true and false", inABackgroundTab, onceSelected)
	}
	if markedInABackgroundTab != true {
		t.Errorf("marked unread while followed without reading, it's unread %v, want true", markedInABackgroundTab)
	}
	if notFollowed == nil {
		t.Error("reading a session the connection doesn't follow wasn't refused")
	}
}

func TestATurnEndingJustAfterAPersonStopsReadingLeavesItUnread(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "two-sessions.json")
	ctx := context.Background()
	anHourAgo := strconv.FormatInt(time.Now().Add(-time.Hour).UnixMilli(), 10)
	if err := m.store.SetSettings(ctx, map[string]string{"readSince": anHourAgo}); err != nil {
		t.Fatal(err)
	}
	person, agent := newFollower("person", true), newFollower("agent", false)
	for range 2 {
		if _, err := call(func(a Answer) { m.New(ctx, agent, "claude", t.TempDir(), a) }); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := call(func(a Answer) { m.Open(ctx, person, OpenParams{SessionID: sessionB}, a) }); err != nil {
		t.Fatal(err)
	}
	pa, pb := prompt("go A"), prompt("go B")
	pa.SessionID, pb.SessionID = sessionA, sessionB

	// Act
	if _, err := call(func(a Answer) { m.SetReading(ctx, person, sessionB, false, a) }); err != nil {
		t.Fatal(err)
	}
	_, _ = call(func(a Answer) { m.Prompt(ctx, agent, pa, a) })
	_, _ = call(func(a Answer) { m.Prompt(ctx, agent, pb, a) })
	agent.waitFor(t, "the end of B's turn", isState(sessionB, StateIdle))
	r, err := call(func(a Answer) { m.Open(ctx, agent, OpenParams{SessionID: sessionB}, a) })
	if err != nil {
		t.Fatal(err)
	}
	unread := r.(map[string]any)["session"].(map[string]any)["unread"]

	// Assert
	if unread != true {
		t.Errorf("a turn ending right after the person looked away is unread %v, want true", unread)
	}
}

func TestSubscribersHearOfAFavoriteAfterTheClientThatAddedItLeaves(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "idle.json")
	p, err := m.store.ProjectFor(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	subscriber := newFollower("subscriber", true)
	m.mu.Lock()
	m.subscribers[subscriber] = &subscription{m: m, f: subscriber, changed: map[string]bool{}, removed: map[string]bool{}}
	m.mu.Unlock()
	// The CLI closes its connection once it has its answer, which cancels the request's context.
	ctx, leave := context.WithCancel(context.Background())

	// Act
	m.OrganizeProject(ctx, "p_"+strconv.FormatInt(p.ID, 10), true, func(any, *Error) { leave() })

	// Assert
	changed := subscriber.waitFor(t, "projects/changed", func(msg message) bool { return msg.Method == "projects/changed" })
	projects, _ := changed.Params["projects"].([]any)
	if len(projects) != 1 || projects[0].(map[string]any)["favorite"] != true {
		t.Errorf("projects/changed carried %v, want the one project as a favorite", changed.Params["projects"])
	}
}

func TestIdleSessionIsClosedOnlyOnceNobodyFollowsIt(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "idle.json")
	m.idleUnit = time.Millisecond
	ctx := context.Background()
	f := newFollower("mac", true)
	if _, err := call(func(a Answer) { m.New(ctx, f, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	s, _ := m.session(sessionA)
	inLine := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.inLine
	}

	// Act
	time.Sleep(300 * time.Millisecond)
	followedStillOpen := inLine()
	m.Disconnected(f)
	deadline := time.Now().Add(5 * time.Second)
	for inLine() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	// Assert
	if !followedStillOpen {
		t.Error("the session was closed while a client followed it")
	}
	if inLine() {
		t.Error("the idle session nobody follows was never closed")
	}
}

func TestSessionATerminalHoldsIsFollowedThenTakenOver(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "held-by-terminal.json")
	ctx := context.Background()
	f := newFollower("mac", true)
	poll := func() {
		s, _ := m.session(sessionC)
		s.op.Lock()
		defer s.op.Unlock()
		m.pollOnce(ctx, s)
	}

	// Act
	opened, openErr := call(func(a Answer) { m.Open(ctx, f, OpenParams{SessionID: sessionC}, a) })
	p := prompt("Add a test too.")
	p.SessionID = sessionC
	_, promptErr := call(func(a Answer) { m.Prompt(ctx, f, p, a) })
	early, earlyErr := call(func(a Answer) { m.TakeOver(ctx, sessionC, a) })
	poll()
	added := f.texts(sessionC, "agent_message_chunk")
	poll()
	done := f.waitFor(t, "canTakeOver", func(m message) bool {
		return isState(sessionC, StateHeldByTerminal)(m) && m.Params["canTakeOver"] == true
	})
	_, takeErr := call(func(a Answer) { m.TakeOver(ctx, sessionC, a) })

	// Assert
	if openErr != nil {
		t.Fatalf("session/open answered %v", openErr)
	}
	if state := opened.(map[string]any)["session"].(map[string]any)["state"]; state != StateHeldByTerminal {
		t.Errorf("the session opened %v, want heldByTerminal", state)
	}
	if promptErr == nil || promptErr.Code != codeHeldByTerminal {
		t.Errorf("a prompt while a terminal has it got %v, want heldByTerminal", promptErr)
	}
	if earlyErr == nil || earlyErr.Code != codeHeldByTerminal || early != nil {
		t.Errorf("taking over during the terminal's turn got %v, want heldByTerminal", earlyErr)
	}
	if !slices.Equal(added, []string{"Fixed in format.go."}) {
		t.Errorf("following the terminal's turn got %q", added)
	}
	if done.Params["canTakeOver"] != true {
		t.Errorf("got %v", done)
	}
	if takeErr != nil {
		t.Fatalf("session/takeOver answered %v", takeErr)
	}
	reset := f.waitFor(t, "session/reset", func(m message) bool { return m.Method == "session/reset" })
	if reset.Params["reason"] != "takenOver" {
		t.Errorf("session/reset says %v, want takenOver", reset.Params["reason"])
	}
	f.waitFor(t, "idle", isState(sessionC, StateIdle))
}

// The runner frees what it read once nobody follows a session, and reads it again for the next one,
// also before the polling for the last one has noticed and stopped.
func TestASessionReadAgainRightAfterItsLastFollowerLeftHasItsContent(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "read-twice.json")
	ctx := context.Background()
	first, second := newFollower("mac", true), newFollower("phone", true)
	p := OpenParams{SessionID: sessionC, ReadOnly: true}
	if _, err := call(func(a Answer) { m.Open(ctx, first, p, a) }); err != nil {
		t.Fatal(err)
	}

	// Act
	m.Unfollow(first, sessionC)
	_, err := call(func(a Answer) { m.Open(ctx, second, p, a) })

	// Assert
	if err != nil {
		t.Fatalf("opening it again answered %v", err)
	}
	want := first.texts(sessionC, "user_message_chunk")
	if got := second.texts(sessionC, "user_message_chunk"); len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("the second follower got %q, want %q", got, want)
	}
}

func TestLoweringOversightOrChangingSettingsNeedsAPerson(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "set-mode.json")
	ctx := context.Background()
	script := newFollower("script", false)
	if _, err := call(func(a Answer) { m.New(ctx, script, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	plugin := prompt("/plugin install something")
	plugin.SessionID, plugin.ByPerson = sessionA, true

	// Act
	_, bypass := call(func(a Answer) {
		m.SetMode(ctx, script, SetModeParams{SessionID: sessionA, ModeID: "bypassPermissions", ByPerson: true}, a)
	})
	_, unlisted := call(func(a Answer) { m.SetMode(ctx, script, SetModeParams{SessionID: sessionA, ModeID: "yolo"}, a) })
	_, settingsCommand := call(func(a Answer) { m.Prompt(ctx, script, plugin, a) })
	_, plan := call(func(a Answer) { m.SetMode(ctx, script, SetModeParams{SessionID: sessionA, ModeID: "plan"}, a) })

	// Assert
	for what, err := range map[string]*Error{"bypassPermissions": bypass, "an unlisted mode": unlisted, "/plugin": settingsCommand} {
		if err == nil || err.Code != codeNeedsPerson {
			t.Errorf("%s from a client no person is at got %v, want needsPerson", what, err)
		}
	}
	if plan != nil {
		t.Errorf("switching to plan, which raises oversight, got %v", plan)
	}
}

func TestANewSessionCarriesWhatItsLinesManifestAddsToItsMeta(t *testing.T) {
	// Arrange
	m := startCoordinatorWithMeta(t, "session-meta.json", map[string]any{"claudeCode": map[string]any{"options": map[string]any{
		"plugins": []any{map[string]any{"type": "local", "path": "/lines/claude/plugin"}},
	}}})

	// Act
	_, err := call(func(a Answer) { m.New(context.Background(), newFollower("mac", true), "claude", t.TempDir(), a) })

	// Assert
	if err != nil {
		t.Errorf("starting a session failed, so the line didn't get the _meta it expects: %v", err)
	}
}

func TestANewSessionsOptionsAreOfferedForTheNextAndKept(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "set-mode.json")
	ctx := context.Background()

	// Act
	if _, err := call(func(a Answer) { m.New(ctx, newFollower("mac", true), "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}

	// Assert
	offered := m.lines.Line("claude").Info().Offered
	if offered == nil || !strings.Contains(string(offered.ACP), `"bypassPermissions"`) || strings.Contains(string(offered.ACP), "sessionId") {
		t.Fatalf("the line offers %+v, want the new session's modes without its ID", offered)
	}
	kept, err := m.store.LineOffers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := kept["claude"]; string(got.ACP) != string(offered.ACP) || !got.ACPFromNew {
		t.Errorf("the store keeps %+v, want what the line offers, from session/new", got)
	}
}

func TestOpeningASessionGivesItsModeAsItIsNow(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "set-mode.json")
	ctx := context.Background()
	if _, err := call(func(a Answer) { m.New(ctx, newFollower("mac", true), "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	if _, err := call(func(a Answer) {
		m.SetMode(ctx, newFollower("mac", true), SetModeParams{SessionID: sessionA, ModeID: "plan"}, a)
	}); err != nil {
		t.Fatal(err)
	}

	// Act
	opened, err := call(func(a Answer) { m.Open(ctx, newFollower("phone", true), OpenParams{SessionID: sessionA}, a) })

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	acp, _ := opened.(map[string]any)["acp"].(map[string]json.RawMessage)
	if !strings.Contains(string(acp["modes"]), `"currentModeId":"plan"`) {
		t.Errorf("opening it later gave modes %s, want plan, which it was switched to", acp["modes"])
	}
}

func TestTheOptionsGivenAreTheirValuesNow(t *testing.T) {
	// Arrange
	s := &Session{
		acp: map[string]json.RawMessage{
			"configOptions": json.RawMessage(`[{"id":"model","currentValue":"opus","options":[]},{"id":"effort","currentValue":"medium"}]`),
		},
		options: map[string]string{"model": "haiku", "effort": "low"},
	}

	// Act
	acp := s.acpLocked()

	// Assert
	var options []struct {
		ID           string `json:"id"`
		CurrentValue string `json:"currentValue"`
	}
	if err := json.Unmarshal(acp["configOptions"], &options); err != nil {
		t.Fatal(err)
	}
	if len(options) != 2 || options[0].CurrentValue != "haiku" || options[1].CurrentValue != "low" {
		t.Errorf("got %+v, want haiku and low, the values chosen since the session was loaded", options)
	}
	if !strings.Contains(string(s.acp["configOptions"]), `"opus"`) {
		t.Error("the line's own answer was changed in place")
	}
}

func TestEveryDeviceGetsWhenTheTurnStarted(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "permission.json")
	ctx := context.Background()
	mac := newFollower("Trestle on macOS", true)
	if _, err := call(func(a Answer) { m.New(ctx, mac, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	p := prompt("clean up")
	p.SessionID = sessionA
	if _, err := call(func(a Answer) { m.Prompt(ctx, mac, p, a) }); err != nil {
		t.Fatal(err)
	}
	requested := mac.waitFor(t, "the permission request", func(m message) bool { return m.Method == "permission/requested" })
	waiting := mac.waitFor(t, "waitingOnPerson", isState(sessionA, StateWaitingOnPerson))

	// A time no clock would give now, so a turn that starts its time over shows.
	const started = "2026-01-02T03:04:05Z"
	s, _ := m.session(sessionA)
	s.mu.Lock()
	s.turnStartedAt = started
	s.mu.Unlock()

	// Act
	opened, openErr := call(func(a Answer) { m.Open(ctx, newFollower("Trestle on iOS", true), OpenParams{SessionID: sessionA}, a) })
	id, _ := requested.Params["permissionId"].(string)
	outcome, _ := json.Marshal(map[string]string{"outcome": "selected", "optionId": "allow-once"})
	_, answerErr := call(func(a Answer) {
		m.AnswerRequest(ctx, mac, AnswerParams{PermissionID: id, Outcome: outcome, ByPerson: true}, false, a)
	})
	ended := mac.waitFor(t, "the end of the turn", isState(sessionA, StateIdle))
	after, afterErr := call(func(a Answer) { m.Open(ctx, newFollower("Trestle on iPad", true), OpenParams{SessionID: sessionA}, a) })

	// Assert
	if openErr != nil || answerErr != nil || afterErr != nil {
		t.Fatalf("got %v, %v, and %v", openErr, answerErr, afterErr)
	}
	if at, _ := waiting.Params["turnStartedAt"].(string); at == "" {
		t.Error("session/state during the turn has no turnStartedAt")
	}
	summary := func(opened any) map[string]any { return opened.(map[string]any)["session"].(map[string]any) }
	if at := summary(opened)["turnStartedAt"]; at != started {
		t.Errorf("a device opening it during the turn got %v, want %s", at, started)
	}
	mac.waitFor(t, "the turn going on with the same start", func(m message) bool {
		return isState(sessionA, StateRunning)(m) && m.Params["turnStartedAt"] == started
	})
	if at, ok := ended.Params["turnStartedAt"]; ok {
		t.Errorf("session/state after the turn still has turnStartedAt %v", at)
	}
	if at := summary(after)["turnStartedAt"]; at != nil {
		t.Errorf("a device opening it between turns got %v, want none", at)
	}
}

func TestAModeOneDeviceSwitchesToReachesTheOthers(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "set-mode.json")
	ctx := context.Background()
	mac, phone := newFollower("Trestle on macOS", true), newFollower("Trestle on iOS", true)
	if _, err := call(func(a Answer) { m.New(ctx, mac, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	if _, err := call(func(a Answer) { m.Open(ctx, phone, OpenParams{SessionID: sessionA}, a) }); err != nil {
		t.Fatal(err)
	}

	// Act
	_, err := call(func(a Answer) { m.SetMode(ctx, phone, SetModeParams{SessionID: sessionA, ModeID: "plan"}, a) })

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []*follower{mac, phone} {
		f.waitFor(t, "the mode", func(m message) bool {
			u, _ := m.Params["update"].(map[string]any)
			return u["sessionUpdate"] == "current_mode_update" && u["currentModeId"] == "plan"
		})
	}
}

func TestAnOptionOneDeviceChangesReachesTheOthersWithWhatItChanged(t *testing.T) {
	// Arrange
	f := newFollower("Trestle on macOS", true)
	s := &Session{
		id: sessionA, m: &Coordinator{heldLimit: 1 << 20}, stream: newStream(), followers: map[Follower]*following{f: {reads: true}},
		acp: map[string]json.RawMessage{
			"configOptions": json.RawMessage(`[{"id":"model","currentValue":"opus"},{"id":"effort","currentValue":"medium"}]`),
		},
		options: map[string]string{"model": "opus", "effort": "medium"},
	}
	current := func(m message) map[string]any {
		values := map[string]any{}
		u, _ := m.Params["update"].(map[string]any)
		options, _ := u["configOptions"].([]any)
		for _, o := range options {
			option := o.(map[string]any)
			values[option["id"].(string)] = option["currentValue"]
		}
		return values
	}

	// Act
	s.mu.Lock()
	s.optionChangedLocked("model", "haiku", json.RawMessage(`[{"id":"model","currentValue":"haiku"}]`))
	s.optionChangedLocked("model", "sonnet", nil)
	s.mu.Unlock()

	// Assert
	sent := f.messages()
	if len(sent) != 2 {
		t.Fatalf("got %v, want an event for each change", sent)
	}
	if got := current(sent[0]); len(got) != 1 || got["model"] != "haiku" {
		t.Errorf("the first change sent %v, want only Haiku, which has no effort", got)
	}
	if got := current(sent[1]); len(got) != 1 || got["model"] != "sonnet" {
		t.Errorf("a change the line answered without options sent %v, want Sonnet", got)
	}
}

func TestBackgroundTaskShowsTheSessionWaitingUntilTheTurnItWakesEnds(t *testing.T) {
	// Arrange
	var agent acptest.Agent
	m := startCoordinatorWith(t, "background-task.json", lineSetup{agent: &agent})
	ctx := context.Background()
	f := newFollower("mac", true)
	if _, err := call(func(a Answer) { m.New(ctx, f, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	p := prompt("run it in the background")
	p.SessionID = sessionA
	backgroundOf := func(m message) []any {
		tasks, _ := m.Params["background"].([]any)
		return tasks
	}
	taskType := func(m message) string {
		task, _ := backgroundOf(m)[0].(map[string]any)
		kind, _ := task["taskType"].(string)
		return kind
	}

	// Act
	if _, err := call(func(a Answer) { m.Prompt(ctx, f, p, a) }); err != nil {
		t.Fatal(err)
	}
	f.waitFor(t, "the turn's end while the command runs", func(m message) bool {
		return isState(sessionA, StateIdle)(m) && len(backgroundOf(m)) == 1 && taskType(m) == "shell"
	})
	agent.Release(t)
	f.waitFor(t, "the reply the session woke to", func(message) bool {
		return slices.Contains(f.texts(sessionA, "agent_message_chunk"), "done")
	})
	last := f.waitFor(t, "the woken turn's end", func(m message) bool {
		return isState(sessionA, StateIdle)(m) && slices.Contains(f.texts(sessionA, "agent_message_chunk"), "done") && m.Params["background"] == nil
	})

	// Assert
	var shapes []string
	for _, m := range f.messages() {
		if isState(sessionA, StateIdle)(m) && len(backgroundOf(m)) == 1 {
			shapes = append(shapes, taskType(m))
		}
	}
	if !slices.Contains(shapes, "shell") || !slices.Contains(shapes, "turn") {
		t.Errorf("an idle session showed background %v, want the shell command and then the woken turn", shapes)
	}
	if last.Params["background"] != nil {
		t.Errorf("the session still shows background %v once the woken turn ended", last.Params["background"])
	}
	opened, _ := call(func(a Answer) { m.Open(ctx, newFollower("phone", true), OpenParams{SessionID: sessionA}, a) })
	if bg := opened.(map[string]any)["session"].(map[string]any)["background"]; bg != nil {
		t.Errorf("the session's summary still has background %v", bg)
	}
}

func TestIdleSessionWithABackgroundTaskStaysOpenInItsLine(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "background-task-running.json")
	m.idleUnit = time.Millisecond
	ctx := context.Background()
	f := newFollower("mac", true)
	if _, err := call(func(a Answer) { m.New(ctx, f, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	p := prompt("run it in the background")
	p.SessionID = sessionA
	if _, err := call(func(a Answer) { m.Prompt(ctx, f, p, a) }); err != nil {
		t.Fatal(err)
	}
	f.waitFor(t, "the session waiting on its command", func(m message) bool {
		return isState(sessionA, StateIdle)(m) && m.Params["background"] != nil
	})
	s, _ := m.session(sessionA)

	// Act
	m.Disconnected(f)
	// Past the 600 ms an idle session waits at this time scale.
	time.Sleep(2 * time.Second)

	// Assert
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.inLine {
		t.Error("an idle session was closed in its line while its background command ran")
	}
}

func TestASubagentAnnouncedInAirsFormSendsItsOwnMessagesUnderItsParent(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "air-subagent.json")
	ctx := context.Background()
	f := newFollower("mac", true)
	if _, err := call(func(a Answer) { m.New(ctx, f, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	p := prompt("start a subagent")
	p.SessionID = sessionA

	// Act
	if _, err := call(func(a Answer) { m.Prompt(ctx, f, p, a) }); err != nil {
		t.Fatal(err)
	}

	// Assert
	f.waitFor(t, "the subagent's message, marked as the subagent's", func(msg message) bool {
		u, _ := msg.Params["update"].(map[string]any)
		return msg.Method == "session/event" && msg.Params["sessionId"] == sessionA &&
			msg.Params["subagent"] == "a47fbee3d3560dbea" && u["sessionUpdate"] == "agent_message_chunk"
	})
}

func TestASessionClosedWhileIdleComesBackWithTheOptionsItHad(t *testing.T) {
	for _, tc := range []struct {
		name, recording string
		// keptEarlier is how long before the session last changed its options were kept.
		keptEarlier time.Duration
	}{
		{"kept as it closed", "kept-options.json", 0},
		{"changed since, such as by a rename or a crash", "kept-options.json", time.Hour},
		{"with the line announcing its defaults", "kept-options-announced.json", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			m := startCoordinator(t, tc.recording)
			m.idleUnit = time.Millisecond
			ctx := context.Background()
			first := newFollower("mac", true)
			if _, err := call(func(a Answer) { m.New(ctx, first, "claude", t.TempDir(), a) }); err != nil {
				t.Fatal(err)
			}
			low, _ := json.Marshal("low")
			if _, err := call(func(a Answer) {
				m.SetOption(ctx, first, SetModeParams{SessionID: sessionA, ConfigID: "effort", Value: low}, a)
			}); err != nil {
				t.Fatal(err)
			}
			m.Disconnected(first)
			waitUntilClosed(t, m, sessionA)
			if tc.keptEarlier > 0 {
				k, _, err := m.store.SessionOptions(ctx, sessionA)
				if err != nil {
					t.Fatal(err)
				}
				k.KeptAt = time.Now().Add(-tc.keptEarlier)
				k.ModeID = "bypassPermissions"
				if err := m.store.KeepSessionOptions(ctx, sessionA, k); err != nil {
					t.Fatal(err)
				}
			}

			// Act
			opened, err := call(func(a Answer) { m.Open(ctx, newFollower("phone", true), OpenParams{SessionID: sessionA}, a) })

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			acp, _ := opened.(map[string]any)["acp"].(map[string]json.RawMessage)
			if !strings.Contains(string(acp["configOptions"]), `"id":"effort"`) || !strings.Contains(string(acp["configOptions"]), `"currentValue":"low"`) {
				t.Errorf("the session came back with options %s, want its effort set back to low", acp["configOptions"])
			}
			if !strings.Contains(string(acp["modes"]), `"currentModeId":"default"`) {
				t.Errorf("the session came back with modes %s, want default", acp["modes"])
			}
			k, _, storeErr := m.store.SessionOptions(ctx, sessionA)
			if storeErr != nil || !slices.Contains(k.Options, store.SessionOption{ID: "effort", Value: "low"}) {
				t.Errorf("the store keeps %v, %v, want the effort at low", k.Options, storeErr)
			}
		})
	}
}

func TestANewSessionsOptionsAreKeptBeforeAnyChange(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "kept-options.json")
	ctx := context.Background()

	// Act
	_, err := call(func(a Answer) { m.New(ctx, newFollower("mac", true), "claude", t.TempDir(), a) })

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	k, found, storeErr := m.store.SessionOptions(ctx, sessionA)
	if storeErr != nil || !found || k.ModeID != "default" || !slices.Contains(k.Options, store.SessionOption{ID: "model", Value: "opus"}) {
		t.Errorf("the store keeps %+v, %v, %v, want the session's mode and model", k, found, storeErr)
	}
}

func waitUntilClosed(t *testing.T, m *Coordinator, id string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		s := m.sessions[id]
		m.mu.Unlock()
		if s == nil {
			return
		}
		s.mu.Lock()
		inLine := s.inLine
		s.mu.Unlock()
		if !inLine {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the runner didn't close the idle session")
}
