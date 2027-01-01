package googledrive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/santaniello/athena/internal/domain/backup"
)

const (
	defaultBaseURL = "https://www.googleapis.com"
	folderMimeType = "application/vnd.google-apps.folder"
	backupMimeType = "application/zip"

	generateIDsPath = "/drive/v3/files/generateIds"

	// The marker finds the backups folder again after a reinstall.
	markerKey   = "athena"
	markerValue = "backups"

	// defaultChunkSize must be a multiple of 256 KiB.
	defaultChunkSize = 8 << 20
	// defaultMaxDownloadBytes bounds a downloaded zip, a bit over the largest
	// database a backup can hold.
	defaultMaxDownloadBytes = 9 << 30
	maxResponseBytes        = 4 << 20
	maxPages                = 100

	maxAttempts         = 4
	defaultBackoff      = time.Second
	defaultIdleTimeout  = time.Minute
	apiRequestTimeout   = time.Minute
	chunkRequestTimeout = 10 * time.Minute
)

// accessTokens hands out access tokens. Implemented by Account.
type accessTokens interface {
	accessToken(ctx context.Context) (string, error)
	dropAccessToken()
}

// Client keeps backups in a Google Drive folder. It implements
// backup.RemoteStore.
type Client struct {
	tokens           accessTokens
	httpClient       *http.Client
	baseURL          string
	backoff          time.Duration
	idleTimeout      time.Duration
	chunkSize        int64
	maxDownloadBytes int64
}

// NewClient creates a Client that authenticates with tokens.
func NewClient(tokens accessTokens) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = chunkRequestTimeout
	return &Client{
		tokens: tokens,
		// No redirect is followed, so the token never reaches another host.
		httpClient:       &http.Client{Transport: transport, CheckRedirect: refuseRedirect},
		baseURL:          defaultBaseURL,
		backoff:          defaultBackoff,
		idleTimeout:      defaultIdleTimeout,
		chunkSize:        defaultChunkSize,
		maxDownloadBytes: defaultMaxDownloadBytes,
	}
}

type driveFileResource struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Size          int64             `json:"size,string"`
	Trashed       bool              `json:"trashed"`
	CreatedTime   time.Time         `json:"createdTime"`
	SHA256        string            `json:"sha256Checksum"`
	AppProperties map[string]string `json:"appProperties"`
}

type fileList struct {
	NextPageToken string              `json:"nextPageToken"`
	Files         []driveFileResource `json:"files"`
}

type fileMetadata struct {
	ID            string            `json:"id,omitempty"`
	Name          string            `json:"name"`
	MimeType      string            `json:"mimeType"`
	Parents       []string          `json:"parents,omitempty"`
	AppProperties map[string]string `json:"appProperties"`
}

// errConflict means the ID of a new file is already taken; it never leaves this
// package.
var errConflict = errors.New("the file id already exists")

// EnsureFolder finds the folder this app made under that name, or creates it.
// The ID is chosen before the creation, so a retry after a lost answer cannot
// make a second folder: Drive refuses the ID it already has.
func (c *Client) EnsureFolder(ctx context.Context, name string) (string, error) {
	found, err := c.search(ctx, fmt.Sprintf(
		"mimeType = '%s' and name = '%s' and trashed = false and appProperties has { key='%s' and value='%s' }",
		folderMimeType, escapeQuery(name), markerKey, markerValue), "id")
	if err != nil {
		return "", err
	}
	if len(found) > 0 {
		return found[0].ID, nil
	}
	id, err := c.newFileID(ctx)
	if err != nil {
		return "", err
	}
	err = c.callJSON(ctx, http.MethodPost, "/drive/v3/files?fields=id", fileMetadata{
		ID: id, Name: name, MimeType: folderMimeType, AppProperties: map[string]string{markerKey: markerValue},
	}, nil)
	if err != nil && !errors.Is(err, errConflict) {
		return "", err
	}
	return id, nil
}

func (c *Client) newFileID(ctx context.Context) (string, error) {
	var generated struct {
		IDs []string `json:"ids"`
	}
	if err := c.callJSON(ctx, http.MethodGet, generateIDsPath+"?count=1&space=drive", nil, &generated); err != nil {
		return "", err
	}
	if len(generated.IDs) == 0 || generated.IDs[0] == "" {
		return "", fmt.Errorf("%w: no file id was given", backup.ErrRemoteUnavailable)
	}
	return generated.IDs[0], nil
}

