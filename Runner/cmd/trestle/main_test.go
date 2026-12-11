package main

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestRunPrintsVersion(t *testing.T) {
	// Arrange
	var out bytes.Buffer

	// Act
	err := run(context.Background(), nil, &out)

	// Assert
	if err != nil {
		t.Fatalf("run returned %v", err)
	}
	if got, want := out.String(), "trestle dev\n"; got != want {
		t.Errorf("run printed %q, want %q", got, want)
	}
}

func TestRunRefusesUnknownCommands(t *testing.T) {
	for _, args := range [][]string{{"runnr"}, {"runner", "start"}, {"runner", "uninstall", "now"}, {"runner", "install", "--bogus"}} {
		// Act
		err := run(context.Background(), args, &bytes.Buffer{})

		// Assert
		if !errors.Is(err, errUsage) {
			t.Errorf("run(%q) returned %v, want the usage", args, err)
		}
	}
}
