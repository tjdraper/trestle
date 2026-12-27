package tui

import (
	"fmt"
	"image/color"
	"math"
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// theme is the terminal's own colors, as far as it has said what they are, and what each role is
// mixed to from them.
type theme struct {
	profile    colorprofile.Profile
	text, back color.Color
	palette    [16]color.Color
	// mixed are the parameters that select each role's color, or nil for a terminal with only 16
	// colors, or one that hasn't said what they are.
	mixed map[role]string
}

// askForColors asks the terminal for its colors. It's asked again now and then, since few terminals
// say when their theme changes.
func askForColors() tea.Cmd {
	var ask strings.Builder
	for i := range 16 {
		fmt.Fprintf(&ask, "\x1b]4;%d;?\x07", i)
	}
	return tea.Batch(tea.RequestForegroundColor, tea.RequestBackgroundColor, tea.Raw(ask.String()))
}

// askForTrueColor finds out whether a terminal draws every color, which SSH doesn't pass on. It's
// asked only of one that has said its version, since Apple's Terminal prints the question instead.
func (t *theme) askForTrueColor() tea.Cmd {
	if t.profile >= colorprofile.TrueColor {
		return nil
	}
	return tea.Batch(tea.RequestCapability("RGB"), tea.RequestCapability("Tc"))
}

// take takes the terminal's answers, and reports whether msg was one.
func (t *theme) take(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case tea.ColorProfileMsg:
		t.profile = msg.Profile
	case tea.ForegroundColorMsg:
		t.text = msg.Color
	case tea.BackgroundColorMsg:
		t.back = msg.Color
	case uv.UnknownOscEvent:
		if !t.takePalette(string(msg)) {
			return false
		}
	default:
		return false
	}
	t.mix()
	return true
}

var paletteAnswer = regexp.MustCompile(`(\d+);(rgba?:[0-9a-fA-F/]+|#[0-9a-fA-F]+)`)

func (t *theme) takePalette(answer string) bool {
	rest, ok := strings.CutPrefix(answer, "\x1b]4;")
	if !ok {
		return false
	}
	for _, m := range paletteAnswer.FindAllStringSubmatch(rest, -1) {
		if i, err := strconv.Atoi(m[1]); err == nil && i < len(t.palette) {
			if c := ansi.XParseColor(m[2]); c != nil {
				t.palette[i] = c
			}
		}
	}
	return true
}

type rgb [3]float64

func rgbOf(c color.Color) rgb {
	r, g, b, _ := c.RGBA()
	return rgb{float64(r) / 0xffff, float64(g) / 0xffff, float64(b) / 0xffff}
}

func (c rgb) toward(other rgb, by float64) rgb {
	for i := range c {
		c[i] += (other[i] - c[i]) * by
	}
	return c
}

func (c rgb) rgba() color.RGBA {
	at := func(i int) uint8 { return uint8(math.Round(min(max(c[i], 0), 1) * 255)) }
	return color.RGBA{at(0), at(1), at(2), 255}
}

