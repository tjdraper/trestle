package pairing

import (
	"errors"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestTokenWorksOnceAndOnlyWhileOpen(t *testing.T) {
	// Arrange
	c := &clock{t: time.Date(2026, 12, 11, 16, 0, 0, 0, time.UTC)}
	w := NewWindows(c.now)
	used := w.Open("mac", false)
	expired := w.Open("mac", false)
	closed := w.Open("mac", false)
	w.Close(closed.ID)

	// Act
	_, first := w.Take(used.Token)
	_, again := w.Take(used.Token)
	c.t = c.t.Add(Lifetime)
	_, late := w.Take(expired.Token)
	_, afterClose := w.Take(closed.Token)
	_, guessed := w.Take("pt_guessed")

	// Assert
	if !first {
		t.Error("an open window's token didn't work")
	}
	if again || late || afterClose || guessed {
		t.Errorf("used %v, expired %v, closed %v, guessed %v: want all refused", again, late, afterClose, guessed)
	}
}

func TestFindDoesNotUseTheTokenUp(t *testing.T) {
	// Arrange
	w := NewWindows(time.Now)
	win := w.Open("mac", true)

	// Act
	found, valid := w.Find(win.Token)
	taken, ok := w.Take(win.Token)

	// Assert
	if !valid || !found.ForRunner || !ok || taken.ID != win.ID || taken.Opener != "mac" {
		t.Errorf("Find %+v %v, then Take %+v %v", found, valid, taken, ok)
	}
}

func TestCodeRoundTrips(t *testing.T) {
	// Arrange
	code := Code{Name: "Ivy", Addresses: []string{"100.64.0.2:4485", "[fd7a::2]:4485"}, KeyHash: "aGFzaA==", Token: "tok", ExpiresAt: "2026-12-11T16:05:00Z"}

	// Act
	parsed, err := ParseCode("  " + code.String() + "\n")
	_, bad := ParseCode("trestle-pair-1.bm90IGpzb24")

	// Assert
	if err != nil || parsed.Name != "Ivy" || len(parsed.Addresses) != 2 || parsed.Addresses[1] != "[fd7a::2]:4485" || parsed.Token != "tok" {
		t.Errorf("parsed %+v, %v", parsed, err)
	}
	if !errors.Is(bad, ErrBadCode) {
		t.Errorf("a code that isn't JSON gave %v, want ErrBadCode", bad)
	}
}
