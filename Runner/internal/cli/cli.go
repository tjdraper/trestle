// Package cli is the trestle command's command-line interface. It reaches the runner on its own
// computer through the protocol, as any other client does (§13 of the plan).
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
	"github.com/tjdraper/trestle/Runner/internal/imports"
	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
)

// Env is where a command runs.
type Env struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// Terminal is whether standard input and output are an interactive terminal, where a person
	// can answer.
	Terminal   bool
	SocketPath string
	Version    string
	// Platform names the computer's system to other devices, such as macOS.
	Platform string
	// DataDir holds the runners this CLI paired with.
	DataDir string
	// DeviceKeys keeps the keys this CLI signs in to paired runners with.
	DeviceKeys devicekeys.Keys
	// DeviceName names this computer to the runners it pairs with.
	DeviceName string
	// HideInput stops the terminal showing what's typed, until the returned function restores it.
	HideInput func() (func(), error)
	// Getenv reads the environment, where a session's runner names its line and session.
	Getenv func(string) string
	// Executable is the running trestle's real path, which trestle update replaces.
	Executable string
	// UpdatesFeed and UpdatesKey are the release's feed and the update key's public half, or
	// empty in a build that never updates itself.
	UpdatesFeed string
	UpdatesKey  string
	// HTTP fetches the feed and the update, or is nil for the default client.
	HTTP *http.Client
	// RunHarness runs a harness's own command for an import, or is nil to run the installed one.
	RunHarness imports.Run
	// HarnessRetry is how long an import waits before asking a harness again, or zero for the usual.
	HarnessRetry time.Duration
	// LoginProgram is the binary systemd starts the runner from, or empty.
	LoginProgram func(context.Context) string
}

// The exit codes a script can act on, which the usage lists.
const (
	exitFailed      = 1
	exitUsage       = 2
	exitNoRunner    = 3
	exitNeedsPerson = 4
	exitLogin       = 5
	exitInterrupted = 130
)

// The protocol's error codes the CLI acts on (Protocol/spec.md §14).
const (
	codeSignInFailed    = 1002
	codeRateLimited     = 1003
	codeNeedsPerson     = 1004
	codePairingRefused  = 1005
	codeNotFound        = 1010
	codeAlreadyAnswered = 1013
	codeLoginRequired   = 1023
	codeLoginFailed     = 1024
	codeUnreachable     = 1050
)

type command struct {
	name    string
	usage   string
	summary string
	run     func(*invocation, []string) error
	// choices are the words its first argument can be, for shell completions.
	choices []string
	// help says what its flags do, after the usage line --help prints.
	help string
}

