package cli

import "path/filepath"

// DefaultDeviceKeys keeps device keys in 0600 files in the data directory (§8 of the plan).
func DefaultDeviceKeys(dataDir string) DeviceKeys {
	return FileKeys{Dir: filepath.Join(dataDir, "devices")}
}
