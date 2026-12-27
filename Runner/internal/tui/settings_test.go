package tui

import (
	"encoding/json"
	"image/color"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"rsc.io/qr"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/pairing"
	"github.com/tjdraper/trestle/Runner/internal/socket/sockettest"
)

// openSettings opens the settings on a runner once they've loaded.
func (term *terminal) openSettings(l *runnerLink) *settingsPage {
	term.t.Helper()
	term.run(term.app.openSettings(l))
	term.waitUntil("the settings", func() bool { return l.details != nil && len(l.lines) > 0 && l.lines[0].State == "running" })
	return term.app.settings
}

// choose moves to a row, and presses Return on it.
func (term *terminal) choose(id string) {
	term.t.Helper()
	p := term.app.settings
	p.cursor = id
	if rows := p.rows(time.Now()); rows[p.at(rows)].id != id || rows[p.at(rows)].do == nil {
		term.t.Fatalf("there's nothing to choose at %s:\n%s", id, term.text())
	}
	term.press("enter")
}

// withClu is a TUI on Ivy that's paired with Clu, with Clu's settings open.
func withClu(t *testing.T, platform string, keys *testKeys) (term *terminal, clu string) {
	t.Helper()
	ivy := sockettest.StartPairable(t, "Ivy", recording("idle.json"))
	clu = sockettest.StartPairable(t, "Clu", recording("idle.json"))
	a := newApp(t.Context(), Env{SocketPath: ivy, Version: "test", Platform: platform, DeviceName: "Ivy", Keys: keys})
	term = startTerminal(t, a)
	term.send(tea.WindowSizeMsg{Width: 120, Height: 80})
	term.unlock()
	term.waitFor("● Ivy")
	term.press("s")
	term.waitFor("Paired Devices")
	term.press("c")
	term.send(tea.PasteMsg{Content: openWindow(t, clu)})
	term.press("enter")
	term.waitUntil("Clu's settings", func() bool {
		l := term.app.settings.link
		return l.name == "Clu" && l.details != nil && len(l.lines) > 0 && l.lines[0].State == "running"
	})
	return term, clu
}

// pairPhone pairs another device with the code on screen, and returns its connection's error.
func (term *terminal) pairPhone(code string) error {
	_, err := Env{Keys: &testKeys{}, DeviceName: "Phone", Platform: "iOS", Version: "test"}.pair(term.t.Context(), code, nil)
	return err
}

func (term *terminal) codeOnScreen() string {
	term.t.Helper()
	term.waitFor("Expires in")
	return string(term.app.settings.panel.(*pairingPanel).window.Code)
}

func TestARemoteRunnersPairingWindowNeedsThePasswordAgainOnLinux(t *testing.T) {
	t.Parallel()

	// Arrange
	keys := &testKeys{}
	term, _ := withClu(t, "Linux", keys)

	// Act
	term.choose("pair")
	term.press("enter")
	term.settle()

	// Assert
	if keys.proofs != 0 {
		t.Fatal("it asked for a proof without a password")
	}

	// Act
	term.typeText("wrong")
	term.press("enter")

	// Assert
	term.waitFor("That isn’t your account password.")
	if text := term.text(); strings.Contains(text, "wrong") || strings.Contains(text, "trestle-pair") {
		t.Fatalf("a wrong password left this on screen:\n%s", text)
	}

	// Act
	term.typeText(testPassword)
	term.press("enter")
	code := term.codeOnScreen()
	err := term.pairPhone(code)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	term.waitFor("✓ Phone paired with Clu.")
	if strings.Contains(term.text(), "trestle-pair") {
		t.Error("the used code is still on screen")
	}

	// Act
	term.press("enter")
	term.waitFor("App on iOS")
	var phone string
	for _, d := range term.app.settings.link.details.devices {
		if d.Name == "Phone" {
			phone = d.DeviceID
		}
	}
	term.choose("device/" + phone)
	term.waitFor("Revoke Phone?")
	term.press("y")

	// Assert
	term.waitUntil("the phone revoked", func() bool { return !strings.Contains(term.text(), "Phone") })
}

