package googledrive

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/santaniello/athena/internal/domain/backup"
	"github.com/santaniello/athena/internal/domain/secret"
)

const (
	testClientID     = "123-abc.apps.googleusercontent.com"
	testClientSecret = "sentinel-client-value"
	testRefresh      = "sentinel-refresh-value"
)

var testCredentials = backup.RemoteCredentials{ClientID: testClientID, ClientSecret: testClientSecret}

// memorySecrets is an in-memory secret.Store.
type memorySecrets struct {
	mu    sync.Mutex
	value string
	err   error
}

func (m *memorySecrets) Get() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return "", m.err
	}
	if m.value == "" {
		return "", secret.ErrNotFound
	}
	return m.value, nil
}

func (m *memorySecrets) Set(value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.value = value
	return nil
}

func (m *memorySecrets) Delete() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.value = ""
	return nil
}

// fakeGoogle answers the token and revoke endpoints.
type fakeGoogle struct {
	server       *httptest.Server
	mu           sync.Mutex
	tokenForms   []url.Values
	revoked      []string
	tokenStatus  int
	tokenBody    map[string]any
	revokeStatus int
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	t.Helper()
	g := &fakeGoogle{
		tokenStatus: http.StatusOK, revokeStatus: http.StatusOK,
		tokenBody: map[string]any{
			"access_token": "access-1", "refresh_token": testRefresh, "expires_in": 3600,
			"token_type": "Bearer", "scope": scopeDriveFile,
		},
	}
	g.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		g.mu.Lock()
		defer g.mu.Unlock()
		if r.URL.Path == "/revoke" {
			g.revoked = append(g.revoked, form.Get("token"))
			w.WriteHeader(g.revokeStatus)
			return
		}
		g.tokenForms = append(g.tokenForms, form)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(g.tokenStatus)
		_ = json.NewEncoder(w).Encode(g.tokenBody)
	}))
	t.Cleanup(g.server.Close)
	return g
}

func (g *fakeGoogle) account(secrets secret.Store, browser BrowserOpener) *Account {
	account := NewAccount(secrets, browser)
	account.endpoint = oauth2.Endpoint{
		AuthURL: "https://accounts.example/auth", TokenURL: g.server.URL + "/token", AuthStyle: oauth2.AuthStyleInParams,
	}
	account.revokeURL = g.server.URL + "/revoke"
	return account
}

// visit does what the browser does with the callback URL.
func visit(t *testing.T, target string) (status int, body string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, target, http.NoBody)
	if !assert.NoError(t, err) {
		return 0, ""
	}
	resp, err := http.DefaultClient.Do(req)
	if !assert.NoError(t, err) {
		return 0, ""
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	assert.NoError(t, err)
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	return resp.StatusCode, string(data)
}

func approvingBrowser(t *testing.T, seen *url.Values) BrowserOpener {
	return func(_ context.Context, target string) {
		parsed, err := url.Parse(target)
		assert.NoError(t, err)
		query := parsed.Query()
		if seen != nil {
			*seen = query
		}
		go visit(t, query.Get("redirect_uri")+"/?code=the-code&state="+query.Get("state"))
	}
}

func TestConnect_logsInWithPKCEAndKeepsTheAccessInTheKeychain(t *testing.T) {
	// Given a user who approves in the browser
	google := newFakeGoogle(t)
	secrets := &memorySecrets{}
	var asked url.Values
	account := google.account(secrets, approvingBrowser(t, &asked))

	// When connecting
	require.NoError(t, account.Connect(context.Background(), testCredentials))

	// Then the consent asked for the least scope, offline, back to a loopback address
	assert.Equal(t, scopeDriveFile, asked.Get("scope"))
	assert.Equal(t, "offline", asked.Get("access_type"))
	assert.Equal(t, "consent", asked.Get("prompt"))
	assert.Equal(t, "S256", asked.Get("code_challenge_method"))
	assert.True(t, strings.HasPrefix(asked.Get("redirect_uri"), "http://127.0.0.1:"))
	assert.NotContains(t, asked.Encode(), testClientSecret)
	// and the code was exchanged with the matching verifier
	form := google.tokenForms[0]
	sum := sha256.Sum256([]byte(form.Get("code_verifier")))
	assert.Equal(t, asked.Get("code_challenge"), base64.RawURLEncoding.EncodeToString(sum[:]))
	assert.Equal(t, "the-code", form.Get("code"))
	// and the access is in the keychain
	assert.JSONEq(t, `{"clientId":"`+testClientID+`","clientSecret":"`+testClientSecret+`","refreshToken":"`+testRefresh+`"}`, secrets.value)
	// and the access token is used without another request
	token, err := account.accessToken(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "access-1", token)
	assert.Len(t, google.tokenForms, 1)
}

