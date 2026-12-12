package tlsidentity

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func load(t *testing.T) *Identity {
	t.Helper()
	id, err := Load(FileStore{Path: filepath.Join(t.TempDir(), "identity.key")})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// handshake connects a client pinning pin to a server with cert, and returns the client's error.
func handshake(t *testing.T, server *tls.Config, pin [32]byte) error {
	t.Helper()
	a, b := net.Pipe()
	defer func() { _ = a.Close() }()
	defer func() { _ = b.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	go func() { _ = tls.Server(a, server).HandshakeContext(ctx) }()
	return tls.Client(b, ClientConfig(pin)).HandshakeContext(ctx)
}

func TestPinAcceptsTheKeyWhateverTheCertificateSays(t *testing.T) {
	// Arrange
	id := load(t)
	expired := &x509.Certificate{
		SerialNumber: big.NewInt(7),
		Subject:      pkix.Name{CommonName: "somewhere.else"},
		NotBefore:    time.Now().AddDate(-3, 0, 0),
		NotAfter:     time.Now().AddDate(-1, 0, 0),
	}
	der, err := x509.CreateCertificate(rand.Reader, expired, expired, &id.Key.PublicKey, id.Key)
	if err != nil {
		t.Fatal(err)
	}
	server := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: id.Key}}}

	// Act
	err = handshake(t, server, id.KeyHash)

	// Assert
	if err != nil {
		t.Errorf("handshake with the pinned key failed: %v", err)
	}
}

func TestPinRefusesAnotherKey(t *testing.T) {
	// Arrange
	id, other := load(t), load(t)

	// Act
	err := handshake(t, other.ServerConfig(), id.KeyHash)

	// Assert
	if !errors.Is(err, ErrWrongKey) {
		t.Errorf("handshake with another key returned %v, want ErrWrongKey", err)
	}
}

func TestServerRefusesTLS12(t *testing.T) {
	// Arrange
	id := load(t)
	a, b := net.Pipe()
	defer func() { _ = a.Close() }()
	defer func() { _ = b.Close() }()
	go func() { _ = tls.Server(a, id.ServerConfig()).HandshakeContext(t.Context()) }()
	client := ClientConfig(id.KeyHash)
	client.MinVersion, client.MaxVersion = tls.VersionTLS12, tls.VersionTLS12

	// Act
	err := tls.Client(b, client).HandshakeContext(t.Context())

	// Assert
	if err == nil {
		t.Error("a TLS 1.2 handshake succeeded")
	}
}

func TestLoadKeepsTheKeyInAPrivateFile(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "identity.key")
	first, err := Load(FileStore{Path: path})
	if err != nil {
		t.Fatal(err)
	}

	// Act
	second, err := Load(FileStore{Path: path})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if second.KeyHash != first.KeyHash || !second.Key.Equal(first.Key) {
		t.Error("loading again made another key")
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("key file mode %o, want 600", info.Mode().Perm())
	}
}

func TestLoadRefusesAKeyOthersCanRead(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "identity.key")
	if _, err := Load(FileStore{Path: path}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil { //nolint:gosec // G302: a key file other users can read is what's being refused.
		t.Fatal(err)
	}

	// Act
	_, err := Load(FileStore{Path: path})

	// Assert
	if err == nil {
		t.Error("Load accepted a key file other users can read")
	}
}
