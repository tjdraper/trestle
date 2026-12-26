package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

func TestThumbIsAtAnEndOnlyWhenThePaneIs(t *testing.T) {
	t.Parallel()

	for _, height := range []int{3, 10, 40} {
		for _, total := range []int{height + 1, height * 2, height * 500} {
			for top := range total - height + 1 {
				// Act
				at, size := (&pane{height: height, total: total, top: top}).thumb()

				// Assert
				if at < 0 || at+size > height {
					t.Fatalf("the thumb is at %d to %d of %d", at, at+size, height)
				}
				if height-size > 1 && ((at == 0) != (top == 0) || (at+size == height) != (top == total-height)) {
					t.Fatalf("%d of %d rows down, in %d, the thumb is at %d to %d", top, total, height, at, at+size)
				}
			}
		}
	}
}

func many(from, to int) (events []client.Notification) {
	for i := from; i < to; i++ {
		events = append(events, message(i, "agent", fmt.Sprint("m", i), fmt.Sprintf("Message %d. %s", i, strings.Repeat("More of it. ", i%23))))
	}
	return events
}

func sizeOf(events []client.Notification) int {
	size := 0
	for _, n := range events {
		size += len(n.Params)
	}
	return size
}

func TestBarCountsWhatHasNotLoaded(t *testing.T) {
	t.Parallel()

	// Arrange
	all := many(0, 1000)
	s := newScreen(t, 100, 40)
	thumb := func() (at int, more bool) {
		s.app.draw()
		p := s.app.pane("transcript")
		at, _ = p.thumb()
		return at, !s.view.isWhole()
	}
	load := func(from, to int) {
		size, before := sizeOf(all[:from]), fmt.Sprint("s:", from)
		if from == 0 {
			s.view.addEarlier(all[from:to], nil, &size)
			return
		}
		s.view.addEarlier(all[from:to], &before, &size)
	}
	size, before := sizeOf(all[:900]), "s:900"
	s.view.restart(&before, &size)
	for _, n := range all[900:] {
		s.view.apply(n)
	}
	s.view.toStart()
	was, _ := thumb()

	// Act
	for from := 800; from >= 0; from -= 100 {
		load(from, from+100)
		at, more := thumb()

		// Assert
		if more && at == 0 {
			t.Errorf("the thumb is at the top with %d messages above", from)
		}
		if at < was-1 || at > was+1 {
			t.Errorf("the thumb went from %d to %d as a piece came", was, at)
		}
		was = at
	}

	// Act
	s.view.toStart()

	// Assert
	if at, _ := thumb(); at != 0 {
		t.Errorf("the thumb is at %d at the start of the session", at)
	}
}

func TestDraggingTheBarToTheTopLoadsWhatIsNeeded(t *testing.T) {
	t.Parallel()

	// Arrange
	all := many(0, 600)
	s := newScreen(t, 100, 40)
	open := s.app.showing
	size, before := sizeOf(all[:500]), "s:500"
	s.view.restart(&before, &size)
	for _, n := range all[500:] {
		s.view.apply(n)
	}
	s.app.draw()
	open.loading = true // Stands for a request on its way, since there's no runner here.
	open.link.client = &client.Client{}
	p := s.app.pane("transcript")
	at, _ := p.thumb()

	// Act
	s.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: p.barX, Y: p.y + at})
	s.dragTo(p.barX, 0)
	s.release(p.barX, 0)
	pieces := 0
	for from := 400; from >= 0 && open.seeking != nil; from -= 100 {
		size, before := sizeOf(all[:from]), fmt.Sprint("s:", from)
		piece := piece{Events: all[from : from+100], Earlier: &before, EarlierSize: &size}
		if from == 0 {
			piece.Earlier = nil
		}
		open.loading = true
		_ = open.tookEarlier(earlierLoaded{session: open, from: open.view.transcript, piece: piece})
		pieces++
	}

	// Assert
	if pieces != 5 || !s.view.isWhole() || open.seeking != nil {
		t.Errorf("it took %d pieces, and has the whole session: %v", pieces, s.view.isWhole())
	}
	if rows := strings.Join(s.rows(), "\n"); !strings.Contains(rows, "Message 0.") {
		t.Errorf("the start isn't on screen:\n%s", rows)
	}
}
