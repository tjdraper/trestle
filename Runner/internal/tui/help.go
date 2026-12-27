package tui

import "strings"

type helpGroup struct {
	name string
	keys [][2]string
}

var helpGroups = []helpGroup{
	{"Everywhere", [][2]string{
		{"Ctrl+O", "go to the dashboard, and back"},
		{"Ctrl+PgUp, Ctrl+PgDn", "the previous or next open session"},
		{"Alt+1 to Alt+9", "an open session by its number, or Alt+0 for the dashboard"},
		{"Ctrl+L", "lock Trestle here, as it does after 15 minutes without a key pressed"},
		{"Ctrl+C", "copy what’s selected, close a picker, or clear the prompt"},
		{"Ctrl+Q", "quit, which leaves sessions running"},
	}},
	{"In a session", [][2]string{
		{"Enter", "send"},
		{"Ctrl+J, Shift+Enter, or Alt+Enter", "a new line"},
		{"@", "mention one of the session’s files, chosen from a list"},
		{"Tab, in an empty prompt", "use the prompt the agent suggests, to edit or send"},
		{"Ctrl+Y", "copy the whole prompt, or bring back the one you cleared"},
		{"Tab", "move between the prompt, a request, and the transcript"},
		{"Shift+Tab", "change the mode"},
		{"Ctrl+S", "change the model and other options"},
		{"Esc twice, or click Stop", "stop the agent"},
		{"PgUp, PgDn, or the wheel", "scroll"},
		{"Ctrl+F", "attach a file by its path"},
		{"Paste, or drop files", "attach files, or an image from the clipboard. Paste as you do text: Cmd+V, Ctrl+Shift+V, or Super+V"},
		{"↑, from the prompt’s top", "choose an attachment, and Backspace removes it"},
		{"Ctrl+R", "start another session like this one"},
		{"Ctrl+N, Ctrl+P", "the next or previous open session"},
		{"Ctrl+T", "take over a session from a terminal"},
		{"Ctrl+X", "close the session here, which leaves it running"},
	}},
	{"In the transcript", [][2]string{
		{"↑ ↓", "move between messages and tool calls"},
		{"Enter", "show a tool call’s output and diff, or hide it, and open what a message names"},
		{"o", "list the files, links, images, and sessions something names, to open, save, or copy"},
		{"Click", "open an image, a file, a link, or another session"},
		{"y", "copy"},
		{"g, G", "the start or the end"},
	}},
	{"In the list of sessions", [][2]string{
		{"↑ ↓, or j and k", "move"},
		{"Enter", "open the session"},
		{"n", "start a session"},
		{"/", "search titles and messages"},
		{"Tab, or 1 to 5", "all sessions, or those that need you, are working, pinned, or archived"},
		{"f", "show only one runner, or one project’s folder"},
		{"t", "show only some days: today, yesterday, the last 7 days, or the days you type"},
		{"Esc", "clear the search, or the last filter"},
		{"w", "see what’s wrong with a runner or a harness, and what to do about it"},
		{"p, u, a", "pin, mark read or unread, or archive, and back"},
		{"r, d", "rename, or delete"},
		{"i", "see where images load from without asking, and take any out"},
		{"c", "pair with another computer’s runner"},
		{"s", "settings: each runner’s agents, logins, devices, and network"},
		{"q", "quit, as Ctrl+Q does anywhere"},
	}},
	{"In the settings", [][2]string{
		{"Tab, or ← and →", "the next or previous runner"},
		{"↑ ↓, or j and k", "move"},
		{"Enter", "change what’s chosen, or do what its button says"},
		{"Esc", "back to the sessions"},
		{"Pairing a device", "needs you there each time: Touch ID or your password in a dialog on a Mac’s own screen, or your account password on Linux"},
	}},
	{"Alerts", [][2]string{
		{"When", "a session needs you, finishes, or fails while you’re looking at something else. Choose which in the settings"},
		{"How", "through the terminal, as a notification where it has them, and its bell otherwise"},
		{"With the app open", "only one of them alerts: the one you used last"},
		{"In iTerm", "allow them in Settings, Profiles, Terminal: “Send Notification Center alerts”"},
		{"In tmux", "a notification needs its allow-passthrough option. The bell always gets through"},
		{"While locked", "there are none, since Trestle isn’t connected then"},
	}},
	{"Quitting", [][2]string{
		{"Open tabs", "come back next time, with what you’d written and not sent, except attachments. They’re kept in a file only you can read"},
	}},
	{"Selecting and copying", [][2]string{
		{"Drag", "select and copy, scrolling past an edge"},
		{"Double-click, triple-click", "a word, or a whole line"},
		{"Shift+drag", "the terminal’s own selection, in foot and most others"},
		{"Option+drag, Fn+drag", "the same in iTerm, and in the Mac’s Terminal"},
		{"Over SSH, or in Muxy or tmux", "copying goes through the terminal, which can refuse without saying so. In iTerm, allow it in Settings, General, Selection: “Applications in terminal may access clipboard”"},
	}},
}

// keysWidth is the column of keys in the help.
const keysWidth = 36

func helpText(width int) []row {
	var out []row
	for i, g := range helpGroups {
		if i > 0 {
			out = append(out, row{})
		}
		out = append(out, textRow(bold.Render(g.name)))
		for _, k := range g.keys {
			if width < 2*keysWidth {
				out = append(out, prefixed(words(plain, k[0], width-2), "  ", "  ")...)
				out = append(out, prefixed(words(dim, k[1], width-4), "    ", "    ")...)
				continue
			}
			out = append(out, prefixed(words(dim, k[1], width-keysWidth-2), "  "+padded(k[0], keysWidth), strings.Repeat(" ", keysWidth+2))...)
		}
	}
	return out
}

// drawHints shows each key more strongly than what it does.
func drawHints(hints string) string {
	var out []string
	for _, h := range strings.Split(hints, " · ") {
		key, does, _ := strings.Cut(h, " ")
		out = append(out, key+dim.Render(" "+does))
	}
	return strings.Join(out, dim.Render("  "))
}