func TestConnect_ignoresARequestWithAnotherState(t *testing.T) {
	// Given a stranger calling the loopback address before the user approves
	google := newFakeGoogle(t)
	account := google.account(&memorySecrets{}, func(_ context.Context, target string) {
		parsed, _ := url.Parse(target)
		query := parsed.Query()
		go func() {
			base := query.Get("redirect_uri")
			status, body := visit(t, base+"/?code=<b>evil</b>&state=guess")
			assert.Equal(t, http.StatusBadRequest, status)
			assert.NotContains(t, body, "evil")
			status, _ = visit(t, base+"/?error=access_denied")
			assert.Equal(t, http.StatusBadRequest, status)
			status, _ = visit(t, base+"/?code=good&state="+query.Get("state"))
			assert.Equal(t, http.StatusOK, status)
		}()
	})

	// When connecting
	err := account.Connect(context.Background(), testCredentials)

	// Then only the real answer counted
	require.NoError(t, err)
	assert.Equal(t, "good", google.tokenForms[0].Get("code"))
}

func TestConnect_refusesARequestForAnotherHost(t *testing.T) {
	// Given a page that reaches the loopback port through its own host name
	google := newFakeGoogle(t)
	account := google.account(&memorySecrets{}, func(_ context.Context, target string) {
		parsed, _ := url.Parse(target)
		query := parsed.Query()
		go func() {
			req, err := http.NewRequest(http.MethodGet, query.Get("redirect_uri")+"/?code=x&state="+query.Get("state"), http.NoBody)
			assert.NoError(t, err)
			req.Host = "evil.example"
			resp, err := http.DefaultClient.Do(req)
			if assert.NoError(t, err) {
				assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
				assert.NoError(t, resp.Body.Close())
			}
			visit(t, query.Get("redirect_uri")+"/?code=good&state="+query.Get("state"))
		}()
	})

	// When connecting, then the login still ends with the real answer
	require.NoError(t, account.Connect(context.Background(), testCredentials))
	assert.Equal(t, "good", google.tokenForms[0].Get("code"))
}

func TestConnect_failuresKeepThePreviousAccess(t *testing.T) {
	deny := func(_ context.Context, target string) {
		parsed, _ := url.Parse(target)
		query := parsed.Query()
		go visit(t, query.Get("redirect_uri")+"/?error=access_denied&state="+query.Get("state"))
	}
	for name, tc := range map[string]struct {
		browser BrowserOpener
		prepare func(*fakeGoogle, *Account)
		want    error
	}{
		"the user denies": {browser: deny, want: backup.ErrConsentDenied},
		"nobody answers": {
			browser: func(context.Context, string) {},
			prepare: func(_ *fakeGoogle, a *Account) { a.loginTimeout = 20 * time.Millisecond },
			want:    backup.ErrLoginTimeout,
		},
		"the scope was not granted": {
			prepare: func(g *fakeGoogle, _ *Account) { g.tokenBody["scope"] = "openid " + scopeDriveFile + ".other" },
			want:    backup.ErrConsentDenied,
		},
		"no refresh token": {
			prepare: func(g *fakeGoogle, _ *Account) { delete(g.tokenBody, "refresh_token") },
			want:    backup.ErrRemoteUnavailable,
		},
		"the client is rejected": {
			prepare: func(g *fakeGoogle, _ *Account) {
				g.tokenStatus = http.StatusUnauthorized
				g.tokenBody = map[string]any{"error": "invalid_client", "error_description": testClientSecret}
			},
			want: backup.ErrClientRejected,
		},
		"google fails": {
			prepare: func(g *fakeGoogle, _ *Account) {
				g.tokenStatus = http.StatusInternalServerError
				g.tokenBody = map[string]any{"detail": testClientSecret}
			},
			want: backup.ErrRemoteUnavailable,
		},
	} {
		t.Run(name, func(t *testing.T) {
			// Given a stored access and a login that goes wrong
			google := newFakeGoogle(t)
			secrets := &memorySecrets{value: "previous"}
			browser := tc.browser
			if browser == nil {
				browser = approvingBrowser(t, nil)
			}
			account := google.account(secrets, browser)
			if tc.prepare != nil {
				tc.prepare(google, account)
			}

			// When connecting
			err := account.Connect(context.Background(), testCredentials)

			// Then it fails without leaking anything, and the access stays
			require.ErrorIs(t, err, tc.want)
			assert.NotContains(t, err.Error(), testClientSecret)
			assert.Equal(t, "previous", secrets.value)
		})
	}
}

