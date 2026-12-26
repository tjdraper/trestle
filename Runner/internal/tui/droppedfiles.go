package tui

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// longestDrop is more than the paths of any likely drop, so a long paste isn't searched for them.
const longestDrop = 64 << 10

// droppedFiles are the files a paste names when it's nothing but their paths, as a terminal pastes
// files dropped on it. Text that only looks like a path, with no file there, names none.
func droppedFiles(text string) []string {
	for _, words := range pathsIn(text) {
		var files []string
		for _, w := range words {
			path, ok := localPath(w)
			if !ok {
				break
			}
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
				break
			}
			files = append(files, filepath.Clean(path))
		}
		if len(files) > 0 && len(files) == len(words) {
			return files
		}
	}
	return nil
}

// namesFilesElsewhere is whether a paste is nothing but paths, none of them on this computer.
func namesFilesElsewhere(text string) bool {
	for _, words := range pathsIn(text) {
		missing := 0
		for _, w := range words {
			path, ok := localPath(w)
			if !ok || strings.Count(path, "/") < 2 {
				break
			}
			if _, err := os.Stat(path); err != nil {
				missing++
			}
		}
		if missing > 0 && missing == len(words) {
			return true
		}
	}
	return false
}

// pathsIn are the ways to read a paste as a list of paths. Terminals write a drop differently: as it
// is, one to a line, escaped as a shell reads it, or, in foot, in single quotes with a backslash
// before a quote inside them, which a shell reads otherwise.
func pathsIn(text string) [][]string {
	text = strings.TrimSpace(text)
	if len(text) > longestDrop || !strings.HasPrefix(strings.TrimLeft(text, `'"`), "/") &&
		!strings.HasPrefix(text, "~/") && !strings.HasPrefix(strings.TrimLeft(text, `'"`), "file:") {
		return nil
	}
	var lines []string
	for line := range strings.FieldsFuncSeq(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	// foot leaves out the quotes when files are pasted rather than dropped, but not its backslashes, so
	// only the slash each path starts with says where one ends.
	bare := strings.Split(strings.ReplaceAll(text, " /", "\n/"), "\n")
	unescaped := strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, " /", "\n/"), `\'`, "'"), "\n")
	out := [][]string{lines, bare, unescaped}
	for _, escapesInQuotes := range []bool{false, true} {
		if words, ok := shellWords(text, escapesInQuotes); ok {
			out = append(out, words)
		}
	}
	return out
}

// shellWords splits text as a POSIX shell does. escapesInQuotes takes a backslash before a single
// quote as escaping it inside single quotes too.
func shellWords(text string, escapesInQuotes bool) ([]string, bool) {
	var words []string
	var word strings.Builder
	inWord := false
	quote := rune(0)
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		next := rune(0)
		if i+1 < len(runes) {
			next = runes[i+1]
		}
		switch {
		case quote == '\'' && escapesInQuotes && r == '\\' && next == '\'':
			word.WriteRune(next)
			i++
		case quote == '"' && r == '\\' && next != 0 && strings.ContainsRune("\"\\$`", next):
			word.WriteRune(next)
			i++
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case r == '\\' && next != 0:
			word.WriteRune(next)
			inWord = true
			i++
		// Only these, since a Mac's screenshots have a narrow space in their names that no terminal
		// escapes.
		case strings.ContainsRune(" \t\r\n", r):
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		words = append(words, word.String())
	}
	return words, quote == 0
}

// localPath is the absolute path a word names on this computer, which can be written as a file://
// address.
func localPath(word string) (string, bool) {
	if strings.HasPrefix(word, "file:") {
		address, err := url.Parse(word)
		if err != nil || !filepath.IsAbs(address.Path) || !isThisComputer(address.Host) {
			return "", false
		}
		return address.Path, true
	}
	path := expandHome(word)
	return path, filepath.IsAbs(path)
}

func isThisComputer(host string) bool {
	if host == "" || host == "localhost" {
		return true
	}
	own, err := os.Hostname()
	return err == nil && strings.EqualFold(own, host)
}
