// Package devicekeys keeps the private keys a device signs in to paired runners with, as PKCS #8,
// each under a name: the Keychain on the Mac, and files only their user can read on Linux (§8 of
// the plan). The CLI keeps its keys here, and so does a runner that pairs with other runners. The
// runner's push key is kept the same way.
package devicekeys

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Keys keeps keys by name.
type Keys interface {
	Load(name string) ([]byte, error)
	// Save stores the key, replacing any key already saved under the name.
	Save(name string, der []byte) error
	Delete(name string) error
}

// ErrNoKey is returned by Load for a name with no key saved.
var ErrNoKey = errors.New("devicekeys: no key saved")

// Files keeps each key in a file in Dir that only its user can read, as on Linux, where a server
// has no unlocked keyring.
type Files struct {
	Dir string
}

func (f Files) path(name string) string { return filepath.Join(f.Dir, name+".key") }

// Load reads a key, refusing a file other users can read.
func (f Files) Load(name string) ([]byte, error) {
	path := f.path(name)
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoKey
	}
	if err != nil {
		return nil, fmt.Errorf("reading the device key: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s can be read by other users; make it 0600", path)
	}
	der, err := os.ReadFile(path) //nolint:gosec // G304: a private directory and a name made from a key hash.
	if err != nil {
		return nil, fmt.Errorf("reading the device key: %w", err)
	}
	return der, nil
}

// Save writes the key to a new private file, then moves it into place.
func (f Files) Save(name string, der []byte) error {
	if err := os.MkdirAll(f.Dir, 0o700); err != nil {
		return fmt.Errorf("saving the device key: %w", err)
	}
	return WritePrivateFile(f.path(name), der)
}

// Delete removes a key, if there is one.
func (f Files) Delete(name string) error {
	if err := os.Remove(f.path(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("deleting the device key: %w", err)
	}
	return nil
}

// WritePrivateFile replaces path with data in a file only its user can read.
func WritePrivateFile(path string, data []byte) error {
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
