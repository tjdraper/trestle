package tlsidentity

import "path/filepath"

// DefaultStore keeps the key in identity.key in the data directory.
func DefaultStore(dataDir string) KeyStore {
	return FileStore{Path: filepath.Join(dataDir, "identity.key")}
}