func commandList() []command {
	return []command{
		{name: "status", usage: "[--json]", summary: "Show the runner and its lines", run: runStatus},
		{name: "projects", usage: "[--json] [favorite | unfavorite <folder>]", summary: "List the runner's projects, or add one to its favorites or take it out", run: runProjects, choices: []string{"favorite", "unfavorite"}},
		{name: "sessions", usage: "[--state <state>] [--line <line>] [--archived] [--json]", summary: "List sessions, or with --archived the archived ones, and how to continue each in a terminal", run: runSessions, help: "  --state <state>  only sessions in this state: running, idle, waitingOnPerson, heldByTerminal, or closed\n  --line <line>    only this line's sessions, such as claude\n  --archived       the archived sessions instead of the rest"},
		{name: "search", usage: "[--all | --project <folder>] [--folder <name>] [--line <line>] [--state <state>] [--since <day>] [--until <day>] [--json] <words>...", summary: "Find sessions by what was said in them, on this runner or, with --all, every runner", run: runSearch, help: "  --all               every runner this computer reaches, not just this one\n  --project <folder>  only sessions in this project\n  --folder <name>     only sessions in this session folder\n  --line <line>       only this line's sessions, such as claude\n  --state <state>     only sessions in this state, as trestle sessions takes\n  --since <day>       from this day on, such as 2026-12-11\n  --until <day>       up to and including this day"},
		{name: "show", usage: "[--json] <session>", summary: "Print a session, without starting its harness", run: runShow},
		{name: "new", usage: "[--line <line>] [--cwd <folder>] [--model <model>] [--effort <level>] [--mode <mode>] [--attach <file>]... [--follow] [--json] [<prompt>...]", summary: "Start a session, and send it a prompt", run: runNew, help: "  --cwd <folder>     the folder it runs in, on the runner's computer (default: this one)\n  --line <line>      the harness it runs in (default: claude)\n  --model <model>    its model, such as opus or haiku\n  --effort <level>   its effort, such as low, medium, or high\n  --mode <mode>      its mode, such as default or plan; one with less oversight needs a person\n  --attach <file>    attach a file to the prompt; repeat for more\n  --follow           show the session until its turn ends\ntrestle self prints the model, effort, and mode of the session it runs in."},
		{name: "send", usage: "[--attach <file>]... [--follow] [--json] <session> [<prompt>...]", summary: "Send a prompt, from the arguments or standard input", run: runSend, help: "  --attach <file>  attach a file to the prompt; repeat for more\n  --follow         show the session until its turn ends\nA prompt sent during a turn waits until that turn ends."},
		{name: "follow", usage: "[--live] [--json] <session>", summary: "Show a session, and follow it until its turn ends", run: runFollow, help: "  --live  keep following after the turn ends, until interrupted"},
		{name: "answer", usage: "<session>", summary: "Answer what a session is waiting on, at a terminal", run: runAnswer},
		{name: "mode", usage: "[--json] <session> [<mode>]", summary: "List a session's modes, or switch to one", run: runMode},
		{name: "mark", usage: "[--json] <session> read|unread|pinned|unpinned|archived|unarchived", summary: "Mark a session read or unread, pin it, or archive it", run: runMark},
		{name: "cancel", usage: "[--json] <session>", summary: "Cancel a session's turn", run: runCancel},
		{name: "delete", usage: "[--yes] [--json] <session>", summary: "Delete a session in its harness", run: runDelete, help: "  --yes  delete without asking first"},
		{name: "import", usage: "[--from <computer>]... [--map <from>=<to>]... [--again] [--json] amp|openclaw", summary: "Import another harness's sessions into this computer's runner, to read and search", run: runImport, choices: []string{"amp", "openclaw"}, help: "  --from <computer>  only the Amp threads that ran on this computer, such as Ivy, or unknown for those that\n                     don't say; repeat for more\n  --map <from>=<to>  a folder on another computer, and where it is on this one; repeat for more\n  --again            read every session again, not just those that are new or changed\nSessions you deleted in Trestle stay deleted."},
		{name: "login", usage: "[<line>]", summary: "Log a line in to its harness", run: runLogin},
		{name: "pair", usage: "[--for-runner | --as-runner] [--json] [<code>]", summary: "Pair with a runner by its code, or open a pairing window here", run: runPair, help: "  --for-runner  open a pairing window for another runner rather than an app or CLI\n  --as-runner   pair this computer's runner, rather than this CLI, with the code's runner"},
		{name: "runners", usage: "[--json] [forget <runner> | allow | disallow]", summary: "List the runners this computer paired with, forget one, or let runners drive this one", run: runRunners, choices: []string{"forget", "allow", "disallow"}},
		{name: "devices", usage: "[--yes] [--json] [revoke <device>]", summary: "List the devices paired with the runner, or revoke one", run: runDevices, choices: []string{"revoke"}, help: "  --yes  revoke without asking first"},
		{name: "listen", usage: "[--port <port>] [--json] [<address>... | all | none]", summary: "Show or set the addresses the runner serves paired devices on", run: runListen, help: "  --port <port>  the port to serve on\nGive addresses to listen on, all for every address, or none for the Unix socket alone."},
		{name: "self", usage: "[--json]", summary: "Name the session this runs in and its runner, so another runner's session can report back", run: runSelf},
		{name: "update", usage: "[--check] [--json]", summary: "Update trestle and its lines to the newest release, on Linux, and restart the runner", run: runUpdate, help: "  --check  only say whether there's a newer release\nThe runner restarts once the turns under way end, for up to 10 minutes."},
		{name: "licenses", summary: "Print the licenses of the software trestle includes", run: runLicenses},
		{name: "completion", usage: "bash|zsh|fish", summary: "Print a shell completion script", run: runCompletion, choices: []string{"bash", "zsh", "fish"}},
	}
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, "usage: trestle [--runner <name>] <command> [<arguments>]\n\n")
	for _, cmd := range commandList() {
		_, _ = fmt.Fprintf(w, "  %-11s %s\n", cmd.name, cmd.summary)
	}
	_, _ = fmt.Fprint(w, `  runner      Run the runner, or install or uninstall it at login

--runner acts on a runner this computer paired with, instead of this computer's own.
A session is its full ID, such as claude:4f9d2c1e-…, or the start of its harness's ID.
Put -- before a prompt that starts with a dash.

Exit codes: 0 done, 1 failed, 2 wrong usage, 3 the runner isn't running,
4 it needs a person at a terminal, 5 a line needs logging in, 130 interrupted.
`)
}

// Run runs one CLI command and returns its exit code.
func Run(ctx context.Context, args []string, env Env) int {
	runner := ""
	switch {
	case len(args) > 0 && strings.HasPrefix(args[0], "--runner="):
		runner, args = strings.TrimPrefix(args[0], "--runner="), args[1:]
	case len(args) > 1 && args[0] == "--runner":
		runner, args = args[1], args[2:]
	case len(args) == 1 && args[0] == "--runner":
		_, _ = fmt.Fprint(env.Stderr, "trestle: --runner needs a runner's name.\n\n")
		printUsage(env.Stderr)
		return exitUsage
	}
	if len(args) == 0 || slices.Contains([]string{"help", "-h", "--help"}, args[0]) {
		printUsage(env.Stdout)
		return 0
	}
	for _, cmd := range commandList() {
		if cmd.name == args[0] {
			inv := &invocation{ctx: ctx, env: env, cmd: cmd, runner: runner}
			return inv.exit(cmd.run(inv, args[1:]))
		}
	}
	_, _ = fmt.Fprintf(env.Stderr, "trestle: there's no command %q.\n\n", args[0])
	printUsage(env.Stderr)
	return exitUsage
}

