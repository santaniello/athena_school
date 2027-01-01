// Package keychain implements secret.Store over the keychain of the operating
// system: on Linux the Secret Service (GNOME Keyring or KWallet) over D-Bus.
// There is no fallback to a file. See
// specs/decisions/ADR-008-google-drive-and-os-keychain.md.
package keychain

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"

	"github.com/santaniello/athena/internal/domain/secret"
)

// service groups the entries of the app in the keychain.
const service = "athena"

// Store is one entry of the keychain. It implements secret.Store.
type Store struct {
	name string
}

// NewStore creates a Store for the entry called name.
func NewStore(name string) *Store {
	return &Store{name: name}
}

// Get returns the secret, or secret.ErrNotFound.
func (s *Store) Get() (string, error) {
	value, err := keyring.Get(service, s.name)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", secret.ErrNotFound
	}
	if err != nil {
		return "", unavailable(err)
	}
	return value, nil
}

// Set stores the secret, replacing the previous one.
func (s *Store) Set(value string) error {
	if err := keyring.Set(service, s.name, value); err != nil {
		return unavailable(err)
	}
	return nil
}

// Delete removes the secret; one that is not there is not an error.
func (s *Store) Delete() error {
	if err := keyring.Delete(service, s.name); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return unavailable(err)
	}
	return nil
}

func unavailable(err error) error {
	return fmt.Errorf("%w: %v", secret.ErrUnavailable, err)
}
