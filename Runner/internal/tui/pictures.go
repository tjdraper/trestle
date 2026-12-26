package tui

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // decodes a GIF's first frame.
	_ "image/jpeg" // decodes JPEG.
	_ "image/png"  // decodes PNG.
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decodes WebP.

	"github.com/tjdraper/trestle/Runner/internal/client"
)

const (
	// tallestPicture keeps some of the conversation in view beside a picture, in rows.
	tallestPicture = 20
	// largestPixels is the largest image that's decoded, since a small file can hold a huge one.
	largestPixels = 64 << 20
	// largestHeld is the most a runner can send as one image a session holds.
	largestHeld = 64 << 20
	imagePiece  = 1 << 20
	// keptFitted is how many pictures stay ready to draw once they're away from the screen, and
	// keptData how many bytes of images stay loaded.
	keptFitted, keptData = 12, 100 << 20
)

type pictureKind int

const (
	// inSession is an image the session holds, such as one attached or a screenshot a tool took.
	inSession pictureKind = iota
	// onRunner is a file on the runner's computer.
	onRunner
	onWeb
)

type pictureState int

const (
	pictureWaiting pictureState = iota
	pictureLoading
	pictureLoaded
	pictureFailed
)

type picture struct {
	kind pictureKind
	// where is the runner's ID for the image, a path, or an address.
	where string
	alt   string

	// size is in bytes, and width and height in pixels, or 0 while they aren't known.
	size, width, height int

	state   pictureState
	problem string
	data    []byte
	fitted  map[box]*fittedPicture
	fitting bool
	// then is what's waiting for its bytes.
	then []func() tea.Cmd
}

// box is how much of the screen a picture takes, in cells of a size in pixels.
type box struct{ cols, rows, cellWidth, cellHeight int }

// pictureRow is a row of a picture's box.
type pictureRow struct {
	picture *picture
	box     box
	at      int
}

func (p *picture) name() string {
	if p.kind == inSession {
		return "Image"
	}
	name := filepath.Base(strings.TrimRight(strings.SplitN(p.where, "?", 2)[0], "/"))
	if name == "." || name == "/" {
		return "Image"
	}
	return name
}

// describe is what a card says about it.
func (p *picture) describe() string {
	facts := []string{"Image"}
	if p.alt != "" {
		facts[0] += ": " + p.alt
	}
	if p.width > 0 {
		facts = append(facts, fmt.Sprintf("%d × %d", p.width, p.height))
	}
	if p.size > 0 {
		facts = append(facts, fileSize(p.size))
	}
	return strings.Join(facts, ", ")
}

// around is what a session's transcript needs from the app around it.
type around struct {
	env *Env
	// images is how the terminal draws images, zero until it has said.
	images       tea.ImageSupportMsg
	trusted      *trustedImages
	describeLink func(address string) (string, status)
}

// drawsImages is whether the terminal draws real ones. Bubble Tea would draw the rest with blocks,
// which are too coarse to read a screenshot by.
func (a *around) drawsImages() bool {
	return a != nil && a.images.Protocol != tea.ImageProtocolAuto && a.images.Protocol != tea.ImageProtocolHalfBlocks
}

// watch says what the item being drawn depends on besides itself, as text that changes with it.
func (e *elements) watch(stamp func() string) { e.watching = append(e.watching, stamp) }

func stampOf(watching []func() string) string {
	if len(watching) == 0 {
		return ""
	}
	var out strings.Builder
	for _, w := range watching {
		out.WriteString(w())
		out.WriteByte(1)
	}
	return out.String()
}

func (e *elements) pictureNamed(kind pictureKind, where, alt string) *picture {
	key := fmt.Sprint(int(kind), where)
	p := e.pictures[key]
	if p == nil {
		p = &picture{kind: kind, where: where, alt: alt}
		if e.pictures == nil {
			e.pictures = map[string]*picture{}
		}
		e.pictures[key] = p
	}
	return p
}

// pictureOf is the picture for an image block, or nil for one with neither an ID nor its bytes.
func (e *elements) pictureOf(b *contentBlock) *picture {
	about := b.Meta.Trestle
	if about.ImageID != "" {
		p := e.pictureNamed(inSession, about.ImageID, "")
		if p.size == 0 {
			p.size, p.width, p.height = about.Size, about.Width, about.Height
		}
		return p
	}
	key := fmt.Sprintf("held %p", b)
	if p := e.pictures[key]; p != nil {
		return p
	}
	var held struct {
		Data []byte `json:"data"`
	}
	if json.Unmarshal(b.raw, &held) != nil || len(held.Data) == 0 {
		return nil
	}
	p := &picture{kind: inSession, where: key}
	if e.pictures == nil {
		e.pictures = map[string]*picture{}
	}
	e.pictures[key] = p
	p.took(held.Data, nil)
	return p
}

