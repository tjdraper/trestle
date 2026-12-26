package tui

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

func pngOf(width, height int) []byte {
	p := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			p.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), 90, 255}) //nolint:gosec // G115: wrapping is fine for a test's colors.
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, p)
	return out.Bytes()
}

func heldImage(width, height int) client.Notification {
	return event(1, fmt.Sprintf(`{"sessionUpdate":"agent_message_chunk","messageId":"image","content":{"type":"image","mimeType":"image/png","data":%q}}`,
		base64.StdEncoding.EncodeToString(pngOf(width, height))))
}

// waitForPicture loads and scales what's near the screen, however long that takes.
func (s *screen) waitForPicture() []tea.Image {
	s.t.Helper()
	s.send(tea.FocusMsg{})
	for _, p := range s.view.elements.pictures {
		// What the helper gave up waiting for is asked for again.
		p.fitting = false
		if p.state == pictureLoading {
			p.state = pictureWaiting
		}
	}
	for range 3 {
		s.finish(s.app.showing.tendPictures())
		s.app.View()
	}
	out := s.app.View().Images
	if len(out) == 0 {
		s.t.Fatalf("no picture was drawn:\n%s", strings.Join(s.rows(), "\n"))
	}
	return out
}

// finish runs a command to its end.
func (s *screen) finish(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, each := range msg {
			s.finish(each)
		}
	default:
		s.app.Update(msg)
	}
}

func TestAPictureShowsWhereTheTerminalDrawsThem(t *testing.T) {
	t.Parallel()

	s := newScreen(t, 100, 40, heldImage(400, 200), message(2, "agent", "b", "After it"))
	s.expect("▣ Image, 400 × 200")
	s.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks, CellWidth: 10, CellHeight: 20})
	s.expect("▣ Image, 400 × 200")

	s.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20})
	got := s.waitForPicture()
	s.expectNot("▣ Image")
	if len(got) != 1 || got[0].Width != 40 || got[0].Height != 10 {
		t.Fatalf("drew %+v", got)
	}
	_, after := s.find("After it")
	if got[0].Y+got[0].Height > after {
		t.Errorf("it covers the text at row %d: %+v", after, got[0])
	}
}

func TestAPictureIsClippedToTheTranscript(t *testing.T) {
	t.Parallel()

	events := []client.Notification{heldImage(800, 1200)}
	for i := range 40 {
		events = append(events, message(i+2, "user", fmt.Sprint(i), "A prompt"))
	}
	s := newScreen(t, 100, 30, events...)
	s.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolSixel, CellWidth: 10, CellHeight: 20})
	s.view.toStart()
	s.waitForPicture()
	for range 25 {
		v := s.app.View()
		p := s.app.pane("transcript")
		for _, im := range v.Images {
			if im.Clip.Min.Y < p.y || im.Clip.Max.Y > p.y+p.height {
				t.Fatalf("a picture could be drawn outside the transcript: %+v", im)
			}
		}
		s.view.scroll(1)
	}
	if v := s.app.View(); len(s.app.pictures) != 0 || len(v.Images) != 0 {
		t.Error("it’s still drawn once it’s scrolled away")
	}
}

func TestSixelStripsLeaveNoGaps(t *testing.T) {
	t.Parallel()

	for _, cellHeight := range []int{12, 15, 20, 29} {
		b := box{cols: 4, rows: 7, cellWidth: 10, cellHeight: cellHeight}
		whole := image.NewRGBA(image.Rect(0, 0, 40, 7*cellHeight))
		reached := 0
		for _, s := range inStrips(whole, b, tea.ImageProtocolSixel).strips {
			from := s.at * cellHeight
			if from > reached {
				t.Errorf("cells of %d: nothing between %d and %d", cellHeight, reached, from)
			}
			drawn := s.rows * cellHeight
			reached = from + drawn - drawn%sixelBand
		}
		if left := 7*cellHeight - reached; left >= sixelBand {
			t.Errorf("cells of %d: %d left out at the end", cellHeight, left)
		}
	}
}

func TestRowsAreToldApartWithoutLookingDifferent(t *testing.T) {
	t.Parallel()

	screen := strings.Repeat("\n", 150) + "\x1b[0;1m▌ bold\x1b[0m\n\x1b[38;5;4m\n  same\n  same"
	out := strings.Split(unlikeEachOther(screen), "\n")
	seen := map[string]bool{}
	for y, r := range out {
		plain := ansi.Strip(r)
		if seen[plain] {
			t.Fatalf("row %d is like another", y)
		}
		seen[plain] = true
		if before := strings.Split(screen, "\n")[y]; ansi.StringWidth(before) != 0 && ansi.StringWidth(r) != ansi.StringWidth(before) {
			t.Errorf("row %d went from %d cells to %d", y, ansi.StringWidth(before), ansi.StringWidth(r))
		}
	}
}

