package settings

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

type memoryStore map[string]string

func (m memoryStore) Setting(_ context.Context, key string) (string, bool, error) {
	v, ok := m[key]
	return v, ok, nil
}

func (m memoryStore) SetSettings(_ context.Context, values map[string]string) error {
	for k, v := range values {
		m[k] = v
	}
	return nil
}

func TestListenAddressesAreNoneByDefaultAndCheckedBeforeStoring(t *testing.T) {
	tests := []struct {
		given string
		want  []string
	}{
		{`["100.64.0.2", "::ffff:192.168.1.4", "100.64.0.2"]`, []string{"100.64.0.2", "192.168.1.4"}},
		{`["all"]`, []string{"all"}},
		{`[]`, []string{}},
		{`["all", "100.64.0.2"]`, nil},
		{`["0.0.0.0"]`, nil},
		{`["fe80::1%en0"]`, nil},
		{`["ivy.local"]`, nil},
		{`"100.64.0.2"`, nil},
		{`null`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.given, func(t *testing.T) {
			// Arrange
			store := memoryStore{}
			k, err := Load(context.Background(), store)
			if err != nil {
				t.Fatal(err)
			}
			before := k.Get()

			// Act
			got, err := k.Update(context.Background(), map[string]json.RawMessage{"listenAddresses": json.RawMessage(tt.given)})
			reloaded, _ := Load(context.Background(), store)

			// Assert
			if len(before.ListenAddresses) != 0 {
				t.Errorf("a new runner listens on %v, want nothing", before.ListenAddresses)
			}
			var invalid *InvalidError
			if tt.want == nil {
				if !errors.As(err, &invalid) || len(k.Get().ListenAddresses) != 0 {
					t.Errorf("Update returned %v and kept %v, want it refused", err, k.Get().ListenAddresses)
				}
				return
			}
			if err != nil || !slices.Equal(got.ListenAddresses, tt.want) || !slices.Equal(reloaded.Get().ListenAddresses, tt.want) {
				t.Errorf("Update gave %v (%v), reloaded %v, want %v", got.ListenAddresses, err, reloaded.Get().ListenAddresses, tt.want)
			}
		})
	}
}
