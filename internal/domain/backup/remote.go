package backup

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The errors of the Google Drive copy. None carries a response body, a URL or
// a credential. See specs/phases/phase-01-desktop-mvp/18-google-drive-backup.md.
var (
	ErrNotConnected      = errors.New("google drive is not connected")
	ErrReconnect         = errors.New("google drive access expired or was revoked")
	ErrInvalidClientID   = errors.New("google client id is invalid")
	ErrClientRejected    = errors.New("google rejected the client id or client secret")
	ErrConsentDenied     = errors.New("google drive access was not granted")
	ErrLoginTimeout      = errors.New("google login timed out")
	ErrNotRevoked        = errors.New("google drive was disconnected but the access could not be revoked")
	ErrInvalidFolderName = errors.New("google drive folder name is invalid")
	ErrFolderMissing     = errors.New("google drive folder was not found")
	ErrRemoteExists      = errors.New("google drive has another file with this name")
	ErrRemoteAPIDisabled = errors.New("google drive api is not enabled")
	ErrRemoteQuota       = errors.New("google drive is full")
	ErrRemoteCorrupt     = errors.New("google drive copy does not match the original")
	ErrRemoteUnavailable = errors.New("google drive could not be reached")
)

var clientIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+\.apps\.googleusercontent\.com$`)

const maxFolderNameRunes = 100

// RemoteCredentials are the user's own OAuth client. The secret is optional.
type RemoteCredentials struct {
	ClientID     string
	ClientSecret string
}

// Validate checks the shape of the client ID.
func (c RemoteCredentials) Validate() error {
	if !clientIDPattern.MatchString(c.ClientID) {
		return ErrInvalidClientID
	}
	return nil
}

// NormalizeFolderName trims the name the user typed and refuses one that is
// empty, too long, has control characters or looks like a path: the folder is
// a single one at the top of the Drive.
func NormalizeFolderName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxFolderNameRunes ||
		strings.Contains(name, "/") || strings.ContainsFunc(name, unicode.IsControl) {
		return "", ErrInvalidFolderName
	}
	return name, nil
}

// RemoteAccount is the user's connection to Google Drive. Implemented by
// internal/infrastructure/googledrive.
type RemoteAccount interface {
	// Connect runs the login in the browser and keeps the access in the
	// keychain. A failed login leaves the previous access as it was.
	Connect(ctx context.Context, credentials RemoteCredentials) error
	// Reconnect runs the login again with the stored client.
	Reconnect(ctx context.Context) error
	// Disconnect removes every credential and revokes the access. It returns
	// ErrNotRevoked when only the revocation failed.
	Disconnect(ctx context.Context) error
}

// RemoteStore keeps backups in a Google Drive folder. Implemented by
// internal/infrastructure/googledrive.
type RemoteStore interface {
	// EnsureFolder finds or creates the backups folder called name.
	EnsureFolder(ctx context.Context, name string) (id string, err error)
	// List returns the backups in the folder, newest first.
	List(ctx context.Context, folderID string) ([]Info, error)
	// Upload stores a backup. The same one already there is not uploaded
	// again; another content under that name is ErrRemoteExists.
	Upload(ctx context.Context, folderID string, info Info, content io.Reader) error
	// Download writes the backup called name to dst and verifies it.
	Download(ctx context.Context, folderID, name string, dst io.Writer) error
	// Trash moves the backup called name to the trash.
	Trash(ctx context.Context, folderID, name string) error
}
