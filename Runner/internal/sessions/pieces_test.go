package sessions

import (
	"encoding/base64"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// onePixel is a PNG of one pixel.
const onePixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

// sessionWith is a session open in its line, with these updates in its stream.
func sessionWith(t *testing.T, updates ...string) (*Coordinator, *Session) {
	t.Helper()
	m := startCoordinator(t, "two-sessions.json")
	if _, err := call(func(a Answer) { m.New(t.Context(), newFollower("starter", true), "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	s := m.sessions[sessionA]
	for _, u := range updates {
		addUpdate(s, u)
	}
	return m, s
}

func addUpdate(s *Session, update string) {
	var u struct {
		Kind string `json:"sessionUpdate"`
	}
	_ = json.Unmarshal([]byte(update), &u)
	s.updated(u.Kind, json.RawMessage(update), "")
}

func said(id, text string) string {
	return `{"sessionUpdate":"agent_message_chunk","messageId":"` + id + `","content":{"type":"text","text":"` + text + `"}}`
}

// manyMessages are count messages of two chunks each.
func manyMessages(count int) []string {
	var updates []string
	for i := range count {
		id := "m" + strconv.Itoa(i)
		updates = append(updates, said(id, strings.Repeat("a", 100)), said(id, id))
	}
	return updates
}

func positions(events []event) []string {
	var all []string
	for _, e := range events {
		all = append(all, e.position)
	}
	return all
}

func received(f *follower) []string {
	var all []string
	for _, m := range f.messages() {
		if p, ok := m.Params["position"].(string); ok && m.Method == "session/event" {
			all = append(all, p)
		}
	}
	return all
}

func piece(t *testing.T, ask func(Answer)) (events []notification, earlier any, reaches any) {
	t.Helper()
	answered, err := call(ask)
	if err != nil {
		t.Fatalf("asking for a piece answered %v", err)
	}
	fields := answered.(map[string]any)
	return fields["events"].([]notification), fields["earlier"], fields["reachesBefore"]
}

func positionsIn(t *testing.T, events []notification) []string {
	t.Helper()
	var all []string
	for _, e := range events {
		var p struct {
			Position string `json:"position"`
		}
		if err := json.Unmarshal(e.Params, &p); err != nil {
			t.Fatal(err)
		}
		all = append(all, p.Position)
	}
	return all
}

func TestASessionOpenedAtItsEndComesWholeInPieces(t *testing.T) {
	// Arrange
	m, s := sessionWith(t, manyMessages(50)...)
	phone := newFollower("phone", true)
	phone.pieces = true

	// Act
	opened, err := call(func(a Answer) { m.Open(t.Context(), phone, OpenParams{SessionID: sessionA, Tail: 1000}, a) })
	if err != nil {
		t.Fatal(err)
	}
	got := received(phone)
	tail := len(got)
	earlier := opened.(map[string]any)["earlier"]
	left := opened.(map[string]any)["earlierSize"].(int)
	pieces, loaded := 0, 0
	for earlier != nil {
		var events []notification
		events, earlier, _ = piece(t, func(a Answer) {
			m.Earlier(phone, PieceParams{SessionID: sessionA, Before: earlier.(string), Limit: 2000}, a)
		})
		for _, e := range events {
			loaded += len(e.Params)
		}
		got = append(positionsIn(t, events), got...)
		pieces++
		if pieces > 100 {
			t.Fatal("the pieces never reached the start")
		}
	}

	// Assert
	if want := positions(s.stream.events); !slices.Equal(got, want) {
		t.Errorf("the end and its pieces hold %v, want %v", got, want)
	}
	if loaded != left {
		t.Errorf("it said %d bytes came before the end, and they were %d", left, loaded)
	}
	if tail == 0 || tail > 10 || pieces < 5 {
		t.Errorf("got %d events to start with and %d pieces, want about 1000 bytes and the rest after", tail, pieces)
	}
}

func TestAPieceNeverHoldsPartOfAMessage(t *testing.T) {
	// Arrange
	st := newStream()
	for i, message := range []string{"a", "a", "b", "", "b", "a", "c", "c"} {
		st.events = append(st.events, event{position: strconv.Itoa(i), message: message, params: json.RawMessage("0123456789")})
	}

	// Act, Assert
	for _, c := range []struct{ limit, start int }{{10, 6}, {20, 6}, {30, 0}} {
		if got := st.startOfPiece(0, 8, c.limit); got != c.start {
			t.Errorf("%d bytes from the end start at %d, want %d", c.limit, got, c.start)
		}
	}
	if got := st.endOfPiece(0, 8, 10); got != 6 {
		t.Errorf("10 bytes from the start end at %d, want 6, since a and b overlap", got)
	}
}

func TestJumpingToAMessageAndFillingTheGap(t *testing.T) {
	// Arrange
	m, s := sessionWith(t, manyMessages(50)...)
	phone := newFollower("phone", true)
	phone.pieces = true
	opened, _ := call(func(a Answer) { m.Open(t.Context(), phone, OpenParams{SessionID: sessionA, Tail: 1000}, a) })
	before := opened.(map[string]any)["earlier"].(string)

	// Act
	part, earlier, reaches := piece(t, func(a Answer) {
		m.Part(phone, PieceParams{SessionID: sessionA, Before: before, MessageID: "m20", Limit: 2000}, a)
	})
	top, topEarlier, _ := piece(t, func(a Answer) {
		m.Part(phone, PieceParams{SessionID: sessionA, Before: before, Limit: 500}, a)
	})
	after := positionsIn(t, part)
	gap, gapEarlier, _ := piece(t, func(a Answer) {
		m.Earlier(phone, PieceParams{SessionID: sessionA, Before: before, After: after[len(after)-1], Limit: maxPiece}, a)
	})
	_, missing := call(func(a Answer) {
		m.Part(phone, PieceParams{SessionID: sessionA, Before: before, MessageID: "m49", Limit: 2000}, a)
	})
	_, unknown := call(func(a Answer) {
		m.Earlier(phone, PieceParams{SessionID: sessionA, Before: "s0000000000:4", Limit: 2000}, a)
	})
	_, stranger := call(func(a Answer) {
		m.Earlier(newFollower("stranger", true), PieceParams{SessionID: sessionA, Before: before, Limit: 2000}, a)
	})

	// Assert
	all := positions(s.stream.events)
	if !slices.Contains(after, all[40]) || earlier != after[0] || reaches != false {
		t.Errorf("the part around a message held %v, with earlier %v and reachesBefore %v", after, earlier, reaches)
	}
	if got := positionsIn(t, top); got[0] != all[0] || topEarlier != nil {
		t.Errorf("the start of the session held %v, with earlier %v", got, topEarlier)
	}
	filled := slices.Concat(after, positionsIn(t, gap))
	from, to := slices.Index(all, after[0]), slices.Index(all, before)
	if !slices.Equal(filled, all[from:to]) || gapEarlier != nil {
		t.Errorf("the part and the gap hold %v, want %v", filled, all[from:to])
	}
	if missing == nil || missing.Data.(map[string]string)["kind"] != "message" {
		t.Errorf("a message in the part it has got %v, want notFound", missing)
	}
	if unknown == nil || unknown.Data.(map[string]string)["kind"] != "position" {
		t.Errorf("a position from another stream got %v, want notFound", unknown)
	}
	if stranger == nil || stranger.Code != codeInvalidParams {
		t.Errorf("a connection that doesn't follow the session got %v, want invalid params", stranger)
	}
}

func TestWhatStillHoldsComesWithTheEnd(t *testing.T) {
	// Arrange
	m, s := sessionWith(t,
		`{"sessionUpdate":"usage_update","used":1,"size":9}`,
		`{"sessionUpdate":"usage_update","used":2,"size":9}`,
		`{"sessionUpdate":"available_commands_update","availableCommands":[]}`)
	s.mu.Lock()
	for _, id := range []string{"waiting", "answered"} {
		s.emitLocked("permission/requested", map[string]any{"permissionId": id, "request": map[string]any{}})
	}
	s.pending["waiting"] = &request{id: "waiting", s: s, reply: make(chan json.RawMessage, 1)}
	s.mu.Unlock()
	for _, u := range append(manyMessages(50), `{"sessionUpdate":"available_commands_update","availableCommands":[{"name":"new"}]}`) {
		addUpdate(s, u)
	}
	phone := newFollower("phone", true)
	phone.pieces = true

	// Act
	opened, err := call(func(a Answer) { m.Open(t.Context(), phone, OpenParams{SessionID: sessionA, Tail: 1000}, a) })
	if err != nil {
		t.Fatal(err)
	}

	// Assert
	standing := opened.(map[string]any)["standing"].([]notification)
	if len(standing) != 2 || !strings.Contains(string(standing[0].Params), `"used":2`) || !strings.Contains(string(standing[1].Params), `"waiting"`) {
		t.Errorf("the answer carried %s, want the latest usage and the request still waiting", standing)
	}
}

func TestImagesAreLeftOutOnlyForAClientThatCanAskForThem(t *testing.T) {
	// Arrange
	m, _ := sessionWith(t, `{"sessionUpdate":"tool_call_update","toolCallId":"t","big":12345678901234567890,"content":[`+
		`{"type":"content","content":{"type":"image","mimeType":"image/png","data":"AAAA"}},`+
		`{"type":"content","content":{"type":"image","mimeType":"image/png","data":"`+onePixel+`"}}]}`)
	phone, old := newFollower("phone", true), newFollower("old", true)
	phone.pieces = true

	// Act
	for _, f := range []*follower{phone, old} {
		if _, err := call(func(a Answer) { m.Open(t.Context(), f, OpenParams{SessionID: sessionA, Tail: 1000}, a) }); err != nil {
			t.Fatal(err)
		}
	}
	image := func(f *follower) map[string]any {
		u := f.waitFor(t, "the image", func(m message) bool { return m.Method == "session/event" }).Params["update"].(map[string]any)
		return u["content"].([]any)[1].(map[string]any)["content"].(map[string]any)
	}
	left := image(phone)["_meta"].(map[string]any)["trestle"].(map[string]any)
	var bytes []byte
	for len(bytes) < int(left["size"].(float64)) {
		answered, err := call(func(a Answer) {
			m.Image(phone, ImageParams{SessionID: sessionA, ImageID: left["imageId"].(string), Offset: len(bytes), Limit: 40}, a)
		})
		if err != nil {
			t.Fatal(err)
		}
		chunk, _ := base64.StdEncoding.DecodeString(answered.(map[string]any)["data"].(string))
		bytes = append(bytes, chunk...)
	}
	_, missing := call(func(a Answer) {
		m.Image(phone, ImageParams{SessionID: sessionA, ImageID: left["imageId"].(string) + "9", Limit: 40}, a)
	})

	// Assert
	if image(old)["data"] != onePixel {
		t.Error("a client without the feature didn't get the image's data")
	}
	if image(phone)["data"] != "" || left["width"] != 1.0 || left["height"] != 1.0 {
		t.Errorf("the image was left out as %v", image(phone))
	}
	if base64.StdEncoding.EncodeToString(bytes) != onePixel {
		t.Error("the image's parts don't make the image")
	}
	if missing == nil || missing.Code != codeNotFound {
		t.Errorf("an unknown image got %v, want notFound", missing)
	}
}

func TestAFollowerThatFellBehindHoldsUpNobodyAndCatchesUp(t *testing.T) {
	// Arrange
	m, s := sessionWith(t, said("m", "before"))
	slow, quick := newFollower("slow", true), newFollower("quick", true)
	for _, f := range []*follower{slow, quick} {
		if _, err := call(func(a Answer) { m.Open(t.Context(), f, OpenParams{SessionID: sessionA}, a) }); err != nil {
			t.Fatal(err)
		}
	}

	// Act
	slow.mu.Lock()
	slow.behind = true
	slow.mu.Unlock()
	addUpdate(s, said("m", "one"))
	addUpdate(s, said("m", "two"))
	s.mu.Lock()
	s.setStateLocked(StateRunning, nil)
	s.mu.Unlock()
	whileBehind := received(slow)
	slow.caughtUp()
	slow.waitFor(t, "the state", isState(sessionA, StateRunning))

	// Assert
	all := positions(s.stream.events)
	if len(whileBehind) != 1 {
		t.Errorf("while behind it was sent %v, want nothing new", whileBehind)
	}
	if got := received(quick); !slices.Equal(got, all) {
		t.Errorf("the other follower got %v, want %v", got, all)
	}
	if got := received(slow); !slices.Equal(got, all) {
		t.Errorf("once caught up it has %v, want each event once: %v", got, all)
	}
}

func TestAFollowerThatMissedTooMuchStartsAgainFromTheEnd(t *testing.T) {
	// Arrange
	m, s := sessionWith(t, said("m", "before"))
	phone := newFollower("phone", true)
	phone.pieces = true
	if _, err := call(func(a Answer) { m.Open(t.Context(), phone, OpenParams{SessionID: sessionA, Tail: 1000}, a) }); err != nil {
		t.Fatal(err)
	}
	phone.mu.Lock()
	phone.behind = true
	phone.mu.Unlock()

	// Act
	for range 3 {
		addUpdate(s, said("", strings.Repeat("a", maxPiece/2)))
	}
	addUpdate(s, `{"sessionUpdate":"plan","entries":[]}`)
	phone.caughtUp()
	reset := phone.waitFor(t, "session/reset", func(m message) bool { return m.Method == "session/reset" })
	phone.waitFor(t, "the state", func(m message) bool { return m.Method == "session/state" })

	// Assert
	if reset.Params["reason"] != "fellBehind" || reset.Params["earlier"] != s.stream.last() {
		t.Errorf("it was reset with %v, want only the last event sent", reset.Params)
	}
	if got := received(phone); len(got) != 2 {
		t.Errorf("it got %d events, want the one from before and the last", len(got))
	}
}

func TestReopeningOnTheSameConnectionSendsNothingTwice(t *testing.T) {
	// Arrange
	m, s := sessionWith(t, said("m", "one"), said("m", "two"), said("m", "three"))
	f := newFollower("mac", true)
	if _, err := call(func(a Answer) { m.Open(t.Context(), f, OpenParams{SessionID: sessionA}, a) }); err != nil {
		t.Fatal(err)
	}
	first := s.stream.events[0].position

	// Act
	opened, err := call(func(a Answer) { m.Open(t.Context(), f, OpenParams{SessionID: sessionA, After: first}, a) })

	// Assert
	if err != nil || opened.(map[string]any)["replay"] != "resumed" {
		t.Fatalf("opening again answered %v and %v", opened, err)
	}
	if got := received(f); !slices.Equal(got, positions(s.stream.events)) {
		t.Errorf("it got %v, want each event once", got)
	}
}