// invocation is one command being run.
type invocation struct {
	ctx  context.Context
	env  Env
	cmd  command
	json bool
	// runner names a paired runner to act on, or is "" for this computer's own.
	runner string

	// input carries standard input's lines, once something has read one.
	input chan string
}

// failure is an error whose message is a sentence for a person.
type failure string

func (f failure) Error() string { return string(f) }

// usageError is a command used wrongly.
type usageError string

func (e usageError) Error() string { return string(e) }

var (
	errHelp     = errors.New("help")
	errNoRunner = failure("The runner isn't running. Open Trestle, or run trestle runner install.")
)

// flags makes a command's flags, with --json when it prints something a script reads.
func (inv *invocation) flags(withJSON bool) *flag.FlagSet {
	fs := flag.NewFlagSet("trestle "+inv.cmd.name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if withJSON {
		fs.BoolVar(&inv.json, "json", false, "")
	}
	return fs
}

// parse parses a command's flags, which can come before, between, or after its arguments, and
// checks it has from least to most arguments, or any number past least when most is -1.
func (inv *invocation) parse(fs *flag.FlagSet, args []string, least, most int) ([]string, error) {
	var after []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, after = args[:i], args[i+1:]
	}
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, errHelp
			}
			return nil, usageError(err.Error())
		}
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
	positional = append(positional, after...)
	if len(positional) < least || most >= 0 && len(positional) > most {
		return nil, usageError("wrong number of arguments")
	}
	return positional, nil
}

// canAsk is whether a person can answer here: at a terminal, with output meant for a person.
func (inv *invocation) canAsk() bool {
	return inv.env.Terminal && !inv.json
}

func (inv *invocation) hello() client.Hello {
	return client.Hello{Name: "trestle CLI", Version: inv.env.Version, Platform: inv.env.Platform, Interactive: inv.canAsk()}
}

// connect reaches the runner the command acts on: this computer's, through its Unix socket, or a
// paired one named by --runner.
func (inv *invocation) connect() (*client.Client, error) {
	if inv.runner != "" {
		return inv.connectToRunner(inv.runner)
	}
	return inv.connectLocal()
}

// connectLocal reaches this computer's runner, through its Unix socket.
func (inv *invocation) connectLocal() (*client.Client, error) {
	c, err := client.Dial(inv.ctx, inv.env.SocketPath, inv.hello())
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
		return nil, errNoRunner
	}
	return c, err
}

func (inv *invocation) printJSON(v any) error {
	return json.NewEncoder(inv.env.Stdout).Encode(v)
}

func (inv *invocation) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(inv.env.Stdout, format, args...)
}

// exit reports what err says went wrong, and returns the exit code for it.
func (inv *invocation) exit(err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, errHelp) {
		_, _ = fmt.Fprintf(inv.env.Stdout, "usage: trestle %s %s\n", inv.cmd.name, inv.cmd.usage)
		if inv.cmd.help != "" {
			_, _ = fmt.Fprintf(inv.env.Stdout, "\n%s\n", inv.cmd.help)
		}
		return 0
	}
	if inv.ctx.Err() != nil && errors.Is(err, inv.ctx.Err()) {
		return exitInterrupted
	}
	var usage usageError
	if errors.As(err, &usage) {
		_, _ = fmt.Fprintf(inv.env.Stderr, "trestle %s: %s\nusage: trestle %s %s\n", inv.cmd.name, usage, inv.cmd.name, inv.cmd.usage)
		return exitUsage
	}

	code, message := exitFailed, err.Error()
	var protocolErr *client.Error
	switch {
	case errors.Is(err, errNoRunner), errors.As(err, new(pairedrunners.Unreachable)):
		code = exitNoRunner
	case errors.As(err, &protocolErr):
		switch protocolErr.Code {
		case codeUnreachable:
			code = exitNoRunner
		case codeNeedsPerson:
			code = exitNeedsPerson
		case codeLoginRequired, codeLoginFailed:
			code = exitLogin
			var data struct {
				LineID string `json:"lineId"`
			}
			if json.Unmarshal(protocolErr.Data, &data) == nil && data.LineID != "" {
				message += " Log in with: trestle login " + data.LineID
			}
		}
	}
	if inv.json {
		report := any(map[string]string{"message": message})
		if protocolErr != nil {
			report = protocolErr
		}
		_ = json.NewEncoder(inv.env.Stderr).Encode(map[string]any{"error": report})
	} else {
		_, _ = fmt.Fprintln(inv.env.Stderr, "trestle: "+strings.TrimSpace(message))
	}
	return code
}
