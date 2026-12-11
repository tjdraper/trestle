package main

import (
	"bytes"
	"testing"
)

func TestRunPrintsVersion(t *testing.T) {
	// Arrange
	var out bytes.Buffer

	// Act
	err := run(&out)

	// Assert
	if err != nil {
		t.Fatalf("run returned %v", err)
	}
	if got, want := out.String(), "trestle dev\n"; got != want {
		t.Errorf("run printed %q, want %q", got, want)
	}
}
