package devicekeys

import (
	"errors"

	"github.com/tjdraper/trestle/Runner/internal/keychain"
)

// Default keeps keys in the login Keychain under service, named for the data directory, so a
// program using another data directory has its own. folder is for Linux, where the keys are files.
func Default(service, dataDir, _ string) Keys {
	return keychainKeys{service: service, prefix: dataDir + "/"}
}

type keychainKeys struct {
	service string
	prefix  string
}

func (k keychainKeys) Load(name string) ([]byte, error) {
	der, err := keychain.Read(k.service, k.prefix+name)
	if errors.Is(err, keychain.ErrNotFound) {
		return nil, ErrNoKey
	}
	return der, err
}

func (k keychainKeys) Save(name string, der []byte) error {
	if err := keychain.Delete(k.service, k.prefix+name); err != nil {
		return err
	}
	return keychain.Add(k.service, k.prefix+name, der)
}

func (k keychainKeys) Delete(name string) error {
	return keychain.Delete(k.service, k.prefix+name)
}