func TestAnImageThatIsTooLargeToDecodeIsNeverDecoded(t *testing.T) {
	t.Parallel()

	data := pngOf(1, 1)
	copy(data[16:24], []byte{0, 1, 0, 0, 0, 1, 0, 0}) // 65536 by 65536, in the header.
	p := &picture{}
	p.took(data, nil)
	if p.state == pictureLoaded {
		t.Fatal("it would be decoded")
	}
}

func TestAWebImageWaitsForAPerson(t *testing.T) {
	t.Parallel()

	asked := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		_, _ = w.Write(pngOf(100, 100))
	}))
	defer server.Close()

	s := newScreen(t, 100, 40, message(1, "agent", "a", "Look:\n\n![a chart]("+server.URL+"/x.png)"))
	s.app.env.Web = server.Client().Transport
	s.app.around.trusted.path = filepath.Join(t.TempDir(), "trusted.json")
	s.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20})
	s.send(tick{})
	s.expect("Image: a chart", server.URL+"/x.png", "Load image")
	if asked != 0 {
		t.Fatal("it was asked for before a person chose to")
	}
	p := s.view.elements.pictureNamed(onWeb, server.URL+"/x.png", "")
	s.finish(s.app.showing.choose(&target{kind: toLoad, picture: p}))
	s.waitForPicture()
	s.expectNot("Load image")
	if asked != 1 {
		t.Errorf("it was asked for %d times", asked)
	}
}

func TestFetchingRefusesAnotherHostAndPlainHTTP(t *testing.T) {
	t.Parallel()

	reached := false
	other := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer other.Close()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, other.URL, http.StatusFound)
		case "/plain":
			http.Redirect(w, r, "http://example.invalid/x", http.StatusFound)
		case "/large":
			_, _ = w.Write(make([]byte, largestLoaded+1))
		}
	}))
	defer server.Close()
	web := server.Client().Transport
	for _, address := range []string{server.URL + "/away", server.URL + "/plain", strings.Replace(server.URL, "https", "http", 1), "file:///etc/hosts"} {
		if _, err := fetchImage(t.Context(), web, address); err == nil {
			t.Errorf("%s was fetched", address)
		}
	}
	if _, err := fetchImage(t.Context(), web, server.URL+"/large"); !errors.Is(err, errTooLarge) {
		t.Errorf("a large one gave %v", err)
	}
	if reached {
		t.Error("the other host was asked")
	}
}

func TestTrustedHostsAreKeptAndCanBeTakenOut(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "a", "trusted.json")
	kept := readTrustedImages(path)
	if err := errors.Join(kept.trustHost("Example.com"), kept.trustRunner("hash", "Clu")); err != nil {
		t.Fatal(err)
	}
	s := newScreen(t, 100, 40)
	s.app.around.trusted = readTrustedImages(path)
	if !s.app.around.trusted.trustsHost("https://example.com/x.png") || s.app.around.trusted.trustsHost("http://example.com/x.png") ||
		s.app.around.trusted.trustsHost("https://example.com.evil.example/x.png") {
		t.Fatal("it trusts the wrong hosts")
	}
	s.app.showing = nil
	s.key("i")
	s.expect("example.com", "Clu")
	s.key("enter")
	s.key("y")
	if got := readTrustedImages(path); len(got.Hosts) != 0 || got.Runners["hash"] != "Clu" {
		t.Fatalf("what’s left is %+v", got)
	}
}

func TestImagesFarFromTheScreenAreLetGoOfBySize(t *testing.T) {
	t.Parallel()

	s := newScreen(t, 100, 40, heldImage(40, 40))
	s.app.around.images = tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20}
	s.send(tea.FocusMsg{})
	add := func(kind pictureKind, where string) *picture {
		p := s.view.elements.pictureNamed(kind, where, "")
		p.data, p.state = make([]byte, keptData), pictureLoaded
		return p
	}
	chosen, loadable := add(onWeb, "https://example.com/a.png"), add(inSession, "s:1:0")

	s.app.showing.tendPictures()

	if loadable.data != nil || loadable.state != pictureWaiting {
		t.Error("one that can load again is still held")
	}
	if chosen.data == nil {
		t.Error("one a person chose to load would have to be chosen again")
	}
}
