package notifications

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
)

// Key signs the runner in to Apple's push service: the private key from an Apple Developer
// account, with the IDs Apple knows it by. None of it but KeyID is ever sent to a client or logged.
type Key struct {
	KeyID   string
	teamID  string
	private *ecdsa.PrivateKey
}

// InvalidError is returned for parameters a request can't have.
type InvalidError struct {
	Message string
}

func (e *InvalidError) Error() string { return e.Message }

var appleID = regexp.MustCompile(`^[A-Z0-9]{10}$`)

// ParseKey reads the text of the .p8 file Apple gives for a key.
func ParseKey(keyID, teamID, text string) (*Key, error) {
	if !appleID.MatchString(keyID) {
		return nil, &InvalidError{"The key ID is 10 capital letters and digits."}
	}
	if !appleID.MatchString(teamID) {
		return nil, &InvalidError{"The team ID is 10 capital letters and digits."}
	}
	invalid := &InvalidError{"That isn't a key for Apple's push service. Choose the .p8 file Apple gave you."}
	block, _ := pem.Decode([]byte(strings.TrimSpace(text)))
	if block == nil {
		return nil, invalid
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, invalid
	}
	private, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || private.Curve != elliptic.P256() {
		return nil, invalid
	}
	return &Key{KeyID: keyID, teamID: teamID, private: private}, nil
}

// token is a provider token, a JWT the key signs, which Apple takes for an hour from now.
func (k *Key) token(now time.Time) (string, error) {
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": k.KeyID})
	claims, _ := json.Marshal(map[string]any{"iss": k.teamID, "iat": now.Unix()})
	encode := base64.RawURLEncoding.EncodeToString
	signing := encode(header) + "." + encode(claims)
	digest := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, k.private, digest[:])
	if err != nil {
		return "", fmt.Errorf("signing a provider token: %w", err)
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return signing + "." + encode(signature), nil
}

// keyName is what the key is kept under. The IDs are kept with it, so they never fall out of step.
const keyName = "apns"

type storedKey struct {
	KeyID  string `json:"keyId"`
	TeamID string `json:"teamId"`
	PKCS8  []byte `json:"pkcs8"`
}

func saveKey(keys devicekeys.Keys, k *Key) error {
	der, err := x509.MarshalPKCS8PrivateKey(k.private)
	if err != nil {
		return fmt.Errorf("encoding the push key: %w", err)
	}
	body, err := json.Marshal(storedKey{KeyID: k.KeyID, TeamID: k.teamID, PKCS8: der})
	if err != nil {
		return fmt.Errorf("encoding the push key: %w", err)
	}
	return keys.Save(keyName, body)
}

// loadKey returns the key kept, or nil when there's none.
func loadKey(keys devicekeys.Keys) (*Key, error) {
	body, err := keys.Load(keyName)
	if errors.Is(err, devicekeys.ErrNoKey) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var stored storedKey
	if err := json.Unmarshal(body, &stored); err != nil {
		return nil, errors.New("the push key kept is damaged")
	}
	return ParseKey(stored.KeyID, stored.TeamID, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: stored.PKCS8})))
}
