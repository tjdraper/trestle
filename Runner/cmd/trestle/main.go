// Command trestle is the Trestle runner, its command-line interface, and its terminal interface.
package main

import (
	"fmt"
	"io"
	"os"
)

// Release builds set this with -ldflags "-X main.version=<version>".
var version = "dev"

func main() {
	if err := run(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "trestle:", err)
		os.Exit(1)
	}
}

func run(out io.Writer) error {
	_, err := fmt.Fprintf(out, "trestle %s\n", version)
	return err
}
