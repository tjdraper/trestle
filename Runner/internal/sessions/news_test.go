package sessions

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// tells records the news a coordinator tells.
func tells(m *Coordinator) chan News {
	told := make(chan News, 16)
	m.Tell = func(n News) { told <- n }
	return told
}

func next(t *testing.T, told chan News) News {
	t.Helper()
	select {
	case n := <-told:
		return n
	case <-time.After(5 * time.Second):
		t.Fatal("no news came")
		return News{}
	}
}

func TestNewsOfARequestAndOfTheTurnItWasIn(t *testing.T) {
	for _, watched := range []bool{true, false} {
		// Arrange
		m := startCoordinator(t, "permission.json")
		told := tells(m)
		ctx := context.Background()
		person, agent := newFollower("person", true), newFollower("agent", false)
		if _, err := call(func(a Answer) { m.New(ctx, agent, "claude", t.TempDir(), a) }); err != nil {
			t.Fatal(err)
		}
		if _, err := call(func(a Answer) { m.Open(ctx, person, OpenParams{SessionID: sessionA, Reading: &watched}, a) }); err != nil {
			t.Fatal(err)
		}
		p := prompt("clean up")
		p.SessionID = sessionA

		// Act
		if _, err := call(func(a Answer) { m.Prompt(ctx, agent, p, a) }); err != nil {
			t.Fatal(err)
		}
		asked := next(t, told)
		waitingBefore := m.Waiting(sessionA)
		requested := person.waitFor(t, "the request", func(m message) bool { return m.Method == "permission/requested" })
		id, _ := requested.Params["permissionId"].(string)
		outcome, _ := json.Marshal(map[string]string{"outcome": "selected", "optionId": "allow-once"})
		if _, err := call(func(a Answer) {
			m.AnswerRequest(ctx, person, AnswerParams{PermissionID: id, Outcome: outcome, ByPerson: true}, false, a)
		}); err != nil {
			t.Fatal(err)
		}
		waitingAfter := m.Waiting(sessionA)
		ended := next(t, told)

		// Assert
		if !asked.NeedsYou || asked.SessionID != sessionA || asked.Watched != watched {
			t.Errorf("with a person watching %v, the request told %+v", watched, asked)
		}
		if !waitingBefore || waitingAfter {
			t.Errorf("waiting was %v before the answer and %v after", waitingBefore, waitingAfter)
		}
		if ended.NeedsYou || ended.What != "Finished" || ended.Watched != watched {
			t.Errorf("with a person watching %v, the turn's end told %+v", watched, ended)
		}
	}
}

func TestATurnWithAPromptWaitingBehindItIsNoNews(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "queued.json")
	told := tells(m)
	ctx := context.Background()
	agent := newFollower("agent", false)
	if _, err := call(func(a Answer) { m.New(ctx, agent, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	s, _ := m.session(sessionA)

	// Act
	s.mu.Lock()
	s.stopReason = "end_turn"
	s.state = StateRunning
	s.turnEndedLocked(nil)
	s.state, s.stopReason = StateIdle, "cancelled"
	s.turnEndedLocked(nil)
	s.stopReason = "max_tokens"
	s.turnEndedLocked(nil)
	s.turnEndedLocked(map[string]any{"code": codeLoginRequired})
	s.mu.Unlock()

	// Assert
	if n := next(t, told); n.What != "Stopped at the token limit" {
		t.Errorf("a turn the next one followed, or a cancelled one, told %+v", n)
	}
	if n := next(t, told); n.What != "Needs login" {
		t.Errorf("a turn that needed a login told %+v", n)
	}
}
