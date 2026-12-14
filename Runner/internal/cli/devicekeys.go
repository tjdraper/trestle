package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// DeviceKeys keeps the private key the CLI signs in to each paired runner with, as PKCS #8, by a
// name made from the runner's key hash (§8 of the plan).
type DeviceKeys interface {
	Load(name string) ([]byte, error)
	// Save stores the key, replacing any key already saved under the name.
	Save(name string, der []byte) error
	Delete(name string) error
}

var errNoDeviceKey = errors.New("no device key saved")

// FileKeys keeps each key in a file in Dir that only its user can read, as on Linux, where a
// server has no unlocked keyring.
type FileKeys struct {
	Dir string
}

func (f FileKeys) path(name string) string { return filepath.Join(f.Dir, name+".key") }

// Load reads a key, refusing a file other users can read.
func (f FileKeys) Load(name string) ([]byte, error) {
	path := f.path(name)
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errNoDeviceKey
	}
	if err != nil {
		return nil, fmt.Errorf("reading the device key: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s can be read by other users; make it 0600", path)
	}
	der, err := os.ReadFile(path) //nolint:gosec // G304: the path is the CLI's own data directory and a name made from a key hash.
	if err != nil {
		return nil, fmt.Errorf("reading the device key: %w", err)
	}
	return der, nil
}

// Save writes the key to a new private file, then moves it into place.
func (f FileKeys) Save(name string, der []byte) error {
	if err := os.MkdirAll(f.Dir, 0o700); err != nil {
		return fmt.Errorf("saving the device key: %w", err)
	}
	return writePrivateFile(f.path(name), der)
}

// Delete removes a key, if there is one.
func (f FileKeys) Delete(name string) error {
	if err := os.Remove(f.path(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("deleting the device key: %w", err)
	}
	return nil
}

// writePrivateFile replaces path with data in a file only its user can read.
func writePrivateFile(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return fmt.Errorf("saving %s: %w", filepath.Base(path), err)
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(file.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("saving %s: %w", filepath.Base(path), err)
	}
	return nil
}
