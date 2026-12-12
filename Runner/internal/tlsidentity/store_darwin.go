package tlsidentity

import (
	"errors"

	"github.com/tjdraper/trestle/Runner/internal/keychain"
)

const keychainService = "Trestle runner identity"

// DefaultStore keeps the key in the login Keychain, named for the data directory, so a runner
// with another data directory has its own identity.
func DefaultStore(dataDir string) KeyStore {
	return keychainStore{account: dataDir}
}

type keychainStore struct {
	account string
}

func (k keychainStore) Load() ([]byte, error) {
	der, err := keychain.Read(keychainService, k.account)
	if errors.Is(err, keychain.ErrNotFound) {
		return nil, ErrNoKey
	}
	return der, err
}

func (k keychainStore) Save(der []byte) error {
	return keychain.Add(keychainService, k.account, der)
}
