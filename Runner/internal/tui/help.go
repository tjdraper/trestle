package tui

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
		{"Ctrl+C", "clear the prompt, or quit"},
	}},
	{"In a session", [][2]string{
		{"Enter", "send"},
		{"Ctrl+J, Shift+Enter, or Alt+Enter", "a new line"},
		{"Tab", "move between the prompt, a request, and the transcript"},
		{"Shift+Tab", "change the mode"},
		{"Ctrl+S", "change the model and other options"},
		{"Ctrl+F", "attach a file, or drop one on the terminal"},
		{"Esc twice", "stop the agent"},
		{"PgUp, PgDn, or the wheel", "scroll"},
		{"Ctrl+N, Ctrl+P", "the next or previous open session"},
		{"Ctrl+T", "take over a session from a terminal"},
		{"Ctrl+X", "close the session here, which leaves it running"},
	}},
	{"In the transcript", [][2]string{
		{"↑ ↓", "move between messages and tool calls"},
		{"Enter", "show a tool call’s output and diff, or hide it"},
		{"y", "copy"},
		{"g, G", "the start or the end"},
	}},
	{"Selecting text", [][2]string{
		{"Shift+drag", "in most terminals, or Fn+drag in the Mac’s Terminal"},
	}},
}

func helpText() []string {
	var out []string
	for _, g := range helpGroups {
		out = append(out, " "+bold.Render(g.name))
		for _, k := range g.keys {
			out = append(out, "   "+padded(k[0], 36)+faint.Render(k[1]))
		}
		out = append(out, "")
	}
	return out[:len(out)-1]
}