func (c rgb) luminance() float64 {
	for i := range c {
		if c[i] <= 0.04045 {
			c[i] /= 12.92
		} else {
			c[i] = math.Pow((c[i]+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}

func contrast(a, b rgb) float64 {
	x, y := a.luminance(), b.luminance()
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// legible moves a color toward the text's until it stands out enough from what's behind it, since
// some themes' own yellow or blue is close to their background.
func legible(c, back, text rgb, least float64) rgb {
	for by := 0.0; by < 1; by += 0.05 {
		if mixed := c.toward(text, by); contrast(mixed, back) >= least {
			return mixed
		}
	}
	return text
}

func (t *theme) mix() {
	t.mixed = nil
	if t.text == nil || t.back == nil || t.profile < colorprofile.ANSI256 {
		return
	}
	text, back := rgbOf(t.text), rgbOf(t.back)
	own := func(i int) rgb {
		if t.palette[i] == nil {
			return text
		}
		return rgbOf(t.palette[i])
	}
	mixed := map[role]string{}
	write := func(r role, c rgb) { mixed[r] = "38;" + t.parameters(c) }
	write(roleDim, legible(back.toward(text, 0.5), back, text, min(4.5, 0.75*contrast(text, back))))
	write(roleLine, back.toward(text, 0.28))
	for r, i := range map[role]int{
		roleAccent: 4, roleNeedsYou: 3, roleFailed: 1, roleAdded: 2,
		roleKeyword: 5, roleString: 2, roleNumber: 6, roleName: 4,
	} {
		if t.palette[i] == nil {
			// The color itself is still there to use, only not to mix.
			mixed[r] = strconv.Itoa(30 + i)
			continue
		}
		c := legible(own(i), back, text, 3.5)
		if c == own(i) && t.profile == colorprofile.ANSI256 {
			mixed[r] = "38;5;" + strconv.Itoa(i)
			continue
		}
		write(r, c)
	}

	fill := func(r role, toward rgb, by float64) {
		c := back.toward(toward, by)
		if t.profile == colorprofile.ANSI256 {
			mixed[r] = "5;" + strconv.Itoa(grayNear(c, back))
			return
		}
		mixed[r] = t.parameters(c)
	}
	fill(fillPrompt, text, 0.09)
	fill(fillCode, text, 0.07)
	fill(fillButton, text, 0.13)
	fill(fillChosen, own(4), 0.22)
	fill(fillSelected, own(4), 0.42)
	t.mixed = mixed
}

// nearest256 is the nearest of the 256 colors past the terminal's own 16.
func nearest256(c rgb) int {
	best, least := 0, math.Inf(1)
	try := func(i int, other rgb) {
		// Weighted as the eye does, so a red never comes out gray.
		r, dr, dg, db := (c[0]+other[0])/2, c[0]-other[0], c[1]-other[1], c[2]-other[2]
		if d := (2+r)*dr*dr + 4*dg*dg + (3-r)*db*db; d < least {
			best, least = i, d
		}
	}
	levels := [...]float64{0, 95, 135, 175, 215, 255}
	for i := range 216 {
		try(16+i, rgb{levels[i/36] / 255, levels[i/6%6] / 255, levels[i%6] / 255})
	}
	for i := range 24 {
		gray := float64(8+10*i) / 255
		try(232+i, rgb{gray, gray, gray})
	}
	return best
}

// grayNear is the nearest of the 256 colors' grays to a fill that still shows on the background. The
// other colors are too far apart for a quiet one: the nearest to a dark shade can be a bright navy.
func grayNear(c, back rgb) int {
	const first, grays = 232, 24
	level := func(i int) float64 { return float64(8+10*i) / 255 }
	mean := func(c rgb) float64 { return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2] }
	step := 1
	if mean(c) < mean(back) {
		step = -1
	}
	i := min(max(int(math.Round((mean(c)*255-8)/10)), 0), grays-1)
	for i+step >= 0 && i+step < grays && math.Abs(level(i)-mean(back)) < 0.03 {
		i += step
	}
	return first + i
}

// parameters select a color, after the 38 or 48 that says what it's for.
func (t *theme) parameters(c rgb) string {
	if t.profile == colorprofile.ANSI256 {
		return "5;" + strconv.Itoa(nearest256(c))
	}
	v := c.rgba()
	return fmt.Sprintf("2;%d;%d;%d", v.R, v.G, v.B)
}

// basicText is how each role is written in the terminal's 16 colors.
var basicText = map[role]string{
	roleDim: "2", roleLine: "2", roleAccent: "34", roleNeedsYou: "33", roleFailed: "31", roleAdded: "32",
	roleKeyword: "35", roleString: "32", roleNumber: "36", roleName: "34",
	fillPrompt: "34", fillCode: "2", fillButton: "2",
}

// pen is how text is drawn at a point in a screen.
type pen struct {
	flags      [10]bool
	text, back role
}

var penCodes = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

// paint turns the roles in a screen into colors.
func (t *theme) paint(screen string) string {
	var out strings.Builder
	out.Grow(len(screen) * 2)
	var p pen
	at := 0
	for _, m := range penCodes.FindAllStringSubmatchIndex(screen, -1) {
		out.WriteString(t.ends(p, screen[at:m[0]]))
		p.take(screen[m[2]:m[3]])
		out.WriteString(t.sequence(p))
		at = m[1]
	}
	out.WriteString(t.ends(p, screen[at:]))
	return out.String()
}

func (p *pen) take(parameters string) {
	list := strings.Split(parameters, ";")
	for i := 0; i < len(list); i++ {
		n, _ := strconv.Atoi(list[i])
		switch {
		case n == 0:
			*p = pen{}
		case n < 10:
			p.flags[n] = true
		case n == 22:
			p.flags[1], p.flags[2] = false, false
		case n > 22 && n < 30:
			p.flags[n-20] = false
		case n == 39:
			p.text = 0
		case n == 49:
			p.back = 0
		case (n == 38 || n == 48) && i+2 < len(list):
			value, _ := strconv.Atoi(list[i+2])
			if n == 38 {
				p.text = role(value) //nolint:gosec // G115: only roles are written as indexed colors.
			} else {
				p.back = role(value) //nolint:gosec // G115: as above.
			}
			i += 2
		}
	}
}

func (t *theme) sequence(p pen) string {
	out := "\x1b[0"
	if p.back == fillPaper {
		switch t.profile {
		case colorprofile.TrueColor:
			return out + ";38;2;0;0;0;48;2;255;255;255m"
		case colorprofile.ANSI256:
			return out + ";38;5;16;48;5;231m"
		}
		return out + ";30;107m"
	}
	if t.mixed == nil && (p.back == fillChosen || p.back == fillSelected || p.text == fillChosen) {
		// Without fills, what's chosen or selected is the only thing reversed, and in one color, so
		// it's one block however its text is styled.
		if p.flags[1] {
			out += ";1"
		}
		if p.back == fillSelected {
			return out + ";7m"
		}
		return out + ";34;7m"
	}
	for n, on := range p.flags {
		if on {
			out += ";" + strconv.Itoa(n)
		}
	}
	switch {
	case p.text == 0:
	case t.mixed == nil:
		out += ";" + basicText[p.text]
	case p.text.isFill():
		out += ";38;" + t.mixed[p.text]
	default:
		out += ";" + t.mixed[p.text]
	}
	if p.back != 0 && t.mixed != nil {
		out += ";48;" + t.mixed[p.back]
	}
	return out + "m"
}

// ends draws the ends of a fill for a theme without them.
func (t *theme) ends(p pen, text string) string {
	if t.mixed != nil || !p.text.isFill() {
		return text
	}
	start, end := "[", "]"
	switch p.text {
	case fillChosen:
		start, end = " ", " "
	case fillCode:
		start, end = "`", "`"
	case fillPrompt:
		start, end = "┃", " "
	}
	return strings.NewReplacer(edgeStart, start, edgeEnd, end).Replace(text)
}
