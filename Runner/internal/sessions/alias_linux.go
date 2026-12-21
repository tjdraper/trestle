package sessions

// aliasTarget always returns false, since Finder aliases are a Mac's.
func aliasTarget(string) (string, bool) {
	return "", false
}
