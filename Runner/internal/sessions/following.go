package sessions

import (
	"time"
)

// following is how one connection follows a session.
type following struct {
	// reads is whether a person looks at the session there.
	reads bool
	// tail is how much of the session's end the client asked for, or zero for all of it.
	tail int
	// position is the last event sent to it, or empty before any.
	position string
	// behind is whether live notifications stopped until it has taken what was waiting for it.
	behind bool

	openedAt time.Time
	// pieces and pieceBytes count what it asked for after opening, for the log.
	pieces, pieceBytes int
}

// catchUpWait is how long a follower that caught up waits while the session is being loaded.
const catchUpWait = 100 * time.Millisecond

// keepsUpLocked is whether f should get live notifications now. When it's fallen behind, they
// stop, so nobody holds them for it, and it catches up once it has taken what was waiting.
func (s *Session) keepsUpLocked(f Follower, fo *following) bool {
	if fo.behind {
		return false
	}
	if !f.Behind() {
		return true
	}
	fo.behind = true
	s.m.log.Info("a client fell behind a session", "lineId", s.line.ID())
	f.AfterSent(func() { s.catchUp(f) })
	return false
}

// catchUp sends f what it missed while it was behind, or the session again when the stream no
// longer holds that or it's too much for a client that asked for the end.
func (s *Session) catchUp(f Follower) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fo := s.followers[f]
	if fo == nil || !fo.behind {
		return
	}
	if s.loading {
		time.AfterFunc(catchUpWait, func() { s.catchUp(f) })
		return
	}
	fo.behind = false
	missed, ok := s.missedLocked(fo, fo.position)
	if ok {
		for _, e := range missed {
			f.Notify(e.method, e.paramsFor(f))
			fo.position = e.position
		}
	} else {
		s.resetLocked(f, fo, "fellBehind")
	}
	state := s.stateLocked()
	if !s.inTurnLocked() {
		// How the last turn ended, which it may have missed.
		if s.failure != nil {
			state["error"] = s.failure
		} else if s.stopReason != "" {
			state["stopReason"] = s.stopReason
		}
	}
	f.Notify("session/state", state)
	s.m.log.Info("a client caught up with a session", "lineId", s.line.ID(), "events", len(missed), "reset", !ok)
}

// missedLocked returns the events after position, and whether a follower can go on from there:
// the stream still holds them all, and they aren't too much for a client that asked for the end.
func (s *Session) missedLocked(fo *following, position string) ([]event, bool) {
	if position == "" {
		return nil, false
	}
	missed, ok := s.stream.after(position)
	if ok && fo.tail > 0 {
		size := 0
		for i := range missed {
			size += missed[i].lightSize()
		}
		ok = size <= maxPiece
	}
	return missed, ok
}

// openedLocked answers opening the session in full: where what f gets of it starts in the stream,
// and what the answer says.
func (s *Session) openedLocked(f Follower, fo *following) (int, map[string]any) {
	opened := map[string]any{"session": s.summaryLocked(s.m.ctx), "acp": s.acpLocked()}
	if fo.tail == 0 {
		return 0, opened
	}
	start := s.stream.startOfPiece(0, len(s.stream.events), fo.tail)
	opened["earlier"] = s.stream.earlier(start, 0)
	opened["earlierSize"] = sizeOf(s.stream.events[:start])
	opened["standing"] = s.standingLocked(f, start)
	return start, opened
}

func (s *Session) sendLocked(f Follower, fo *following, events []event) {
	bytes := 0
	for _, e := range events {
		params := e.paramsFor(f)
		f.Notify(e.method, params)
		bytes += len(params)
	}
	if last, ok := s.stream.last().(string); ok {
		fo.position = last
	}
	f.Notify("session/caughtUp", map[string]any{"sessionId": s.id, "position": s.stream.last()})
	log, lineID, count, part, started := s.m.log, s.line.ID(), len(events), fo.tail > 0, time.Now()
	f.AfterSent(func() {
		log.Info("sent a session", "lineId", lineID, "events", count, "bytes", bytes, "end", part,
			"duration", time.Since(started).Round(time.Millisecond))
	})
}

// resetLocked has f throw away what it has of the session, and sends it again.
func (s *Session) resetLocked(f Follower, fo *following, reason string) {
	start, reset := s.openedLocked(f, fo)
	reset["sessionId"], reset["reason"] = s.id, reason
	f.Notify("session/reset", reset)
	s.sendLocked(f, fo, s.stream.events[start:])
}

// publishLocked sends the session's stream again from the start, after it was loaded or read
// again: opener, when there is one, gets it as the answer to its session/open, and every other
// follower gets session/reset with reason first.
func (s *Session) publishLocked(opener Follower, fo *following, answer func(opened map[string]any), reason string) {
	if opener != nil {
		start, opened := s.openedLocked(opener, fo)
		opened["replay"] = "full"
		answer(opened)
		s.sendLocked(opener, fo, s.stream.events[start:])
	}
	for f, following := range s.followers {
		// One that's behind gets the reset once it has taken what's waiting, since its position
		// isn't in this stream.
		if f != opener && s.keepsUpLocked(f, following) {
			s.resetLocked(f, following, reason)
		}
	}
	if opener != nil {
		s.followers[opener] = fo
	}
	s.scheduleIdleLocked()
}

// logPiecesLocked records how much of a session a client asked for in pieces.
func (s *Session) logPiecesLocked(fo *following) {
	if fo.pieces == 0 {
		return
	}
	s.m.log.Info("sent a session's earlier pieces", "lineId", s.line.ID(), "pieces", fo.pieces, "bytes", fo.pieceBytes,
		"duration", time.Since(fo.openedAt).Round(time.Millisecond))
	fo.pieces, fo.pieceBytes = 0, 0
}
