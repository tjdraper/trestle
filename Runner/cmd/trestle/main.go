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

	"github.com/tjdraper/trestle/Runner/internal/cli"
	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
	"github.com/tjdraper/trestle/Runner/internal/service"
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
  trestle                     print the version and build
  trestle <command>           use the runner (trestle help lists the commands)
  trestle runner              run the runner in the foreground
  trestle runner install      run the runner at login, on Linux
  trestle runner uninstall    stop running the runner at login, on Linux
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	if len(os.Args) > 1 && os.Args[1] != "runner" {
		code := runCLI(ctx, os.Args[1:])
		stop()
		os.Exit(code)
	}
	err := run(ctx, os.Args[1:], os.Stdout)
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
	if len(args) == 0 {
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

func runCLI(ctx context.Context, args []string) int {
	dataDir, err := service.DataDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "trestle:", err)
		return 1
	}
	// A Mac's host name is often Ivy.local, and a device is named for its computer, Ivy.
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	stdin := int(os.Stdin.Fd()) //nolint:gosec // G115: a file descriptor fits in an int.
	return cli.Run(ctx, args, cli.Env{
		Stdin:        os.Stdin,
		Stdout:       os.Stdout,
		Stderr:       os.Stderr,
		Terminal:     cli.IsTerminal(stdin) && cli.IsTerminal(int(os.Stdout.Fd())), //nolint:gosec // G115: a file descriptor fits in an int.
		SocketPath:   filepath.Join(dataDir, "runner.sock"),
		Version:      version,
		Platform:     map[string]string{"darwin": "macOS", "linux": "Linux"}[runtime.GOOS],
		DataDir:      dataDir,
		DeviceKeys:   devicekeys.Default("Trestle CLI device key", dataDir, "devices"),
		DeviceName:   host,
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