func TestAPairingWindowOnAMacNeedsTheSystemsDialog(t *testing.T) {
	t.Parallel()

	// Arrange
	keys := &testKeys{}
	term, _ := withClu(t, "macOS", keys)

	// Act
	term.choose("pair")

	// Assert
	term.waitFor("which can’t be")
	if term.app.settings.panel != nil || keys.proofs != 0 {
		t.Fatal("it went on without a dialog to ask in")
	}

	// Act
	keys.asks = true
	term.choose("pair")
	term.press("enter")

	// Assert
	term.waitFor("Nobody answered the dialog")

	// Act
	keys.mu.Lock()
	keys.confirms = true
	keys.mu.Unlock()
	term.press("enter")

	// Assert
	term.codeOnScreen()
}

func TestThisLinuxComputersRunnerChecksThePasswordItself(t *testing.T) {
	t.Parallel()

	// Arrange
	term, _ := withClu(t, "Linux", &testKeys{})
	term.openSettings(term.app.links[0])

	// Act
	term.choose("pair")
	term.typeText("wrong")
	term.press("enter")
	term.waitFor("That isn’t your account password.")
	term.typeText(" right pass ")
	term.press("enter")

	// Assert
	term.codeOnScreen()
}

func TestLeavingAPairingWindowClosesIt(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(*terminal){
		"closing it": func(term *terminal) { term.press("esc"); term.settle() },
		"locking":    func(term *terminal) { term.press("ctrl+l") },
		"quitting":   func(term *terminal) { term.app.closePairingWindow() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			term, _ := withClu(t, "Linux", &testKeys{})
			term.choose("pair")
			term.typeText(testPassword)
			term.press("enter")
			code := term.codeOnScreen()

			// Act
			leave(term)

			// Assert
			if err := term.pairPhone(code); err == nil {
				t.Error("a device paired with a code nobody is showing")
			}
			if strings.Contains(term.text(), "trestle-pair") {
				t.Error("the code is still on screen")
			}
		})
	}
}

func TestLoggingALineIn(t *testing.T) {
	t.Parallel()

	// Arrange
	term, _ := withClu(t, "Linux", &testKeys{})
	p := term.app.settings
	logIn := func() { term.run(p.logIn(p.link.lines[0])) }

	// Act
	logIn()

	// Assert
	term.waitFor("https://example.com/oauth?code=true")
	term.waitFor("Answer")

	// Act
	term.typeText("bad")
	term.press("enter")

	// Assert
	term.waitFor("Logging in failed.")
	if strings.Contains(term.text(), "bad") {
		t.Errorf("the code is still on screen:\n%s", term.text())
	}

	// Act
	term.press("enter")
	logIn()
	term.waitFor("Answer")
	term.send(tea.PasteMsg{Content: " good\n"})
	term.press("enter")

	// Assert
	term.waitFor("✓ Logged in.")
}

func TestOnlyAWebPageIsOfferedToOpenFromALogin(t *testing.T) {
	t.Parallel()
	for address, want := range map[string]bool{
		"https://claude.ai/oauth?code=true": true, "http://claude.ai": false, "file:///etc/passwd": false, "https://": false,
		"https://claude.ai/\x1b]0;x\x07": false, "https://claude.ai/a b": false, "x-apple.systempreferences:": false, "": false,
	} {
		// Act
		got := loginLink(address)

		// Assert
		if (got != "") != want {
			t.Errorf("%q came back as %q", address, got)
		}
	}
}

func TestLettingRunnersDriveOneNeedsAPersonToConfirm(t *testing.T) {
	t.Parallel()

	// Arrange
	term, _ := withClu(t, "Linux", &testKeys{})
	allowed := func() bool { return term.app.settings.link.details.settings.AllowRunners }

	// Act
	term.choose("allowRunners")
	term.waitFor("Let other runners drive Clu?")
	term.press("enter", "n")
	term.settle()

	// Assert
	if allowed() {
		t.Fatal("it was turned on without a yes")
	}

	// Act
	term.choose("allowRunners")
	term.press("y")

	// Assert
	term.waitUntil("runners allowed", allowed)

	// Act
	term.choose("pair")
	term.typeText("runner")
	term.press("enter")
	term.typeText(testPassword)
	term.press("enter")
	code := term.codeOnScreen()
	term.run(term.app.openSettings(term.app.links[0]))
	term.waitUntil("Ivy's settings", func() bool { return term.app.settings.link.name == "Ivy" })

	// Assert
	if err := term.pairPhone(code); err == nil {
		t.Error("the window stayed open after leaving its runner's settings")
	}
}