func (p *picture) took(data []byte, err error) {
	if err != nil {
		p.state, p.problem = pictureFailed, errorText(err)
		return
	}
	p.data, p.size, p.state, p.problem = data, len(data), pictureLoaded, ""
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	switch {
	case err != nil:
		p.state, p.problem = pictureFailed, "it can’t be drawn here"
	case config.Width <= 0 || config.Height <= 0 || config.Width > largestPixels/config.Height:
		p.state, p.problem = pictureFailed, "it’s too large to draw"
	default:
		p.width, p.height = config.Width, config.Height
	}
}

// boxFor is how much room a picture takes at a width, never past its own size.
func (a *around) boxFor(p *picture, width int) box {
	cw, ch := max(a.images.CellWidth, 1), max(a.images.CellHeight, 1)
	cols := min(max((p.width+cw/2)/cw, 1), width)
	rows := max((cols*cw*p.height+p.width*ch/2)/(p.width*ch), 1)
	if rows > tallestPicture {
		rows = tallestPicture
		cols = min(max((rows*ch*p.width+p.height*cw/2)/(p.height*cw), 1), width)
	}
	return box{cols, rows, cw, ch}
}

// picture draws an image where the terminal can, and a card for it where it can't or before a person
// has chosen to load it.
func (e *elements) picture(p *picture, width int) []row {
	e.watch(func() string {
		stamp := fmt.Sprint(p.state, p.problem, p.width, p.height, p.size)
		if e.around != nil {
			stamp += fmt.Sprint(e.around.images)
		}
		return stamp
	})
	to := &target{kind: toPicture, where: p.where, picture: p}
	draws := e.around.drawsImages()
	isShown := p.state == pictureLoaded || p.kind == inSession && p.state != pictureFailed
	if draws && isShown && p.width > 0 && p.height > 0 {
		b := e.around.boxFor(p, width)
		out := make([]row, b.rows)
		for i := range out {
			out[i] = decoration(strings.Repeat(" ", b.cols))
			out[i].picture = &pictureRow{p, b, i}
			out[i].targets = []placedTarget{{0, b.cols, to}}
		}
		return out
	}

	text := "▣ " + p.describe()
	card := button(cut(text, width-2))
	out := []row{textRow(card)}
	out[0].targets = []placedTarget{{0, out[0].to, to}}
	if p.kind != inSession {
		where := words(dim, p.where, width-2)
		out = append(out, marked("  ", where)...)
	}
	note := func(text string) { out = append(out, marked("  ", words(dim, text, width-2))...) }
	switch p.state {
	case pictureFailed:
		note(sentence(errors.New(p.problem)))
	case pictureLoading:
		note("Loading…")
	}
	canLoad := p.kind == onRunner || p.kind == onWeb && imageAddress(p.where) != nil
	switch {
	case p.kind == onWeb && !canLoad:
		note("Only HTTPS images can be loaded.")
	case draws && canLoad && p.state == pictureWaiting:
		load := textRow(button("Load image"))
		load.targets = []placedTarget{{0, load.to, &target{kind: toLoad, where: p.where, picture: p}}}
		out = append(out, marked("  ", []row{load})...)
	}
	return out
}

type pictureArrived struct {
	session *session
	picture *picture
	data    []byte
	err     error
}

type pictureFitted struct {
	picture *picture
	box     box
	fitted  *fittedPicture
	err     error
}

// load reads a picture's bytes, wherever they are.
func (s *session) load(p *picture) tea.Cmd {
	if p.state == pictureLoading {
		return nil
	}
	p.state, p.problem = pictureLoading, ""
	c, id, kind, where := s.link.client, s.id, p.kind, p.where
	path := s.resolve(where)
	var env Env
	if s.view.elements.around != nil {
		env = *s.view.elements.around.env
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		var data []byte
		var err error
		switch {
		case kind == onWeb:
			data, err = fetchImage(ctx, env.Web, where)
		case c == nil:
			err = client.ErrClosed
		case kind == onRunner:
			data, err = readRunnerImage(ctx, c, id, path)
		default:
			data, err = readSessionImage(ctx, c, id, where)
		}
		return pictureArrived{s, p, data, err}
	}
}

func readSessionImage(ctx context.Context, c *client.Client, sessionID, imageID string) ([]byte, error) {
	var data []byte
	for {
		var piece struct {
			Data string `json:"data"`
			Size int    `json:"size"`
		}
		if err := c.Call(ctx, "session/image", map[string]any{
			"sessionId": sessionID, "imageId": imageID, "offset": len(data), "limit": imagePiece,
		}, &piece); err != nil {
			return nil, err
		}
		more, err := base64.StdEncoding.DecodeString(piece.Data)
		if err != nil || len(more) == 0 {
			return nil, errors.New("the runner sent only part of the image")
		}
		if data = append(data, more...); len(data) >= piece.Size {
			return data, nil
		}
		if len(data) > largestHeld {
			return nil, errors.New("the image is too large to load")
		}
	}
}