func TestConnect_canBeCancelled(t *testing.T) {
	// Given a login waiting for the user
	google := newFakeGoogle(t)
	ctx, cancel := context.WithCancel(context.Background())
	account := google.account(&memorySecrets{}, func(context.Context, string) { cancel() })

	// When it is cancelled, then it ends as cancelled
	assert.ErrorIs(t, account.Connect(ctx, testCredentials), context.Canceled)
}

func TestConnect_refusesAnInvalidClientBeforeOpeningTheBrowser(t *testing.T) {
	// Given a client ID that is not Google's
	account := newFakeGoogle(t).account(&memorySecrets{}, func(context.Context, string) { t.Error("browser opened") })

	// When connecting, then it is refused
	err := account.Connect(context.Background(), backup.RemoteCredentials{ClientID: "nope"})
	assert.ErrorIs(t, err, backup.ErrInvalidClientID)
}

func TestConnect_failsWithoutAKeychainBeforeOpeningTheBrowser(t *testing.T) {
	// Given a system without a keychain
	account := newFakeGoogle(t).account(&memorySecrets{err: secret.ErrUnavailable},
		func(context.Context, string) { t.Error("browser opened") })

	// When connecting, then it fails at once
	assert.ErrorIs(t, account.Connect(context.Background(), testCredentials), secret.ErrUnavailable)
}

func storedAccess(t *testing.T) *memorySecrets {
	t.Helper()
	value, err := storedSecrets{ClientID: testClientID, ClientSecret: testClientSecret, RefreshToken: testRefresh}.encode()
	require.NoError(t, err)
	return &memorySecrets{value: value}
}

func TestReconnect_usesTheStoredClient(t *testing.T) {
	// Given a stored client and a new refresh token to come
	google := newFakeGoogle(t)
	google.tokenBody["refresh_token"] = "refresh-2"
	secrets := storedAccess(t)
	var asked url.Values
	account := google.account(secrets, approvingBrowser(t, &asked))

	// When reconnecting
	require.NoError(t, account.Reconnect(context.Background()))

	// Then the same client asked, and the new access replaced the old one
	assert.Equal(t, testClientID, asked.Get("client_id"))
	assert.Contains(t, secrets.value, "refresh-2")
	assert.NotContains(t, secrets.value, testRefresh)
}

func TestReconnect_withoutAStoredClient(t *testing.T) {
	// Given an empty keychain, when reconnecting, then there is nothing to use
	account := newFakeGoogle(t).account(&memorySecrets{}, nil)
	assert.ErrorIs(t, account.Reconnect(context.Background()), backup.ErrNotConnected)
}

