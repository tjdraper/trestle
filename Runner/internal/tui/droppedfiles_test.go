package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDroppedFilesAreFoundHoweverTheyAreWritten(t *testing.T) {
	t.Parallel()

	// Arrange
	folder := t.TempDir()
	file := func(name string) string {
		path := filepath.Join(folder, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	simple, spaced, quoted := file("a.txt"), file("two words.txt"), file(`it's "here".txt`)
	screenshot := file("Screenshot 2026-12-25 at 7.00.02\u202fPM.png")
	odd := file(`100% #1?.txt`)

	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"as it is":             {spaced, []string{spaced}},
		"with a space after":   {simple + " ", []string{simple}},
		"one to a line":        {simple + "\n" + spaced, []string{simple, spaced}},
		"escaped, as in iTerm": {strings.NewReplacer(" ", `\ `, "'", `\'`, `"`, `\"`).Replace(simple + "\x00" + spaced + "\x00" + quoted), []string{simple, spaced, quoted}},
		"quoted, as in Muxy":   {"'" + spaced + "' '" + strings.ReplaceAll(quoted, "'", `'\''`) + "'", []string{spaced, quoted}},
		"quoted, as in foot":   {"'" + simple + "' '" + strings.ReplaceAll(quoted, "'", `\'`) + "'", []string{simple, quoted}},
		"pasted in foot":       {simple + " " + spaced + " " + strings.ReplaceAll(quoted, "'", `\'`), []string{simple, spaced, quoted}},
		"in double quotes":     {`"` + spaced + `"`, []string{spaced}},
		"a narrow space":       {strings.ReplaceAll(screenshot, " ", `\ `), []string{screenshot}},
		"an address":           {"file://" + strings.ReplaceAll(spaced, " ", "%20"), []string{spaced}},
		"addresses":            {"file://localhost" + simple + "\r\nfile://" + folder + "/100%25%20%231%3F.txt\r\n", []string{simple, odd}},
	} {
		// Act
		got := droppedFiles(strings.ReplaceAll(c.text, "\x00", " "))

		// Assert
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q is %q, want %q", name, c.text, got, c.want)
		}
	}
}

func TestTextThatOnlyLooksLikeAPathStaysText(t *testing.T) {
	t.Parallel()

	// Arrange
	folder := t.TempDir()
	file := filepath.Join(folder, "a.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, text := range []string{
		"/no/such/file", "/compact", folder, file + " and more", "see " + file, "a.txt", file + " /no/such/file",
		"file://elsewhere.example" + file, "https://example.com" + file, "'" + file, "",
	} {
		// Act
		got := droppedFiles(text)

		// Assert
		if len(got) > 0 {
			t.Errorf("%q attaches %q", text, got)
		}
	}
}
