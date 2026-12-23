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
		waitingBefore := m.StillNews(News{SessionID: sessionA, NeedsYou: true})
		requested := person.waitFor(t, "the request", func(m message) bool { return m.Method == "permission/requested" })
		id, _ := requested.Params["permissionId"].(string)
		outcome, _ := json.Marshal(map[string]string{"outcome": "selected", "optionId": "allow-once"})
		if _, err := call(func(a Answer) {
			m.AnswerRequest(ctx, person, AnswerParams{PermissionID: id, Outcome: outcome, ByPerson: true}, false, a)
		}); err != nil {
			t.Fatal(err)
		}
		waitingAfter := m.StillNews(News{SessionID: sessionA, NeedsYou: true})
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

func TestATurnsEndIsOldNewsOnceItsReadArchivedOrFollowedByAnother(t *testing.T) {
	yes, no := true, false
	for _, c := range []struct {
		name string
		act  func(*Coordinator, *Session)
		want bool
	}{
		{"nothing", func(*Coordinator, *Session) {}, true},
		{"read", func(m *Coordinator, s *Session) {
			m.Organize(context.Background(), OrganizeParams{SessionID: s.id, Read: &yes}, func(any, *Error) {})
		}, false},
		{"marked unread again", func(m *Coordinator, s *Session) {
			m.Organize(context.Background(), OrganizeParams{SessionID: s.id, Read: &yes}, func(any, *Error) {})
			m.Organize(context.Background(), OrganizeParams{SessionID: s.id, Read: &no}, func(any, *Error) {})
		}, true},
		{"archived", func(m *Coordinator, s *Session) {
			m.Organize(context.Background(), OrganizeParams{SessionID: s.id, Archived: &yes}, func(any, *Error) {})
		}, false},
		{"opened by a person", func(m *Coordinator, s *Session) {
			_, _ = call(func(a Answer) {
				m.Open(context.Background(), newFollower("person", true), OpenParams{SessionID: s.id}, a)
			})
		}, false},
		{"another turn", func(_ *Coordinator, s *Session) {
			s.mu.Lock()
			s.state = StateRunning
			s.mu.Unlock()
		}, false},
		{"closed in its line", func(_ *Coordinator, s *Session) {
			s.mu.Lock()
			s.state, s.turnEndedAt = StateClosed, time.Time{}
			s.mu.Unlock()
		}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Arrange
			m := startCoordinator(t, "idle.json")
			if _, err := call(func(a Answer) { m.New(context.Background(), newFollower("agent", false), "claude", t.TempDir(), a) }); err != nil {
				t.Fatal(err)
			}
			s, _ := m.session(sessionA)
			news := News{SessionID: sessionA, What: "Finished", At: time.Now()}
			// The store keeps times in milliseconds.
			time.Sleep(2 * time.Millisecond)

			// Act
			c.act(m, s)

			// Assert
			if got := m.StillNews(news); got != c.want {
				t.Errorf("after %s, it's still news: %v, want %v", c.name, got, c.want)
			}
		})
	}
}

func TestATurnThatEndedBeforeTheRunnerStartedIsNewsWhileItsLineHasItIdle(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "finished-before-the-start.json")
	news := News{SessionID: sessionA, What: "Finished", At: time.Now()}

	// Act
	idle, title := m.StillNews(news), m.Title(sessionA)
	gone, running := m.StillNews(news), m.StillNews(news)

	// Assert
	if !idle || gone || running {
		t.Errorf("it was news while idle %v, once gone %v, and with a turn running %v, want only the first", idle, gone, running)
	}
	if title != "Fix the date format" {
		t.Errorf("title %q, want the one the line has now", title)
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

func TestAFormOutsideAnySessionIsNewsAndListedUntilAnswered(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "idle.json")
	told := tells(m)
	ctx := context.Background()
	person, agent := newFollower("person", true), newFollower("agent", false)
	m.Everyone = func() []Follower { return []Follower{person, agent} }
	asked, _ := json.Marshal(map[string]string{"mode": "url", "elicitationId": "e_1", "url": "https://mcp.example.com/login", "message": "Log in."})
	replied := make(chan any, 1)

	// Act
	go func() {
		reply, _ := m.LineAsked(m.lines.Line("claude"), "elicitation/create", asked)
		replied <- reply
	}()
	news := next(t, told)
	requested := person.waitFor(t, "the form", func(m message) bool { return m.Method == "form/requested" })
	formID, _ := requested.Params["formId"].(string)
	listedForPerson, listedForAgent := m.LineForms(person), m.LineForms(agent)
	waitingBefore := m.StillNews(news)
	response, _ := json.Marshal(map[string]string{"action": "decline"})
	if _, err := call(func(a Answer) {
		m.AnswerRequest(ctx, person, AnswerParams{FormID: formID, Response: response, ByPerson: true}, true, a)
	}); err != nil {
		t.Fatal(err)
	}
	<-replied
	waitingAfter, listedAfter := m.StillNews(news), m.LineForms(person)

	// Assert
	if news.LineID != "claude" || news.FormID != formID || news.SessionID != "" || news.Title != "Claude" || !news.NeedsYou || !news.Watched {
		t.Errorf("the form told %+v", news)
	}
	if len(listedForPerson) != 1 || listedForPerson[0]["formId"] != formID || listedForPerson[0]["lineId"] != "claude" {
		t.Errorf("listed %v for a person, want the form", listedForPerson)
	}
	if len(listedForAgent) != 0 || len(agent.messages()) != 0 {
		t.Errorf("a connection with no person behind it was given %v and sent %v", listedForAgent, agent.messages())
	}
	if !waitingBefore || waitingAfter || len(listedAfter) != 0 {
		t.Errorf("waiting was %v before the answer and %v after, which listed %v", waitingBefore, waitingAfter, listedAfter)
	}
}
