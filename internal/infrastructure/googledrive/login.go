package googledrive

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"github.com/santaniello/athena/internal/domain/backup"
)

const (
	callbackReadTimeout = 10 * time.Second
	callbackShutdown    = 2 * time.Second

	// The pages are static: nothing of the request is written back.
	loginDonePage  = "<!doctype html><meta charset=utf-8><title>Athena</title><p>Login finished. You can close this tab and go back to Athena.</p>"
	loginWrongPage = "<!doctype html><meta charset=utf-8><title>Athena</title><p>This request does not belong to a running Athena login.</p>"
)

// callbackResult is what Google sent back through the browser.
type callbackResult struct {
	code   string
	denied bool
}

// login runs the authorization code flow with PKCE: it listens on a random
// loopback port, opens the consent page and waits for its answer.
func (a *Account) login(ctx context.Context, credentials backup.RemoteCredentials) (*oauth2.Token, error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("googledrive: listening for the login answer: %w", err)
	}
	host := listener.Addr().String()
	state := rand.Text()
	verifier := oauth2.GenerateVerifier()
	config := a.oauthConfig(credentials.ClientID, credentials.ClientSecret, "http://"+host)

	results := make(chan callbackResult, 1)
	server := &http.Server{
		Handler:           callbackHandler(host, state, results),
		ReadHeaderTimeout: callbackReadTimeout,
		ReadTimeout:       callbackReadTimeout,
		WriteTimeout:      callbackReadTimeout,
	}
	var serving sync.WaitGroup
	serving.Go(func() { _ = server.Serve(listener) })
	defer func() {
		// Graceful, so the browser gets its page.
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), callbackShutdown)
		defer cancel()
		if server.Shutdown(stopCtx) != nil {
			_ = server.Close()
		}
		serving.Wait()
	}()

	a.openBrowser(ctx, config.AuthCodeURL(state, oauth2.AccessTypeOffline,
		oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("prompt", "consent")))

	timeout := time.NewTimer(a.loginTimeout)
	defer timeout.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timeout.C:
		return nil, backup.ErrLoginTimeout
	case result := <-results:
		if result.denied {
			return nil, backup.ErrConsentDenied
		}
		return a.exchange(ctx, config, result.code, verifier)
	}
}

func (a *Account) exchange(ctx context.Context, config *oauth2.Config, code, verifier string) (*oauth2.Token, error) {
	token, err := config.Exchange(a.withHTTPClient(ctx), code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, tokenError(ctx, err)
	}
	if !scopeGranted(token) {
		return nil, backup.ErrConsentDenied
	}
	if token.RefreshToken == "" {
		return nil, fmt.Errorf("%w: no refresh token was given", backup.ErrRemoteUnavailable)
	}
	return token, nil
}

// callbackHandler accepts the one answer that carries the state of this login.
// Anything else, such as another local program or web page probing the port,
// is refused without ending the login. The Host check stops DNS rebinding.
func callbackHandler(host, state string, results chan<- callbackResult) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		query := r.URL.Query()
		code := query.Get("code")
		denied := query.Get("error") != ""
		valid := r.Method == http.MethodGet && r.Host == host &&
			subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(state)) == 1
		if !valid || (code == "" && !denied) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, loginWrongPage)
			return
		}
		select {
		case results <- callbackResult{code: code, denied: denied}:
		default: // already answered, e.g. the user reloaded the page
		}
		_, _ = io.WriteString(w, loginDonePage)
	})
}
