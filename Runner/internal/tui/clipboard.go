package tui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// SystemClipboard copies with this computer's own clipboard, which says when it fails, as copying
// through the terminal can't. It's nil over SSH, where that would be the wrong computer's, and
// where there's no tool for it.
func SystemClipboard() func(ctx context.Context, text string) error {
	if os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" {
		return nil
	}
	name, args := clipboardTool()
	if name == "" {
		return nil
	}
	return func(ctx context.Context, text string) error {
		cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: one of the fixed commands below.
		cmd.Stdin = strings.NewReader(text)
		// pbcopy reads its input as Mac Roman in a shell that sets no language.
		cmd.Env = append(os.Environ(), "LC_CTYPE=UTF-8")
		return cmd.Run()
	}
}

// ScreenMayBeElsewhere is whether the terminal keeps its shells running apart from its screen, so
// the person can be at another computer with nothing here saying so, as SSH does.
func ScreenMayBeElsewhere() bool {
	return os.Getenv("TERM_PROGRAM") == "muxy" || os.Getenv("TMUX") != "" || os.Getenv("ZELLIJ") != "" || os.Getenv("STY") != ""
}

func clipboardTool() (name string, args []string) {
	if runtime.GOOS == "darwin" {
		return "/usr/bin/pbcopy", nil
	}
	var tools [][]string
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		tools = append(tools, []string{"wl-copy", "--type", "text/plain;charset=utf-8"})
	}
	if os.Getenv("DISPLAY") != "" {
		tools = append(tools, []string{"xclip", "-selection", "clipboard"}, []string{"xsel", "--clipboard", "--input"})
	}
	for _, tool := range tools {
		if path, err := exec.LookPath(tool[0]); err == nil {
			return path, tool[1:]
		}
	}
	return "", nil
}

// copyWithin is how long the system's clipboard gets before the terminal is asked instead.
const copyWithin = 3 * time.Second

type copied struct {
	text string
	err  error
}

var errNoClipboard = errors.New("no system clipboard")

func (a *app) copy(text string) tea.Cmd {
	if text == "" {
		return nil
	}
	return func() tea.Msg {
		if a.env.Copy == nil {
			return copied{text, errNoClipboard}
		}
		ctx, cancel := context.WithTimeout(a.ctx, copyWithin)
		defer cancel()
		return copied{text, a.env.Copy(ctx, text)}
	}
}

func (a *app) wasCopied(msg copied) tea.Cmd {
	// A terminal can refuse without saying so, so what's sent through it isn't called copied.
	switch {
	case msg.err != nil:
		a.flash("Sent to the terminal’s clipboard.")
	case a.env.CopyBoth:
		a.flash("Copied here, and sent to the terminal’s clipboard.")
	default:
		a.flash("Copied.")
		return nil
	}
	return tea.SetClipboard(msg.text)
}
