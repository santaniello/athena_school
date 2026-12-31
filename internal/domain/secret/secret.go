// Package secret holds the port of the operating system's keychain, where the
// app keeps credentials that must not be in a plain file. See
// specs/decisions/ADR-008-google-drive-and-os-keychain.md.
package secret

import "errors"

var (
	// ErrNotFound means the keychain holds no such secret.
	ErrNotFound = errors.New("secret not found")
	// ErrUnavailable means the keychain is missing, locked or refused the call.
	ErrUnavailable = errors.New("the system keychain is not available")
)

// Store keeps one secret. Implemented by internal/infrastructure/keychain.
type Store interface {
	// Get returns the secret, or ErrNotFound.
	Get() (string, error)
	Set(value string) error
	// Delete removes the secret; one that is not there is not an error.
	Delete() error
}