// List returns the backups in the folder, newest first.
func (c *Client) List(ctx context.Context, folderID string) ([]backup.Info, error) {
	files, err := c.backups(ctx, folderID)
	if err != nil {
		return nil, err
	}
	infos := make([]backup.Info, 0, len(files))
	for _, file := range files {
		infos = append(infos, file.info())
	}
	slices.SortFunc(infos, func(a, b backup.Info) int {
		if order := b.Manifest.CreatedAt.Compare(a.Manifest.CreatedAt); order != 0 {
			return order
		}
		return strings.Compare(b.Name, a.Name)
	})
	return infos, nil
}

// Trash moves the backup called name to the trash, where the user can still
// recover it.
func (c *Client) Trash(ctx context.Context, folderID, name string) error {
	file, err := c.find(ctx, folderID, name)
	if err != nil {
		return err
	}
	return c.trashFile(ctx, file.ID)
}

func (c *Client) trashFile(ctx context.Context, id string) error {
	return c.callJSON(ctx, http.MethodPatch, filePath(id)+"?fields=id", map[string]bool{"trashed": true}, nil)
}

// backups returns the files of the folder that are named like a backup, one
// per name: Drive allows several files with the same one.
func (c *Client) backups(ctx context.Context, folderID string) ([]driveFileResource, error) {
	if err := c.checkFolder(ctx, folderID); err != nil {
		return nil, err
	}
	found, err := c.search(ctx, fmt.Sprintf("'%s' in parents and trashed = false", escapeQuery(folderID)),
		"id,name,size,createdTime,sha256Checksum,appProperties")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(found))
	return slices.DeleteFunc(found, func(file driveFileResource) bool {
		if !backup.ValidName(file.Name) || seen[file.Name] {
			return true
		}
		seen[file.Name] = true
		return false
	}), nil
}

func (c *Client) find(ctx context.Context, folderID, name string) (driveFileResource, error) {
	if !backup.ValidName(name) {
		return driveFileResource{}, backup.ErrNotFound
	}
	files, err := c.backups(ctx, folderID)
	if err != nil {
		return driveFileResource{}, err
	}
	for _, file := range files {
		if file.Name == name {
			return file, nil
		}
	}
	return driveFileResource{}, backup.ErrNotFound
}

// checkFolder tells a folder the user deleted from an empty one.
func (c *Client) checkFolder(ctx context.Context, folderID string) error {
	if folderID == "" {
		return backup.ErrFolderMissing
	}
	var folder driveFileResource
	err := c.callJSON(ctx, http.MethodGet, filePath(folderID)+"?fields=id,trashed", nil, &folder)
	if errors.Is(err, backup.ErrNotFound) || (err == nil && folder.Trashed) {
		return backup.ErrFolderMissing
	}
	return err
}

func (c *Client) search(ctx context.Context, query, fields string) ([]driveFileResource, error) {
	params := url.Values{"q": {query}, "fields": {"nextPageToken,files(" + fields + ")"}, "pageSize": {"1000"}, "spaces": {"drive"}}
	var files []driveFileResource
	for range maxPages {
		var page fileList
		if err := c.callJSON(ctx, http.MethodGet, "/drive/v3/files?"+params.Encode(), nil, &page); err != nil {
			return nil, err
		}
		files = append(files, page.Files...)
		if page.NextPageToken == "" {
			return files, nil
		}
		params.Set("pageToken", page.NextPageToken)
	}
	return files, nil
}

func filePath(id string) string { return "/drive/v3/files/" + url.PathEscape(id) }

// escapeQuery escapes a value inside the quotes of a Drive search query.
func escapeQuery(value string) string {
	return strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(value)
}

