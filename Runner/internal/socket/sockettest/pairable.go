package sockettest

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/authentication"
	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
	"github.com/tjdraper/trestle/Runner/internal/pairing"
	"github.com/tjdraper/trestle/Runner/internal/remote"
	"github.com/tjdraper/trestle/Runner/internal/socket"
	"github.com/tjdraper/trestle/Runner/internal/store"
	"github.com/tjdraper/trestle/Runner/internal/tlsidentity"
)

// StartPairable serves a runner, as Start does, that also listens on a loopback port, and that
// devices and other runners can pair with. Its AskPerson always finds someone there.
func StartPairable(t *testing.T, name, recording string, configure ...func(*socket.Server, *store.Store)) string {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	identity, err := tlsidentity.Load(tlsidentity.FileStore{Path: filepath.Join(t.TempDir(), "identity.key")})
	if err != nil {
		t.Fatal(err)
	}
	keys := devicekeys.Files{Dir: t.TempDir()}
	return Start(t, name, recording, append([]func(*socket.Server, *store.Store){func(server *socket.Server, db *store.Store) {
		_, err := server.Settings.Update(context.Background(), map[string]json.RawMessage{
			"listenAddresses": json.RawMessage(`["127.0.0.1"]`), "listenPort": json.RawMessage(strconv.Itoa(port)),
		})
		if err != nil {
			t.Fatal(err)
		}
		keyHash := tlsidentity.EncodeKeyHash(identity.KeyHash)
		server.Network = &socket.Network{
			Identity:  identity,
			Auth:      authentication.New(db, keyHash, authentication.NewLimiter(time.Now), time.Now),
			Windows:   pairing.NewWindows(time.Now),
			Store:     db,
			AskPerson: func(context.Context, string) error { return nil },
			CheckPassword: func(_ context.Context, password string) error {
				// Spaces count in a password, so only the line exactly as typed is right.
				if password != " right pass " {
					return pairing.ErrWrongPassword
				}
				return nil
			},
			Now: time.Now,
		}
		server.Remote = remote.New(db, keys, remote.Self{Name: name, Version: "test", Platform: "macOS"}, slog.New(slog.DiscardHandler))
	}}, configure...)...)
}
