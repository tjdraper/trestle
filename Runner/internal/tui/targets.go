package tui

import (
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type targetKind int

const (
	toWeb targetKind = iota
	toFile
	toSession
	toPicture
	// toLoad is the button that loads a picture.
	toLoad
)

// target is something in a transcript that can be chosen, with the keyboard or a click.
type target struct {
	kind targetKind
	// where is a web address, a path on the runner's computer, or a session's link.
	where   string
	picture *picture
	// isWhole is whether the text it's under is its whole address, so nothing is hidden behind it.
	isWhole bool
}

// placedTarget is a target under some of a row's columns.
type placedTarget struct {
	from, to int
	target   *target
}

// targetOf is what a Markdown link leads to, or nil for an address of any other kind.
func targetOf(destination []byte) *target {
	where := string(clean(string(destination)))
	if isSessionLink(where) {
		return &target{kind: toSession, where: where}
	}
	if web := webLink(destination); web != "" {
		return &target{kind: toWeb, where: web}
	}
	if path := pathInAddress(where); path != "" {
		return &target{kind: toFile, where: path}
	}
	return nil
}

var (
	scheme      = regexp.MustCompile(`^(?i:[a-z][a-z0-9+.-]*:|//)`)
	lineSuffix  = regexp.MustCompile(`:\d+(:\d+)?$`)
	pathPart    = regexp.MustCompile(`^[\w.@+~%,=-]+$`)
	anExtension = regexp.MustCompile(`\.([A-Za-z][A-Za-z0-9]{0,7})$`)
)

// pathInAddress is the file on the runner's computer that a link or an image names: a file: address,
// or one with no scheme.
func pathInAddress(address string) string {
	u, err := url.Parse(address)
	switch {
	case err != nil:
		return ""
	case strings.EqualFold(u.Scheme, "file"):
		if u.Host != "" && u.Host != "localhost" {
			return ""
		}
	case scheme.MatchString(address):
		return ""
	}
	return lineSuffix.ReplaceAllString(string(clean(u.Path)), "")
}

// fileExtensions are those that are rarely anything else, so a name with no folder in front, such as
// console.log, stays code.
var fileExtensions = extensions(`md markdown txt pdf png jpg jpeg gif webp svg heic json csv tsv html htm xml zip
	tar gz tgz dmg pkg mov mp4 m4a mp3 wav xlsx docx pptx key pages numbers yml yaml toml swift go ts tsx js mjs py rb
	rs sh c h cpp hpp java kt sql patch diff`)

// targetInCode is the file or the session that inline code is nothing but the name of.
func targetInCode(code string) *target {
	code = strings.TrimSpace(code)
	if isSessionLink(code) {
		if _, ok := readSessionLink(code); ok {
			return &target{kind: toSession, where: code}
		}
		return nil
	}
	if strings.HasPrefix(code, "file:") {
		if path := pathInAddress(code); path != "" {
			return &target{kind: toFile, where: path}
		}
		return nil
	}
	path := lineSuffix.ReplaceAllString(code, "")
	names := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if slices.ContainsFunc(names, func(name string) bool { return !pathPart.MatchString(name) }) {
		return nil
	}
	found := &target{kind: toFile, where: path}
	if filepath.IsAbs(path) {
		return found
	}
	if path[0] == '~' || path[0] == '-' || !anExtension.MatchString(path) {
		return nil
	}
	if len(names) == 1 && !fileExtensions[strings.ToLower(filepath.Ext(path))] {
		return nil
	}
	return found
}

// inText finds sessions' links, and absolute paths of at least two names, in running text. A path
// inside an address, or after a word, isn't one.
var inText = regexp.MustCompile(`((?i:trestle)://session/[A-Za-z0-9_-]{43}/[^\s<>()\[\]"'` + "`" + `]+)|(?:^|[^\w/.:~-])(/(?:[\w.@+~%,=-]+/)+[\w@+~%,=-][\w.@+~%,=-]*)`)

// withTargets marks what running text names. Text is often in several spans, split where Markdown
// could have had a mark, so it's searched as one.
func (m *markdown) withTargets(spans []span) []span {
	var whole strings.Builder
	for _, s := range spans {
		if s.to == nil {
			whole.WriteString(s.text)
		} else {
			// Something already leads somewhere, so nothing goes on across it.
			whole.WriteString(strings.Repeat("\x00", len(s.text)))
		}
	}
	type found struct {
		from, to int
		target   *target
	}
	var all []found
	text := whole.String()
	for _, at := range inText.FindAllStringSubmatchIndex(text, -1) {
		if at[2] >= 0 {
			address := strings.TrimRight(text[at[2]:at[3]], ".,;:!?")
			if _, ok := readSessionLink(address); ok {
				all = append(all, found{at[2], at[2] + len(address), &target{kind: toSession, where: address}})
			}
			continue
		}
		path := strings.TrimRight(text[at[4]:at[5]], ".,")
		all = append(all, found{at[4], at[4] + len(path), &target{kind: toFile, where: path}})
	}
	if len(all) == 0 {
		return spans
	}
	var out []span
	start := 0
	for _, s := range spans {
		end := start + len(s.text)
		at := start
		for _, f := range all {
			from, to := max(f.from, at), min(f.to, end)
			if from >= to {
				continue
			}
			if from > at {
				out = append(out, span{s.text[at-start : from-start], s.style, s.to})
			}
			switch {
			case f.target.kind != toSession:
				out = append(out, span{s.text[from-start : to-start], s.style.Underline(true), f.target})
			case from == f.from:
				out = append(out, m.card(f.target, "")...)
			}
			at = to
		}
		if at < end || s.text == "" {
			out = append(out, span{s.text[at-start:], s.style, s.to})
		}
		start = end
	}
	return out
}

// card is a link to another session, with the session's title and status.
func (m *markdown) card(to *target, label string) []span {
	title, st := "", status{}
	if m.from != nil && m.from.around != nil {
		describe := m.from.around.describeLink
		title, st = describe(to.where)
		m.from.watch(func() string {
			title, st := describe(to.where)
			return title + "\x00" + st.name + st.mark
		})
	}
	if title == "" {
		if title = label; title == "" || isSessionLink(title) {
			title = "Trestle session"
		}
	}
	// Spaces that don't break keep it on one row, wherever it fits on one.
	whole := func(text string) string { return strings.ReplaceAll(text, " ", "\u00a0") }
	edge, inside := textIn(fillButton), plain.Background(fillButton.color())
	out := []span{{edgeStart, edge, to}, {whole(cut(title, 60)), inside, to}}
	if st.name != "" {
		out = append(out, span{whole("  " + st.mark + " " + st.name), st.style.Background(fillButton.color()), to})
	}
	return append(out, span{edgeEnd, edge, to})
}

// targetsIn are what an item names, in order and each once.
func (v *transcriptView) targetsIn(it *item) []*target {
	var out []*target
	add := func(t *target) {
		if t.kind == toLoad {
			return
		}
		if !slices.ContainsFunc(out, func(o *target) bool { return o.kind == t.kind && o.where == t.where && o.picture == t.picture }) {
			out = append(out, t)
		}
	}
	for _, c := range it.tool.content {
		if c.Type == "diff" && c.Path != "" {
			add(&target{kind: toFile, where: c.Path.line()})
		}
		if c.Content != nil && c.Content.Type == "image" {
			if p := v.elements.pictureOf(c.Content); p != nil {
				add(&target{kind: toPicture, where: p.where, picture: p})
			}
		}
	}
	for _, l := range it.tool.locations {
		add(&target{kind: toFile, where: l.Path.line()})
	}
	for _, r := range v.drawn[it].rows {
		for _, t := range r.targets {
			add(t.target)
		}
	}
	return out
}

func (r row) targetAt(col int) *target {
	for _, t := range r.targets {
		if col >= t.from && col < t.to {
			return t.target
		}
	}
	return nil
}
