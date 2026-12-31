package keychain

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"

	"github.com/santaniello/athena/internal/domain/secret"
)

func TestStore_keepsReplacesAndDeletesTheSecret(t *testing.T) {
	// Given an empty keychain
	keyring.MockInit()
	store := NewStore("google-drive")
	_, err := store.Get()
	require.ErrorIs(t, err, secret.ErrNotFound)

	// When saving a secret twice
	require.NoError(t, store.Set("first"))
	require.NoError(t, store.Set("second"))

	// Then the last one is read, and nothing is left after deleting it
	got, err := store.Get()
	require.NoError(t, err)
	assert.Equal(t, "second", got)
	require.NoError(t, store.Delete())
	_, err = store.Get()
	assert.ErrorIs(t, err, secret.ErrNotFound)
}

func TestStore_deletingAMissingSecretIsNotAnError(t *testing.T) {
	// Given an empty keychain
	keyring.MockInit()

	// When deleting, then it succeeds
	assert.NoError(t, NewStore("google-drive").Delete())
}

func TestStore_reportsAnUnavailableKeychain(t *testing.T) {
	// Given a system without a keychain
	keyring.MockInitWithError(errors.New("no dbus"))
	store := NewStore("google-drive")

	// When using it
	_, getErr := store.Get()
	setErr := store.Set("the-secret")
	deleteErr := store.Delete()

	// Then every call says so, without the secret
	assert.ErrorIs(t, getErr, secret.ErrUnavailable)
	assert.ErrorIs(t, setErr, secret.ErrUnavailable)
	assert.ErrorIs(t, deleteErr, secret.ErrUnavailable)
	assert.NotContains(t, setErr.Error(), "the-secret")
}
