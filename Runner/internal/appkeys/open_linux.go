package appkeys

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"

	"github.com/tjdraper/trestle/Runner/internal/pairing"
)

// Open reaches the app's keys in the desktop's keyring.
func Open(string) (Keys, <-chan struct{}, error) {
	return &keyring{item: secretService{}, check: pairing.CheckPassword}, nil, nil
}

const (
	secrets     = "org.freedesktop.secrets"
	secretsPath = dbus.ObjectPath("/org/freedesktop/secrets")
	service     = "org.freedesktop.Secret.Service"
	collection  = "org.freedesktop.Secret.Collection"
	secretItem  = "org.freedesktop.Secret.Item"
	defaultPath = secretsPath + "/aliases/default"
)

// ErrNoKeyring is returned on a computer with no desktop keyring, where the app can't pair either.
var ErrNoKeyring = errors.New("this computer has no desktop keyring, which is where the app keeps its pairings")

// ErrKeyringLocked is returned while the desktop's keyring is locked, such as before anyone has
// logged in at the computer.
var ErrKeyringLocked = errors.New("the desktop keyring is locked; log in at the computer to unlock it")

// attributes find the item qtkeychain made for the app.
var attributes = map[string]string{
	"server": "Trestle", "user": "Paired runners", "type": "base64", "xdg:schema": "org.qt.keychain",
}

// secretService is the app's item in the Secret Service.
type secretService struct{}

// secret is the Secret Service's own structure, whose field order is the wire's.
type secret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

type keyringSession struct {
	conn *dbus.Conn
	path dbus.ObjectPath
	// item is the app's item, or empty when it never paired.
	item dbus.ObjectPath
}

func connect(ctx context.Context) (*keyringSession, error) {
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return nil, ErrNoKeyring
	}
	s := &keyringSession{conn: conn}
	if err := s.find(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return s, nil
}

func (s *keyringSession) find(ctx context.Context) error {
	object := s.conn.Object(secrets, secretsPath)
	var ignored dbus.Variant
	// The session is on this computer's own bus, so the secret isn't encrypted on its way.
	if err := object.CallWithContext(ctx, service+".OpenSession", 0, "plain", dbus.MakeVariant("")).Store(&ignored, &s.path); err != nil {
		return ErrNoKeyring
	}
	var unlocked, locked []dbus.ObjectPath
	if err := object.CallWithContext(ctx, service+".SearchItems", 0, attributes).Store(&unlocked, &locked); err != nil {
		return fmt.Errorf("looking in the keyring: %w", err)
	}
	switch {
	case len(unlocked) > 0:
		s.item = unlocked[0]
	case len(locked) > 0:
		return ErrKeyringLocked
	default:
		// A locked keyring can leave out what it holds.
		value, err := s.conn.Object(secrets, defaultPath).GetProperty(collection + ".Locked")
		if err == nil && value.Value() == true {
			return ErrKeyringLocked
		}
	}
	return nil
}

func (secretService) read(ctx context.Context) ([]byte, error) {
	s, err := connect(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = s.conn.Close() }()
	if s.item == "" {
		return nil, nil
	}
	var kept secret
	if err := s.conn.Object(secrets, s.item).CallWithContext(ctx, secretItem+".GetSecret", 0, s.path).Store(&kept); err != nil {
		return nil, fmt.Errorf("reading the keyring: %w", err)
	}
	return fromQt(kept.Value)
}

func (secretService) write(ctx context.Context, value []byte) error {
	s, err := connect(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = s.conn.Close() }()
	kept := secret{Session: s.path, Parameters: []byte{}, Value: toQt(value), ContentType: "text/plain"}
	if s.item != "" {
		err = s.conn.Object(secrets, s.item).CallWithContext(ctx, secretItem+".SetSecret", 0, kept).Err
	} else {
		properties := map[string]dbus.Variant{
			secretItem + ".Label": dbus.MakeVariant("Trestle/Paired runners"), secretItem + ".Attributes": dbus.MakeVariant(attributes),
		}
		var made, prompt dbus.ObjectPath
		err = s.conn.Object(secrets, defaultPath).CallWithContext(ctx, collection+".CreateItem", 0, properties, kept, true).Store(&made, &prompt)
		if err == nil && prompt != "/" {
			return ErrKeyringLocked
		}
	}
	if err != nil {
		return fmt.Errorf("writing to the keyring: %w", err)
	}
	return nil
}

// qtkeychain keeps binary data in the keyring as base64.
func fromQt(value []byte) ([]byte, error) {
	out, err := base64.StdEncoding.DecodeString(string(value))
	if err != nil {
		return nil, errors.New("the app's pairings in the keyring aren't readable")
	}
	return out, nil
}

func toQt(value []byte) []byte { return []byte(base64.StdEncoding.EncodeToString(value)) }
