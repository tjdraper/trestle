// Package tui is Trestle's terminal interface: the dashboard and the chat view, for every runner this
// computer reaches (§13 of the plan). It's the app with a different interface, so it uses the app's
// pairings, once a person proves they're there. It reaches them through the protocol, as any other client does.
package tui

import (
	"context"
	"fmt"
	"io"
	"net/http"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tjdraper/trestle/Runner/internal/appkeys"
	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
)

// Env is where the TUI runs. Standard input and output have to be an interactive terminal, which is
// what lets it answer permission requests (Protocol/spec.md §5).
type Env struct {
	Stdin      io.Reader
	Stdout     io.Writer
	SocketPath string
	Version    string
	Platform   string
	// Keys are the app's pairings on this computer.
	Keys appkeys.Keys
	// Copy puts text on this computer's clipboard. Without it, copying goes through the terminal.
	Copy func(ctx context.Context, text string) error
	// CopyBoth is for a terminal whose screen may be on another computer, where copying has to go
	// through the terminal too.
	CopyBoth bool
	// ReadClipboard looks in this computer's clipboard for files or an image. It's nil over SSH.
	ReadClipboard func(ctx context.Context) (Clipping, error)
	// Open opens a file or an address in the app this computer has for it, and Reveal shows a file in
	// its folder. They're nil where that would show on another screen, or none.
	Open   func(ctx context.Context, what string) error
	Reveal func(ctx context.Context, path string) error
	// Files is a folder for files read to be opened, and TrustedImages a file for where images load
	// from without asking.
	Files, TrustedImages string
	// Tabs is a file for the open tabs, to open them again next time.
	Tabs string
	// InMultiplexer is inside tmux or screen, which can drop a notification without saying so.
	InMultiplexer bool
	// Web is how images on the web are fetched.
	Web http.RoundTripper
	// Build is the app's build, or empty for one that isn't a release.
	Build string
	// DeviceName names this computer's runner until it answers.
	DeviceName string
}

// Run shows the TUI until the person quits it.
func Run(ctx context.Context, env Env) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if env.Web == nil {
		env.Web = webTransport()
	}
	clearOldFiles(env.Files)
	a := newApp(ctx, env)
	defer a.tabs.close()
	_, err := tea.NewProgram(a, tea.WithContext(ctx), tea.WithInput(env.Stdin), tea.WithOutput(env.Stdout)).Run()
	a.closePairingWindow()
	a.keepTabs()
	_, _ = io.WriteString(env.Stdout, ansi.SetPointerShape("default"))
	if err != nil && ctx.Err() == nil {
		return fmt.Errorf("the terminal interface stopped: %w", err)
	}
	return nil
}

func (env Env) hello() client.Hello {
	var app *client.AppBuild
	if env.Build != "" {
		app = &client.AppBuild{Version: env.Version, Build: env.Build}
	}
	return client.Hello{
		App:  app,
		Name: "trestle TUI", Version: env.Version, Platform: env.Platform, Interactive: true, Features: []string{"pieces"},
	}
}

// links are the runners the app has: this computer's own, then those it paired with.
func (env Env) links(paired []pairedrunners.Runner, send chan<- tea.Msg) []*runnerLink {
	links := []*runnerLink{{
		name: env.DeviceName, isLocal: true, send: send, sessions: map[string]summary{},
		dial: func(ctx context.Context) (*client.Client, error) {
			return client.Dial(ctx, env.SocketPath, env.hello())
		},
	}}
	for _, r := range paired {
		links = append(links, env.link(r, send))
	}
	return links
}

func (env Env) link(r pairedrunners.Runner, send chan<- tea.Msg) *runnerLink {
	return &runnerLink{
		name: clean(r.Name).line(), keyHash: r.KeyHash, paired: r, send: send, sessions: map[string]summary{},
		dial: func(ctx context.Context) (*client.Client, error) {
			return pairedrunners.Connect(ctx, r, env.Keys.Signer(r), env.hello())
		},
	}
}
