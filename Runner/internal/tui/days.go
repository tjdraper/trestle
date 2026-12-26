package tui

import (
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

type dayKind int

const (
	anyDay dayKind = iota
	today
	yesterday
	lastWeek
	lastMonth
	// chosenDays go from the start of one day to the end of another.
	chosenDays
)

// dayRange is the days a session was last active in, for the list to show only those.
type dayRange struct {
	kind          dayKind
	from, through time.Time
}

func (r dayRange) title(now time.Time) string {
	switch r.kind {
	case anyDay:
		return "Any day"
	case today:
		return "Today"
	case yesterday:
		return "Yesterday"
	case lastWeek:
		return "Last 7 days"
	case lastMonth:
		return "Last 30 days"
	}
	named := func(t time.Time) string {
		if r.from.Year() == now.Year() && r.through.Year() == now.Year() {
			return t.Format("January 2")
		}
		return t.Format("January 2, 2006")
	}
	if r.from.Equal(r.through) {
		return named(r.from)
	}
	return named(r.from) + " – " + named(r.through)
}

// interval is the times in the range: from since, and before until.
func (r dayRange) interval(now time.Time) (since, until time.Time) {
	// Days are counted by date, since one isn't always 24 hours long.
	day := func(t time.Time, by int) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day()+by, 0, 0, 0, 0, now.Location())
	}
	switch r.kind {
	case today:
		return day(now, 0), day(now, 1)
	case yesterday:
		return day(now, -1), day(now, 0)
	case lastWeek:
		return day(now, -6), day(now, 1)
	case lastMonth:
		return day(now, -29), day(now, 1)
	}
	return day(r.from, 0), day(r.through, 1)
}

func (r dayRange) includes(t, now time.Time) bool {
	if r.kind == anyDay {
		return true
	}
	since, until := r.interval(now)
	return !t.Before(since) && t.Before(until)
}

// readDays reads a day, or two days with a dash or “to” between them.
func readDays(text string, now time.Time) (dayRange, bool) {
	text = strings.ToLower(strings.Join(strings.Fields(text), " "))
	first, last := text, text
	for _, between := range []string{"–", " - ", " to "} {
		if a, b, ok := strings.Cut(text, between); ok {
			first, last = strings.TrimSpace(a), strings.TrimSpace(b)
			break
		}
	}
	from, ok := readDay(first, now)
	through, alsoOK := readDay(last, now)
	if !ok || !alsoOK {
		return dayRange{}, false
	}
	if through.Before(from) {
		from, through = through, from
	}
	return dayRange{chosenDays, from, through}, true
}

func readDay(text string, now time.Time) (time.Time, bool) {
	date := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, now.Location())
	}
	switch text {
	case "today":
		return date(now), true
	case "yesterday":
		return date(now.AddDate(0, 0, -1)), true
	}
	for _, layout := range []string{"2006-1-2", "Jan 2, 2006", "January 2, 2006", "Jan 2 2006", "January 2 2006", "2 Jan 2006", "2 January 2006"} {
		if t, err := time.ParseInLocation(layout, text, now.Location()); err == nil {
			return t, true
		}
	}
	for _, layout := range []string{"Jan 2", "January 2", "2 Jan", "2 January"} {
		// A date still to come is last year's, since every session is in the past.
		for _, year := range []int{now.Year(), now.Year() - 1} {
			t, err := time.ParseInLocation("2006 "+layout, strconv.Itoa(year)+" "+text, now.Location())
			if err == nil && !t.After(now) {
				return t, true
			}
		}
	}
	return time.Time{}, false
}

func (d *dashboard) showDays(r dayRange) tea.Cmd {
	d.days = r
	d.toFirst()
	return d.askAgain()
}

func (d *dashboard) pickDays() {
	now := time.Now()
	row := func(r dayRange) pickerRow {
		return pickerRow{title: r.title(now), marked: d.days == r, pick: func() tea.Cmd { return d.showDays(r) }}
	}
	var rows []pickerRow
	for kind := anyDay; kind < chosenDays; kind++ {
		rows = append(rows, row(dayRange{kind: kind}))
	}
	if d.days.kind == chosenDays {
		rows = append(rows, row(d.days))
	}
	p := newPicker("Show", "or type a day, or two, such as Dec 1 to Dec 20", rows)
	p.typed = func(text string) tea.Cmd {
		p.extra = nil
		if r, ok := readDays(text, now); ok && r != d.days {
			p.extra = []pickerRow{row(r)}
		}
		return nil
	}
	d.panel = p
}