// properties are the manifest of a backup as Drive keeps it, so listing
// downloads nothing. They are only shown: a restore reads the zip's manifest.
func properties(m backup.Manifest) map[string]string {
	return map[string]string{
		"formatVersion": strconv.Itoa(m.FormatVersion),
		"appVersion":    m.AppVersion,
		"schemaVersion": strconv.Itoa(m.SchemaVersion),
		"createdAt":     m.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// info ignores a property that cannot be read: it is only for the list.
func (f driveFileResource) info() backup.Info {
	createdAt, err := time.Parse(time.RFC3339, f.AppProperties["createdAt"])
	if err != nil {
		createdAt = f.CreatedTime
	}
	return backup.Info{Name: f.Name, SizeBytes: f.Size, Manifest: backup.Manifest{
		FormatVersion: atoiOrZero(f.AppProperties["formatVersion"]),
		AppVersion:    f.AppProperties["appVersion"],
		SchemaVersion: atoiOrZero(f.AppProperties["schemaVersion"]),
		CreatedAt:     createdAt,
	}}
}

func atoiOrZero(value string) int {
	number, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return number
}

// callJSON sends body, if any, and decodes the answer into out, if any.
func (c *Client) callJSON(ctx context.Context, method, path string, body, out any) error {
	ctx, cancel := context.WithTimeoutCause(ctx, apiRequestTimeout*maxAttempts, backup.ErrRemoteUnavailable)
	defer cancel()
	resp, err := c.call(ctx, method, path, body, nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out); err != nil {
		return fmt.Errorf("%w: unexpected answer", backup.ErrRemoteUnavailable)
	}
	return nil
}

// call sends a request to the API and retries the failures that may pass. The
// caller closes the body of the response, which is always a 200.
func (c *Client) call(ctx context.Context, method, path string, body any, header http.Header) (*http.Response, error) {
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return nil, fmt.Errorf("googledrive: encoding the request: %w", err)
		}
		header = header.Clone()
		if header == nil {
			header = http.Header{}
		}
		header.Set("Content-Type", "application/json; charset=UTF-8")
	}
	for attempt := 1; ; attempt++ {
		resp, err := c.send(ctx, method, c.baseURL+path, header, data)
		if err == nil && resp.StatusCode == http.StatusOK {
			return resp, nil
		}
		retry := true
		if err == nil {
			retry, err = translate(resp)
		}
		if !retry || attempt == maxAttempts || !errors.Is(err, backup.ErrRemoteUnavailable) {
			return nil, err
		}
		if err := c.pause(ctx, attempt); err != nil {
			return nil, err
		}
	}
}

// send does one authenticated request, with one more try when Google rejects
// the access token.
func (c *Client) send(ctx context.Context, method, target string, header http.Header, data []byte) (*http.Response, error) {
	resp, err := c.sendOnce(ctx, method, target, header, data)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	_ = resp.Body.Close()
	c.tokens.dropAccessToken()
	return c.sendOnce(ctx, method, target, header, data)
}

func (c *Client) sendOnce(ctx context.Context, method, target string, header http.Header, data []byte) (*http.Response, error) {
	token, err := c.tokens.accessToken(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: bad request", backup.ErrRemoteUnavailable)
	}
	if header != nil {
		req.Header = header.Clone()
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, networkError(ctx, err)
	}
	return resp, nil
}

// networkError keeps a cancellation as such and drops the URL of the others.
func networkError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	return fmt.Errorf("%w: %v", backup.ErrRemoteUnavailable, err)
}

func (c *Client) pause(ctx context.Context, attempt int) error {
	timer := time.NewTimer(c.backoff << (attempt - 1))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-timer.C:
		return nil
	}
}

type apiError struct {
	Error struct {
		Errors []struct {
			Reason string `json:"reason"`
		} `json:"errors"`
	} `json:"error"`
}

// translate turns a failed response into a known error, and says whether
// trying again may help. It closes the body, of which only the reason is used.
func translate(resp *http.Response) (retry bool, err error) {
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return false, backup.ErrReconnect
	case resp.StatusCode == http.StatusNotFound:
		return false, backup.ErrNotFound
	case resp.StatusCode == http.StatusConflict:
		return false, errConflict
	case resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode >= http.StatusInternalServerError:
		return true, statusError(resp)
	case resp.StatusCode != http.StatusForbidden:
		return false, statusError(resp)
	}
	var body apiError
	// A body that cannot be read has no known reason.
	_ = json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&body)
	for _, detail := range body.Error.Errors {
		switch detail.Reason {
		case "storageQuotaExceeded":
			return false, backup.ErrRemoteQuota
		case "accessNotConfigured":
			return false, backup.ErrRemoteAPIDisabled
		case "rateLimitExceeded", "userRateLimitExceeded":
			return true, statusError(resp)
		}
	}
	return false, statusError(resp)
}

func statusError(resp *http.Response) error {
	return fmt.Errorf("%w: status %d", backup.ErrRemoteUnavailable, resp.StatusCode)
}
