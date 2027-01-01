// Package googledrive copies backups to the user's Google Drive: the OAuth
// login of a desktop app and a small client of the Drive API. Credentials live
// only in the keychain and access tokens only in memory; no error of this
// package carries a credential, a URL or a response body. See
// specs/phases/phase-01-desktop-mvp/18-google-drive-backup.md.
package googledrive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/endpoints"

	"github.com/santaniello/athena/internal/domain/backup"
	"github.com/santaniello/athena/internal/domain/secret"
)

const (
	// scopeDriveFile reaches only the files this app creates.
	scopeDriveFile = "https://www.googleapis.com/auth/drive.file"

	googleRevokeURL     = "https://oauth2.googleapis.com/revoke"
	defaultLoginTimeout = 5 * time.Minute
	authRequestTimeout  = 30 * time.Second
)

// BrowserOpener opens url in the system browser.
type BrowserOpener func(ctx context.Context, url string)

// The keys of the keychain entry, a JSON object.
const (
	entryClientID     = "clientId"
	entryClientSecret = "clientSecret"
	entryRefreshToken = "refreshToken"
)

// storedSecrets is what the keychain entry holds. It has no JSON tags on
// purpose: only encode turns it into text, and only for the keychain.
type storedSecrets struct {
	ClientID     string
	ClientSecret string
	RefreshToken string
}

func (s storedSecrets) encode() (string, error) {
	data, err := json.Marshal(map[string]string{
		entryClientID: s.ClientID, entryClientSecret: s.ClientSecret, entryRefreshToken: s.RefreshToken,
	})
	if err != nil {
		return "", fmt.Errorf("googledrive: encoding the credentials: %w", err)
	}
	return string(data), nil
}

// Account is the user's connection to Google. It implements
// backup.RemoteAccount and hands out access tokens to Client.
type Account struct {
	secrets      secret.Store
	openBrowser  BrowserOpener
	endpoint     oauth2.Endpoint
	revokeURL    string
	httpClient   *http.Client
	loginTimeout time.Duration

	mu sync.Mutex
	// token is the current access token, never written anywhere.
	token *oauth2.Token
}

// NewAccount creates an Account that keeps its credentials in secrets.
func NewAccount(secrets secret.Store, openBrowser BrowserOpener) *Account {
	endpoint := endpoints.Google
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	return &Account{
		secrets:     secrets,
		openBrowser: openBrowser,
		endpoint:    endpoint,
		revokeURL:   googleRevokeURL,
		httpClient: &http.Client{
			Timeout:       authRequestTimeout,
			CheckRedirect: refuseRedirect,
		},
		loginTimeout: defaultLoginTimeout,
	}
}

func refuseRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// Connect runs the login with the given client. The credentials are stored
// only once Google granted the access.
func (a *Account) Connect(ctx context.Context, credentials backup.RemoteCredentials) error {
	if err := credentials.Validate(); err != nil {
		return err
	}
	// Without a keychain the login would be lost: fail before the browser opens.
	if _, err := a.secrets.Get(); err != nil && !errors.Is(err, secret.ErrNotFound) {
		return err
	}
	token, err := a.login(ctx, credentials)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.save(storedSecrets{
		ClientID: credentials.ClientID, ClientSecret: credentials.ClientSecret, RefreshToken: token.RefreshToken,
	}); err != nil {
		return err
	}
	a.token = token
	return nil
}

// Reconnect runs the login again with the stored client.
func (a *Account) Reconnect(ctx context.Context) error {
	stored, err := a.load()
	if errors.Is(err, backup.ErrReconnect) {
		return backup.ErrNotConnected
	}
	if err != nil {
		return err
	}
	return a.Connect(ctx, backup.RemoteCredentials{ClientID: stored.ClientID, ClientSecret: stored.ClientSecret})
}

// Disconnect removes the credentials, then revokes the access at Google.
func (a *Account) Disconnect(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	stored, loadErr := a.load()
	if err := a.secrets.Delete(); err != nil {
		return err
	}
	a.token = nil
	if loadErr != nil || stored.RefreshToken == "" {
		return nil
	}
	return a.revoke(ctx, stored.RefreshToken)
}

func (a *Account) revoke(ctx context.Context, token string) error {
	form := url.Values{"token": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.revokeURL, strings.NewReader(form.Encode()))
	if err != nil {
		return backup.ErrNotRevoked
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return backup.ErrNotRevoked
	}
	defer func() { _ = resp.Body.Close() }()
	// 400 means the token is already invalid: there is nothing left to revoke.
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusBadRequest {
		return backup.ErrNotRevoked
	}
	return nil
}

// accessToken returns a valid access token, refreshing it when needed.
func (a *Account) accessToken(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token.Valid() {
		return a.token.AccessToken, nil
	}
	stored, err := a.load()
	if err != nil {
		return "", err
	}
	token, err := a.oauthConfig(stored.ClientID, stored.ClientSecret, "").
		TokenSource(a.withHTTPClient(ctx), &oauth2.Token{RefreshToken: stored.RefreshToken}).Token()
	if err != nil {
		return "", tokenError(ctx, err)
	}
	if token.RefreshToken != "" && token.RefreshToken != stored.RefreshToken {
		stored.RefreshToken = token.RefreshToken
		if err := a.save(stored); err != nil {
			return "", err
		}
	}
	a.token = token
	return token.AccessToken, nil
}

// dropAccessToken forgets an access token Google rejected.
func (a *Account) dropAccessToken() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.token = nil
}

// load reads the keychain entry; a missing or unreadable one needs a new login.
func (a *Account) load() (storedSecrets, error) {
	value, err := a.secrets.Get()
	if errors.Is(err, secret.ErrNotFound) {
		return storedSecrets{}, backup.ErrReconnect
	}
	if err != nil {
		return storedSecrets{}, err
	}
	var entry map[string]string
	if err := json.Unmarshal([]byte(value), &entry); err != nil {
		return storedSecrets{}, backup.ErrReconnect
	}
	return storedSecrets{
		ClientID: entry[entryClientID], ClientSecret: entry[entryClientSecret], RefreshToken: entry[entryRefreshToken],
	}, nil
}

func (a *Account) save(stored storedSecrets) error {
	value, err := stored.encode()
	if err != nil {
		return err
	}
	return a.secrets.Set(value)
}

func (a *Account) oauthConfig(clientID, clientSecret, redirectURL string) *oauth2.Config {
	return &oauth2.Config{
		ClientID: clientID, ClientSecret: clientSecret, Endpoint: a.endpoint,
		RedirectURL: redirectURL, Scopes: []string{scopeDriveFile},
	}
}

func (a *Account) withHTTPClient(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, a.httpClient)
}

// tokenError translates a failure of the token endpoint. The original error
// holds the response body, so it is dropped.
func tokenError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var retrieve *oauth2.RetrieveError
	if errors.As(err, &retrieve) {
		switch retrieve.ErrorCode {
		case "invalid_grant":
			return backup.ErrReconnect
		case "invalid_client", "unauthorized_client", "deleted_client":
			return backup.ErrClientRejected
		}
	}
	return backup.ErrRemoteUnavailable
}

// scopeGranted checks the scopes of a token response. RFC 6749 lets the server
// omit them when they are the requested ones.
func scopeGranted(token *oauth2.Token) bool {
	scope, _ := token.Extra("scope").(string)
	return scope == "" || slices.Contains(strings.Fields(scope), scopeDriveFile)
}
