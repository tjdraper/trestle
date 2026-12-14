package cli

import (
	"errors"

	"github.com/tjdraper/trestle/Runner/internal/keychain"
)

const keychainService = "Trestle CLI device key"

// DefaultDeviceKeys keeps device keys in the login Keychain, named for the data directory, so a
// CLI using another data directory has its own (§8 of the plan).
func DefaultDeviceKeys(dataDir string) DeviceKeys {
	return keychainKeys{prefix: dataDir + "/"}
}

type keychainKeys struct {
	prefix string
}

func (k keychainKeys) Load(name string) ([]byte, error) {
	der, err := keychain.Read(keychainService, k.prefix+name)
	if errors.Is(err, keychain.ErrNotFound) {
		return nil, errNoDeviceKey
	}
	return der, err
}

func (k keychainKeys) Save(name string, der []byte) error {
	if err := keychain.Delete(keychainService, k.prefix+name); err != nil {
		return err
	}
	return keychain.Add(keychainService, k.prefix+name, der)
}

func (k keychainKeys) Delete(name string) error {
	return keychain.Delete(keychainService, k.prefix+name)
}
