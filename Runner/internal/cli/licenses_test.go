package cli

import (
	"strings"
	"testing"
)

func TestLicensesPrintsTheNoticesWithoutARunner(t *testing.T) {
	// Arrange
	var out, errs strings.Builder

	// Act
	code := Run(t.Context(), []string{"licenses"}, Env{Stdout: &out, Stderr: &errs})

	// Assert
	if code != 0 || !strings.Contains(out.String(), "\nmodernc.org/sqlite ") {
		t.Errorf("licenses exited %d without SQLite's notice: %q", code, errs.String())
	}
}
