package service

import "testing"

func TestExecStartPathReadsSystemctlsShape(t *testing.T) {
	// Arrange
	shown := "{ path=/home/a/.local/share/trestle/runner/trestle ; argv[]=/home/a/.local/share/trestle/runner/trestle runner ; ignore_errors=no ; start_time=[n/a] ; stop_time=[n/a] ; pid=0 ; code=(null) ; status=0/0 }\n"

	// Act
	path := execStartPath(shown)

	// Assert
	if path != "/home/a/.local/share/trestle/runner/trestle" {
		t.Fatalf("path = %q", path)
	}
	if execStartPath("") != "" {
		t.Fatal("found a path in nothing")
	}
}
