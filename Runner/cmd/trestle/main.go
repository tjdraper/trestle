// Command trestle is the Trestle runner, its command-line interface, and its terminal interface.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/tjdraper/trestle/Runner/internal/appkeys"
	"github.com/tjdraper/trestle/Runner/internal/cli"
	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
	"github.com/tjdraper/trestle/Runner/internal/service"
	"github.com/tjdraper/trestle/Runner/internal/tui"
)

// Release builds set these with -ldflags "-X main.version=<version> -X main.build=<build>". The
// build is the carrying app's or package's, which goes up with every release. Linux releases also
// set updatesFeed and updatesKey, the feed `trestle update` reads and the update key's public half,
// from the release's gitignored config, so a copy someone else builds never updates to ours.
var (
	version     = "dev"
	build       = ""
	updatesFeed = ""
	updatesKey  = ""
)

const usage = `usage:
  trestle                     open the terminal interface
  trestle --version           print the version and build
  trestle <command>           use the runner (trestle help lists the commands)
  trestle runner              run the runner in the foreground
  trestle runner install      run the runner at login, on Linux
  trestle runner uninstall    stop running the runner at login, on Linux
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	if len(os.Args) > 1 && os.Args[1] != "runner" && os.Args[1] != "--version" {
		code := runCLI(ctx, os.Args[1:])
		stop()
		os.Exit(code)
	}
	var err error
	if len(os.Args) == 1 && onTerminal() {
		err = runTUI(ctx)
	} else {
		err = run(ctx, os.Args[1:], os.Stdout)
	}
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "trestle:", err)
		if errors.Is(err, errUsage) {
			fmt.Fprint(os.Stderr, usage)
		}
		os.Exit(1)
	}
}

var errUsage = errors.New("unknown command")

func run(ctx context.Context, args []string, out io.Writer) error {
	// Without a terminal, trestle alone prints the version, since there's nobody to show the TUI to.
	if len(args) == 0 || len(args) == 1 && args[0] == "--version" {
		if build != "" {
			_, err := fmt.Fprintf(out, "trestle %s (build %s)\n", version, build)
			return err
		}
		_, err := fmt.Fprintf(out, "trestle %s\n", version)
		return err
	}
	if args[0] != "runner" {
		return errUsage
	}
	switch {
	case len(args) == 1:
		dataDir, err := service.DataDir()
		if err != nil {
			return err
		}
		return service.Run(ctx, service.Config{DataDir: dataDir, Version: version, Build: build, Log: service.NewLogger()})
	case args[1] == "install" && len(args) == 2:
		return service.Install(ctx)
	case args[1] == "uninstall" && len(args) == 2:
		return service.Uninstall(ctx)
	default:
		return errUsage
	}
}

// onTerminal is whether standard input and output are an interactive terminal.
func onTerminal() bool {
	return cli.IsTerminal(int(os.Stdin.Fd())) && cli.IsTerminal(int(os.Stdout.Fd())) //nolint:gosec // G115: a file descriptor fits in an int.
}

var platforms = map[string]string{"darwin": "macOS", "linux": "Linux"}

// deviceName is the computer's name. A Mac's host name is often Ivy.local, and a device is named for
// its computer, Ivy.
func deviceName() string {
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	return host
}

func deviceKeys(dataDir string) devicekeys.Keys {
	return devicekeys.Default("Trestle CLI device key", dataDir, "devices")
}

func runTUI(ctx context.Context) error {
	dataDir, err := service.DataDir()
	if err != nil {
		return err
	}
	keys, gone, err := appkeys.Open(executable())
	if err != nil {
		return err
	}
	// Without the app's helper, which only ends when it's stopped, there's nothing to sign in with.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-gone:
			cancel()
		case <-ctx.Done():
		}
	}()
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	return tui.Run(ctx, tui.Env{
		Stdin:         os.Stdin,
		Stdout:        os.Stdout,
		SocketPath:    filepath.Join(dataDir, "runner.sock"),
		Version:       version,
		Platform:      platforms[runtime.GOOS],
		Build:         build,
		Keys:          keys,
		Copy:          tui.SystemClipboard(),
		CopyBoth:      tui.ScreenMayBeElsewhere(),
		ReadClipboard: tui.ClipboardReader(),
		DeviceName:    deviceName(),
		Open:          tui.SystemOpener(),
		Reveal:        tui.SystemRevealer(),
		Files:         filepath.Join(cache, "trestle-terminal"),
		TrustedImages: filepath.Join(dataDir, "terminal-images.json"),
		Tabs:          filepath.Join(dataDir, "terminal-tabs.json"),
		InMultiplexer: os.Getenv("TMUX") != "" || os.Getenv("STY") != "",
	})
}

func runCLI(ctx context.Context, args []string) int {
	dataDir, err := service.DataDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "trestle:", err)
		return 1
	}
	stdin := int(os.Stdin.Fd()) //nolint:gosec // G115: a file descriptor fits in an int.
	return cli.Run(ctx, args, cli.Env{
		Stdin:        os.Stdin,
		Stdout:       os.Stdout,
		Stderr:       os.Stderr,
		Terminal:     onTerminal(),
		SocketPath:   filepath.Join(dataDir, "runner.sock"),
		Version:      version,
		Platform:     platforms[runtime.GOOS],
		DataDir:      dataDir,
		DeviceKeys:   deviceKeys(dataDir),
		DeviceName:   deviceName(),
		HideInput:    func() (func(), error) { return cli.HideInput(stdin) },
		Getenv:       os.Getenv,
		Executable:   executable(),
		UpdatesFeed:  updatesFeed,
		UpdatesKey:   updatesKey,
		LoginProgram: service.LoginProgram,
	})
}

// executable is the running binary's real path, or empty when it can't be found.
func executable() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}