func readRunnerImage(ctx context.Context, c *client.Client, sessionID, path string) ([]byte, error) {
	f, err := c.ReadFile(ctx, sessionID, path)
	if err != nil {
		return nil, err
	}
	if f.Size > largestLoaded {
		return nil, errTooLarge
	}
	var data bytes.Buffer
	if err := f.CopyTo(ctx, &data, func(int64) {}); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func (s *session) pictureArrived(msg pictureArrived) tea.Cmd {
	p := msg.picture
	then := p.then
	p.then = nil
	if errors.Is(msg.err, client.ErrClosed) {
		// It's asked for again once the runner is back.
		p.state = pictureWaiting
	} else {
		p.took(msg.data, msg.err)
	}
	if len(then) == 0 {
		return nil
	}
	if len(p.data) == 0 {
		reason := p.problem
		if reason == "" {
			reason = errorText(msg.err)
		}
		s.say("Couldn’t load the image: "+reason, true)
		return nil
	}
	var cmds []tea.Cmd
	for _, do := range then {
		cmds = append(cmds, do())
	}
	return tea.Batch(cmds...)
}

// withData does something once a picture's bytes are here.
func (s *session) withData(p *picture, do func() tea.Cmd) tea.Cmd {
	if len(p.data) > 0 {
		return do()
	}
	p.then = append(p.then, do)
	return s.load(p)
}

func (s *session) trusts(p *picture) bool {
	trusted := s.view.elements.around.trusted
	switch p.kind {
	case onWeb:
		return trusted.trustsHost(p.where)
	case onRunner:
		_, ok := trusted.Runners[s.link.keyHash]
		return ok && s.link.keyHash != ""
	}
	return true
}

// tendPictures loads and scales the pictures near the screen, one at a time, and lets go of those
// that have been left far behind.
func (s *session) tendPictures() tea.Cmd {
	v := s.view
	if !v.elements.around.drawsImages() || len(v.elements.pictures) == 0 || v.height == 0 {
		return nil
	}
	near := map[*picture]box{}
	var order []*picture
	for _, r := range v.picturesNear() {
		if _, ok := near[r.picture]; !ok {
			order = append(order, r.picture)
		}
		near[r.picture] = r.box
	}
	isLoading, fitted, held := false, 0, 0
	for _, p := range v.elements.pictures {
		isLoading = isLoading || p.state == pictureLoading
		fitted += len(p.fitted)
		held += len(p.data)
	}
	for _, p := range v.elements.pictures {
		if _, ok := near[p]; ok || len(p.then) > 0 {
			continue
		}
		if fitted > keptFitted {
			fitted -= len(p.fitted)
			p.fitted = nil
		}
		// One a person had to choose to load would wait for them again.
		loadsAgain := s.trusts(p) && !strings.HasPrefix(p.where, "held ")
		if held > keptData && loadsAgain && p.state == pictureLoaded {
			held -= len(p.data)
			p.data, p.state = nil, pictureWaiting
		}
	}
	var cmds []tea.Cmd
	for _, p := range order {
		b := near[p]
		switch {
		case p.state == pictureWaiting && !isLoading && s.trusts(p) && (p.kind == onWeb || s.link.client != nil):
			isLoading = true
			cmds = append(cmds, s.load(p))
		case p.state == pictureLoaded && !p.fitting && p.fitted[b] == nil && b.cols > 0:
			p.fitting = true
			cmds = append(cmds, fit(p, b, v.elements.around.images.Protocol))
		}
	}
	return tea.Batch(cmds...)
}

func fit(p *picture, b box, protocol tea.ImageProtocol) tea.Cmd {
	data := p.data
	return func() tea.Msg {
		whole, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return pictureFitted{p, b, nil, err}
		}
		scaled := image.NewRGBA(image.Rect(0, 0, b.cols*b.cellWidth, b.rows*b.cellHeight))
		draw.BiLinear.Scale(scaled, scaled.Rect, whole, whole.Bounds(), draw.Src, nil)
		return pictureFitted{p, b, inStrips(scaled, b, protocol), nil}
	}
}

func (msg pictureFitted) take() {
	p := msg.picture
	p.fitting = false
	if msg.err != nil {
		p.state, p.problem = pictureFailed, "it can’t be drawn here"
		return
	}
	for b := range p.fitted {
		// Another box is from before the terminal was resized, or its text changed size.
		if b != msg.box {
			delete(p.fitted, b)
		}
	}
	if p.fitted == nil {
		p.fitted = map[box]*fittedPicture{}
	}
	p.fitted[msg.box] = msg.fitted
}
