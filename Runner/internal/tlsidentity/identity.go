// Package tlsidentity is the runner's identity key, the self-signed certificate it serves TLS with,
// and the pin clients check that certificate against (Protocol/spec.md §4).
package tlsidentity

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"os"
	"time"
)

// ErrNoKey is returned by a KeyStore that holds no key yet.
var ErrNoKey = errors.New("tlsidentity: no key stored")

// KeyStore keeps the identity key's PKCS #8 form.
type KeyStore interface {
	Load() ([]byte, error)
	Save(der []byte) error
}

// Identity is the runner's key and the certificate it serves.
type Identity struct {
	Key         *ecdsa.PrivateKey
	Certificate tls.Certificate
	// KeyHash is SHA-256 of the public key's X9.63 form, which clients pin.
	KeyHash [32]byte
}

// Load reads the identity key from the store, making and saving one the first time, and issues a
// certificate for it. The certificate is made again at every start, since clients pin the key and
// ignore the certificate's dates.
func Load(store KeyStore) (*Identity, error) {
	der, err := store.Load()
	var key *ecdsa.PrivateKey
	switch {
	case errors.Is(err, ErrNoKey):
		key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, fmt.Errorf("tlsidentity: making the identity key: %w", err)
		}
		der, err = x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return nil, fmt.Errorf("tlsidentity: encoding the identity key: %w", err)
		}
		if err := store.Save(der); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		parsed, err := x509.ParsePKCS8PrivateKey(der)
		if err != nil {
			return nil, fmt.Errorf("tlsidentity: reading the identity key: %w", err)
		}
		var ok bool
		if key, ok = parsed.(*ecdsa.PrivateKey); !ok || key.Curve != elliptic.P256() {
			return nil, errors.New("tlsidentity: the stored identity key isn't a P-256 key")
		}
	}

	cert, err := certificate(key)
	if err != nil {
		return nil, err
	}
	return &Identity{Key: key, Certificate: cert, KeyHash: KeyHash(&key.PublicKey)}, nil
}

func certificate(key *ecdsa.PrivateKey) (tls.Certificate, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("tlsidentity: making a serial number: %w", err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "Trestle runner"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("tlsidentity: issuing the certificate: %w", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}

// KeyHash is SHA-256 of a public key's X9.63 form.
func KeyHash(pub *ecdsa.PublicKey) [32]byte {
	raw, err := pub.Bytes()
	if err != nil {
		// Only a key on no curve Go supports fails, and every key here is P-256.
		return [32]byte{}
	}
	return sha256.Sum256(raw)
}

// EncodeKeyHash is a key hash as the protocol carries it, in base64.
func EncodeKeyHash(hash [32]byte) string {
	return base64.StdEncoding.EncodeToString(hash[:])
}

// ServerConfig serves TLS 1.3 only, with the identity's certificate.
func (id *Identity) ServerConfig() *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{id.Certificate},
	}
}

// ErrWrongKey is returned when a runner shows a key other than the pinned one.
var ErrWrongKey = errors.New("tlsidentity: the runner's key doesn't match the one it paired with")

// ClientConfig speaks TLS 1.3 only, and accepts only a certificate for the pinned key, ignoring
// its chain, name, and dates, so the runner can issue a new certificate without breaking pairing.
// The check is VerifyConnection's, which runs on resumed sessions too.
func ClientConfig(pin [32]byte) *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		// The pin below is the whole check. A self-signed certificate has no chain to verify.
		InsecureSkipVerify: true, //nolint:gosec // G402: VerifyConnection checks the pinned key instead.
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 {
				return ErrWrongKey
			}
			pub, ok := state.PeerCertificates[0].PublicKey.(*ecdsa.PublicKey)
			if !ok {
				return ErrWrongKey
			}
			got := KeyHash(pub)
			if subtle.ConstantTimeCompare(got[:], pin[:]) != 1 {
				return ErrWrongKey
			}
			return nil
		},
	}
}

// FileStore keeps the key in a file only its user can read, as on Linux, where a lingering service
// has no unlocked keyring at boot (§8 of the plan).
type FileStore struct {
	Path string
}

// Load reads the key, refusing a file other users can read.
func (f FileStore) Load() ([]byte, error) {
	info, err := os.Stat(f.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoKey
	}
	if err != nil {
		return nil, fmt.Errorf("tlsidentity: reading the identity key: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("tlsidentity: %s can be read by other users; make it 0600", f.Path)
	}
	der, err := os.ReadFile(f.Path)
	if err != nil {
		return nil, fmt.Errorf("tlsidentity: reading the identity key: %w", err)
	}
	return der, nil
}

// Save writes the key, only if no file is there yet.
func (f FileStore) Save(der []byte) error {
	file, err := os.OpenFile(f.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("tlsidentity: saving the identity key: %w", err)
	}
	if _, err := file.Write(der); err != nil {
		_ = file.Close()
		return fmt.Errorf("tlsidentity: saving the identity key: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("tlsidentity: saving the identity key: %w", err)
	}
	return nil
}