func TestChangingARunnersNetworkSaysWhoLosesIt(t *testing.T) {
	t.Parallel()

	// Arrange
	term, _ := withClu(t, "Linux", &testKeys{})
	port := term.app.settings.link.details.settings.ListenPort

	// Act
	term.choose("port")
	term.press("backspace")
	term.press("enter")

	// Assert
	term.waitUntil("asking first", func() bool {
		text := term.text()
		return strings.Contains(text, "has to pair again") || strings.Contains(text, "from 1024 to 65535")
	})

	// Act
	term.press("esc")
	term.choose("idle")
	term.press("backspace", "backspace")
	term.typeText("25")
	term.press("enter")

	// Assert
	term.waitFor("25 min")
	if now := term.app.settings.link.details.settings.ListenPort; now != port {
		t.Errorf("the port changed from %d to %d without a yes", port, now)
	}
}

func TestForgettingARunnerRevokesThisDeviceThere(t *testing.T) {
	t.Parallel()

	// Arrange
	keys := &testKeys{}
	term, clu := withClu(t, "Linux", keys)

	// Act
	term.choose("forget")
	term.waitFor("Forget Clu?")
	term.press("y")
	term.waitUntil("Clu forgotten", func() bool { return len(term.app.links) == 1 })

	// Assert
	if term.app.settings.link.name != "Ivy" || len(keys.runners) != 0 {
		t.Errorf("it shows %s, and the app still has %d pairings", term.app.settings.link.name, len(keys.runners))
	}
	c, err := client.Dial(t.Context(), clu, client.Hello{Name: "test", Version: "test", Platform: "macOS", Interactive: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	var left struct {
		Devices []device `json:"devices"`
	}
	if err := c.Call(t.Context(), "devices/list", nil, &left); err != nil || len(left.Devices) != 0 {
		t.Errorf("Clu still lists %+v, %v", left.Devices, err)
	}
}

func TestAFailedUpdateShowsItsLastLines(t *testing.T) {
	t.Parallel()

	// Arrange
	data, _ := json.Marshal(map[string]string{"output": strings.Repeat("downloading\n", 20) + "\x1b[31mno space left\x1b[0m\n"})

	// Act
	got := updateFailure("Claude", &client.Error{Code: codeUpdateFailed, Message: "x", Data: data})

	// Assert
	if !strings.HasPrefix(got, "Claude didn’t update. It said:\n") || !strings.HasSuffix(got, "\nno space left") || strings.Count(got, "\n") != shownOutput {
		t.Errorf("got %q", got)
	}
}

func TestAQRCodeIsDrawnWholeInBlackOnWhite(t *testing.T) {
	t.Parallel()

	// Arrange
	text := pairing.Code{Name: "Clu", Addresses: []string{"100.64.0.7:4485", "192.168.1.20:4485"}, KeyHash: strings.Repeat("k", 44), Token: strings.Repeat("t", 24), ExpiresAt: "2026-12-26T15:00:00Z"}.String()
	want, err := qr.Encode(text, qr.L)
	if err != nil {
		t.Fatal(err)
	}

	// Act
	rows, width := qrCode(text)

	// Assert
	if width != want.Size+2*quietZone {
		t.Fatalf("it's %d wide, for a code of %d", width, want.Size)
	}
	for y, r := range rows {
		cells := []rune(regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(r.text, ""))
		if len(cells) != width {
			t.Fatalf("row %d is %d cells", y, len(cells))
		}
		for x, c := range cells {
			mx, my := x-quietZone, 2*y-quietZone
			if above, below := c == '█' || c == '▀', c == '█' || c == '▄'; above != want.Black(mx, my) || below != want.Black(mx, my+1) {
				t.Fatalf("the module at %d, %d is wrong", mx, my)
			}
		}
	}
	for _, th := range []*theme{{}, themed(colorprofile.TrueColor, color.White, color.Black), themed(colorprofile.ANSI256, color.Black, color.White)} {
		if painted := th.paint(rows[0].text); strings.Contains(painted, "200") || !strings.Contains(painted, "107") && !strings.Contains(painted, "48;2;255;255;255") && !strings.Contains(painted, "48;5;231") {
			t.Errorf("it's painted %q", painted[:60])
		}
	}
}