func TestAccessToken_refreshesAndCaches(t *testing.T) {
	// Given a stored access, and Google rotating the refresh token
	google := newFakeGoogle(t)
	google.tokenBody["refresh_token"] = "rotated"
	secrets := storedAccess(t)
	account := google.account(secrets, nil)

	// When asking for the access token twice
	first, err := account.accessToken(context.Background())
	require.NoError(t, err)
	second, err := account.accessToken(context.Background())
	require.NoError(t, err)

	// Then one refresh served both, and the rotated token was kept
	assert.Equal(t, "access-1", first)
	assert.Equal(t, first, second)
	require.Len(t, google.tokenForms, 1)
	assert.Equal(t, "refresh_token", google.tokenForms[0].Get("grant_type"))
	assert.Equal(t, testRefresh, google.tokenForms[0].Get("refresh_token"))
	assert.Contains(t, secrets.value, "rotated")
}

func TestAccessToken_errors(t *testing.T) {
	for name, tc := range map[string]struct {
		secrets *memorySecrets
		status  int
		code    string
		want    error
	}{
		"revoked":           {nil, http.StatusBadRequest, "invalid_grant", backup.ErrReconnect},
		"client deleted":    {nil, http.StatusUnauthorized, "deleted_client", backup.ErrClientRejected},
		"google is down":    {nil, http.StatusBadGateway, "", backup.ErrRemoteUnavailable},
		"nothing stored":    {&memorySecrets{}, http.StatusOK, "", backup.ErrReconnect},
		"unreadable secret": {&memorySecrets{value: "{"}, http.StatusOK, "", backup.ErrReconnect},
		"no keychain":       {&memorySecrets{err: secret.ErrUnavailable}, http.StatusOK, "", secret.ErrUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			// Given a refresh that fails that way
			google := newFakeGoogle(t)
			if tc.status != http.StatusOK {
				google.tokenStatus = tc.status
				google.tokenBody = map[string]any{"error": tc.code, "error_description": testRefresh}
			}
			secrets := tc.secrets
			if secrets == nil {
				secrets = storedAccess(t)
			}

			// When asking for the access token
			_, err := google.account(secrets, nil).accessToken(context.Background())

			// Then the error says what to do and leaks nothing
			require.ErrorIs(t, err, tc.want)
			assert.NotContains(t, err.Error(), testRefresh)
		})
	}
}

func TestDisconnect_revokesAndForgets(t *testing.T) {
	// Given a connected account with a cached access token
	google := newFakeGoogle(t)
	secrets := storedAccess(t)
	account := google.account(secrets, nil)
	_, err := account.accessToken(context.Background())
	require.NoError(t, err)

	// When disconnecting
	require.NoError(t, account.Disconnect(context.Background()))

	// Then the access was revoked and nothing is left, not even in memory
	assert.Equal(t, []string{testRefresh}, google.revoked)
	assert.Empty(t, secrets.value)
	_, err = account.accessToken(context.Background())
	assert.ErrorIs(t, err, backup.ErrReconnect)
}

func TestDisconnect_forgetsEvenWhenGoogleCannotRevoke(t *testing.T) {
	// Given a revocation that fails
	google := newFakeGoogle(t)
	google.revokeStatus = http.StatusServiceUnavailable
	secrets := storedAccess(t)

	// When disconnecting
	err := google.account(secrets, nil).Disconnect(context.Background())

	// Then the secrets are gone and the user is told
	assert.ErrorIs(t, err, backup.ErrNotRevoked)
	assert.Empty(t, secrets.value)
}

func TestDisconnect_anAlreadyRevokedAccessIsFine(t *testing.T) {
	// Given a token Google does not know any more (400)
	google := newFakeGoogle(t)
	google.revokeStatus = http.StatusBadRequest

	// When disconnecting, then there is nothing left to revoke
	assert.NoError(t, google.account(storedAccess(t), nil).Disconnect(context.Background()))
}

func TestDisconnect_reportsAKeychainThatKeepsTheSecret(t *testing.T) {
	// Given a keychain that does not answer
	google := newFakeGoogle(t)
	boom := errors.New("locked")

	// When disconnecting, then the failure is returned
	assert.ErrorIs(t, google.account(&memorySecrets{err: boom}, nil).Disconnect(context.Background()), boom)
}
