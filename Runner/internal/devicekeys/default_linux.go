package devicekeys

import "path/filepath"

// Default keeps keys in 0600 files in folder in the data directory. service names them in the
// Keychain on the Mac.
func Default(_, dataDir, folder string) Keys {
	return Files{Dir: filepath.Join(dataDir, folder)}
}
