package googledrive

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/santaniello/athena/internal/domain/backup"
)

const backupName = "athena-backup-20261215-102030.zip"

var backupInfo = backup.Info{Name: backupName, SizeBytes: 10, Manifest: backup.Manifest{
	FormatVersion: 1, AppVersion: "1.2.3", SchemaVersion: 42, CreatedAt: time.Date(2026, 12, 15, 10, 20, 30, 0, time.UTC),
}}

// staticTokens hands out one token and counts the refreshes.
type staticTokens struct{ dropped int }

func (s *staticTokens) accessToken(context.Context) (string, error) {
	return "token-" + strconv.Itoa(s.dropped), nil
}
func (s *staticTokens) dropAccessToken() { s.dropped++ }

func shaOf(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

func newTestClient(t *testing.T, handler http.HandlerFunc) (*Client, *staticTokens, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	tokens := &staticTokens{}
	client := NewClient(tokens)
	client.baseURL = server.URL
	client.backoff = time.Millisecond
	client.chunkSize = 4
	return client, tokens, server
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	assert.NoError(t, json.NewEncoder(w).Encode(value))
}

func isFolderCheck(r *http.Request) bool {
	return r.Method == http.MethodGet && r.URL.Path == "/drive/v3/files/folder-1" && r.URL.Query().Get("alt") == ""
}

func driveFile(name, content string) map[string]any {
	return map[string]any{
		"id": "file-1", "name": name, "size": strconv.Itoa(len(content)), "sha256Checksum": shaOf(content),
		"appProperties": map[string]string{"appVersion": "1.2.3", "schemaVersion": "42", "formatVersion": "1", "createdAt": "2026-12-15T10:20:30Z"},
	}
}

func TestEnsureFolder_reusesTheOneItMadeBefore(t *testing.T) {
	// Given a marked folder with that name, quotes included
	var query string
	client, _, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "Bearer token-0", r.Header.Get("Authorization"))
		query = r.URL.Query().Get("q")
		writeJSON(t, w, http.StatusOK, map[string]any{"files": []any{map[string]any{"id": "folder-1"}}})
	})

	// When ensuring it
	id, err := client.EnsureFolder(context.Background(), `It's \ mine`)

	// Then it is reused and the name was escaped
	require.NoError(t, err)
	assert.Equal(t, "folder-1", id)
	assert.Contains(t, query, `name = 'It\'s \\ mine'`)
	assert.Contains(t, query, "trashed = false")
}

func TestEnsureFolder_createsItWhenMissing(t *testing.T) {
	// Given a Drive without the folder
	var created map[string]any
	client, _, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == generateIDsPath {
			writeJSON(t, w, http.StatusOK, map[string]any{"ids": []string{"new-folder"}})
			return
		}
		if r.Method == http.MethodGet {
			writeJSON(t, w, http.StatusOK, map[string]any{"files": []any{}})
			return
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&created))
		writeJSON(t, w, http.StatusOK, map[string]any{"id": "new-folder"})
	})

	// When ensuring it
	id, err := client.EnsureFolder(context.Background(), "Mine")

	// Then a marked folder is created
	require.NoError(t, err)
	assert.Equal(t, "new-folder", id)
	assert.Equal(t, "new-folder", created["id"])
	assert.Equal(t, "Mine", created["name"])
	assert.Equal(t, folderMimeType, created["mimeType"])
	assert.Equal(t, map[string]any{markerKey: markerValue}, created["appProperties"])
}

func TestEnsureFolder_makesOneFolderWhenTheAnswerIsLost(t *testing.T) {
	// Given a Drive that creates the folder but whose first answer is lost
	var mu sync.Mutex
	folders := map[string]bool{}
	posts := 0
	client, _, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == generateIDsPath:
			writeJSON(t, w, http.StatusOK, map[string]any{"ids": []string{"new-folder"}})
		case r.Method == http.MethodGet:
			writeJSON(t, w, http.StatusOK, map[string]any{"files": []any{}})
		default:
			mu.Lock()
			defer mu.Unlock()
			posts++
			var body struct{ ID string }
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			if folders[body.ID] {
				w.WriteHeader(http.StatusConflict)
				return
			}
			folders[body.ID] = true
			panic(http.ErrAbortHandler)
		}
	})

	// When ensuring it
	id, err := client.EnsureFolder(context.Background(), "Mine")

	// Then the retry finds the same folder instead of making another
	mu.Lock()
	defer mu.Unlock()
	require.NoError(t, err)
	assert.Equal(t, "new-folder", id)
	assert.Equal(t, map[string]bool{"new-folder": true}, folders)
	assert.Equal(t, 2, posts)
}

func TestEnsureFolder_failsWithoutAnID(t *testing.T) {
	// Given a Drive that gives no ID, when ensuring, then nothing is created
	client, _, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		writeJSON(t, w, http.StatusOK, map[string]any{})
	})
	_, err := client.EnsureFolder(context.Background(), "Mine")
	assert.ErrorIs(t, err, backup.ErrRemoteUnavailable)
}

func TestList_readsEveryPageSkipsStrangersAndSortsNewestFirst(t *testing.T) {
	// Given two pages holding backups, a file with a hostile name and a duplicate
	older := driveFile("athena-backup-20261201-000000.zip", "abc")
	older["appProperties"].(map[string]string)["createdAt"] = "2026-12-01T00:00:00Z"
	client, _, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if isFolderCheck(r) {
			writeJSON(t, w, http.StatusOK, map[string]any{"id": "folder-1"})
			return
		}
		if r.URL.Query().Get("pageToken") == "" {
			assert.Contains(t, r.URL.Query().Get("q"), "'folder-1' in parents")
			writeJSON(t, w, http.StatusOK, map[string]any{"nextPageToken": "p2", "files": []any{older, driveFile("../../evil.zip", "x")}})
			return
		}
		assert.Equal(t, "p2", r.URL.Query().Get("pageToken"))
		writeJSON(t, w, http.StatusOK, map[string]any{"files": []any{driveFile(backupName, "0123456789"), driveFile(backupName, "zz")}})
	})

	// When listing
	infos, err := client.List(context.Background(), "folder-1")

	// Then only the backups come back, newest first and once each
	require.NoError(t, err)
	require.Len(t, infos, 2)
	assert.Equal(t, backupInfo, infos[0])
	assert.Equal(t, "athena-backup-20261201-000000.zip", infos[1].Name)
}

func TestFolder_missingOrInTheTrash(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"missing": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
		"trashed": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"id":"folder-1","trashed":true}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			// Given a folder the user removed
			client, _, _ := newTestClient(t, handler)

			// When using it, then it is reported and nothing is created
			_, err := client.List(context.Background(), "folder-1")
			assert.ErrorIs(t, err, backup.ErrFolderMissing)
			err = client.Upload(context.Background(), "folder-1", backupInfo, strings.NewReader("0123456789"))
			assert.ErrorIs(t, err, backup.ErrFolderMissing)
		})
	}
	// and an unset folder needs no request
	client, _, _ := newTestClient(t, func(http.ResponseWriter, *http.Request) { t.Error("request sent") })
	_, err := client.List(context.Background(), "")
	assert.ErrorIs(t, err, backup.ErrFolderMissing)
}

// uploadServer is a Drive that stores one resumable upload.
type uploadServer struct {
	t        *testing.T
	url      string
	existing []any
	metadata map[string]any
	stored   bytes.Buffer
	// fault may answer a chunk request instead of the server.
	fault    func(w http.ResponseWriter, r *http.Request, chunk int) bool
	chunks   int
	location string
	sha      string
	trashed  bool
}

func (s *uploadServer) handle(w http.ResponseWriter, r *http.Request) {
	switch {
	case isFolderCheck(r):
		writeJSON(s.t, w, http.StatusOK, map[string]any{"id": "folder-1"})
	case r.Method == http.MethodGet:
		writeJSON(s.t, w, http.StatusOK, map[string]any{"files": s.existing})
	case r.Method == http.MethodPatch:
		s.trashed = true
		writeJSON(s.t, w, http.StatusOK, map[string]any{"id": "file-1"})
	case r.Method == http.MethodPost:
		assert.Equal(s.t, "resumable", r.URL.Query().Get("uploadType"))
		assert.NoError(s.t, json.NewDecoder(r.Body).Decode(&s.metadata))
		location := s.location
		if location == "" {
			location = s.url + "/upload/session"
		}
		w.Header().Set("Location", location)
	default:
		s.putChunk(w, r)
	}
}

func (s *uploadServer) putChunk(w http.ResponseWriter, r *http.Request) {
	contentRange := r.Header.Get("Content-Range")
	body, err := io.ReadAll(r.Body)
	assert.NoError(s.t, err)
	if !strings.HasPrefix(contentRange, "bytes */") {
		s.chunks++
		if s.fault != nil && s.fault(w, r, s.chunks) {
			return
		}
		var start, end, total int
		_, err := fmt.Sscanf(contentRange, "bytes %d-%d/%d", &start, &end, &total)
		assert.NoError(s.t, err)
		assert.Equal(s.t, s.stored.Len(), start)
		assert.Len(s.t, body, end-start+1)
		s.stored.Write(body)
	}
	if s.stored.Len() == 10 {
		sha := s.sha
		if sha == "" {
			sha = shaOf(s.stored.String())
		}
		writeJSON(s.t, w, http.StatusOK, map[string]any{"id": "file-1", "sha256Checksum": sha})
		return
	}
	if s.stored.Len() > 0 {
		w.Header().Set("Range", fmt.Sprintf("bytes=0-%d", s.stored.Len()-1))
	}
	w.WriteHeader(http.StatusPermanentRedirect)
}

func newUploadServer(t *testing.T) (*Client, *uploadServer) {
	t.Helper()
	s := &uploadServer{t: t}
	client, _, server := newTestClient(t, s.handle)
	s.url = server.URL
	return client, s
}

func upload(client *Client) error {
	return client.Upload(context.Background(), "folder-1", backupInfo, strings.NewReader("0123456789"))
}

func TestUpload_sendsChunksWithTheMetadataOfTheBackup(t *testing.T) {
	// Given an empty folder
	client, server := newUploadServer(t)

	// When uploading
	require.NoError(t, upload(client))

	// Then the content arrived in chunks of the configured size
	assert.Equal(t, "0123456789", server.stored.String())
	assert.Equal(t, 3, server.chunks)
	assert.Equal(t, backupName, server.metadata["name"])
	assert.Equal(t, []any{"folder-1"}, server.metadata["parents"])
	assert.Equal(t, map[string]any{"appVersion": "1.2.3", "schemaVersion": "42", "formatVersion": "1", "createdAt": "2026-12-15T10:20:30Z"},
		server.metadata["appProperties"])
}

func TestUpload_resumesAfterATransientFailure(t *testing.T) {
	for name, fault := range map[string]func(w http.ResponseWriter, s *uploadServer){
		"server error": func(w http.ResponseWriter, _ *uploadServer) { w.WriteHeader(http.StatusBadGateway) },
		"too many":     func(w http.ResponseWriter, _ *uploadServer) { w.WriteHeader(http.StatusTooManyRequests) },
		"connection lost after a partial write": func(_ http.ResponseWriter, s *uploadServer) {
			s.stored.WriteString("45")
			panic(http.ErrAbortHandler)
		},
	} {
		t.Run(name, func(t *testing.T) {
			// Given a second chunk that fails once
			client, server := newUploadServer(t)
			server.fault = func(w http.ResponseWriter, _ *http.Request, chunk int) bool {
				if chunk != 2 {
					return false
				}
				fault(w, server)
				return true
			}

			// When uploading, then it goes on from what the server has
			require.NoError(t, upload(client))
			assert.Equal(t, "0123456789", server.stored.String())
		})
	}
}

func TestUpload_givesUpWhenTheFailureLasts(t *testing.T) {
	// Given a Drive that never takes a chunk
	client, server := newUploadServer(t)
	server.fault = func(w http.ResponseWriter, _ *http.Request, _ int) bool {
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	}

	// When uploading, then it fails after a bounded number of tries
	assert.ErrorIs(t, upload(client), backup.ErrRemoteUnavailable)
	assert.Equal(t, maxAttempts, server.chunks)
}

func TestUpload_givesUpWhenDriveNeverAdvances(t *testing.T) {
	// Given a Drive that answers every chunk as if it had received nothing
	client, server := newUploadServer(t)
	server.fault = func(w http.ResponseWriter, _ *http.Request, _ int) bool {
		w.WriteHeader(http.StatusPermanentRedirect)
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// When uploading
	err := client.Upload(ctx, "folder-1", backupInfo, strings.NewReader("0123456789"))

	// Then it fails after a bounded number of tries instead of looping
	assert.ErrorIs(t, err, backup.ErrRemoteUnavailable)
	assert.Equal(t, maxAttempts, server.chunks)
}

func TestUpload_doesNotDuplicate(t *testing.T) {
	// Given a folder that already has the backup
	client, server := newUploadServer(t)
	server.existing = []any{driveFile(backupName, "0123456789")}

	// When uploading it again, then nothing is sent
	require.NoError(t, upload(client))
	assert.Nil(t, server.metadata)

	// and another file under the same name is refused
	server.existing = []any{driveFile(backupName, "other")}
	assert.ErrorIs(t, upload(client), backup.ErrRemoteExists)
	assert.Nil(t, server.metadata)

	// and so is one of the same size but another content, such as a corrupt
	// copy that could not be moved to the trash
	server.existing = []any{driveFile(backupName, "9876543210")}
	assert.ErrorIs(t, upload(client), backup.ErrRemoteExists)
	assert.Nil(t, server.metadata)
}

func TestUpload_refusesASessionOnAnotherHost(t *testing.T) {
	// Given an answer that points the upload somewhere else
	client, server := newUploadServer(t)
	stranger := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("token sent away") }))
	defer stranger.Close()
	server.location = stranger.URL + "/session"

	// When uploading, then nothing is sent there
	assert.ErrorIs(t, upload(client), backup.ErrRemoteUnavailable)
}

func TestUpload_trashesACorruptCopy(t *testing.T) {
	// Given a stored copy whose hash differs
	client, server := newUploadServer(t)
	server.sha = shaOf("something else")

	// When uploading, then it is reported and removed
	assert.ErrorIs(t, upload(client), backup.ErrRemoteCorrupt)
	assert.True(t, server.trashed)
}

func TestUpload_failsWhenTheContentIsShorterThanAnnounced(t *testing.T) {
	// Given a file that shrank, when uploading, then it fails
	client, _ := newUploadServer(t)
	err := client.Upload(context.Background(), "folder-1", backupInfo, strings.NewReader("0123"))
	assert.ErrorIs(t, err, io.EOF)
}

func downloadHandler(t *testing.T, file map[string]any, content string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case isFolderCheck(r):
			writeJSON(t, w, http.StatusOK, map[string]any{"id": "folder-1"})
		case r.URL.Query().Get("alt") == "media":
			assert.Equal(t, "/drive/v3/files/file-1", r.URL.Path)
			_, _ = io.WriteString(w, content)
		default:
			writeJSON(t, w, http.StatusOK, map[string]any{"files": []any{file}})
		}
	}
}

func TestDownload(t *testing.T) {
	noHash := driveFile(backupName, "0123456789")
	delete(noHash, "sha256Checksum")
	for name, tc := range map[string]struct {
		file    map[string]any
		content string
		limit   int64
		want    error
	}{
		"intact":           {driveFile(backupName, "0123456789"), "0123456789", 10, nil},
		"altered":          {driveFile(backupName, "0123456789"), "9123456789", 10, backup.ErrRemoteCorrupt},
		"cut":              {driveFile(backupName, "0123456789"), "01234", 10, backup.ErrRemoteCorrupt},
		"more than stated": {driveFile(backupName, "0123456789"), "0123456789ABC", 10, backup.ErrRemoteCorrupt},
		"without a hash":   {noHash, "0123456789", 10, backup.ErrRemoteCorrupt},
		"too large":        {driveFile(backupName, "0123456789"), "0123456789", 9, backup.ErrInvalid},
		"not there":        {driveFile("athena-backup-20200101-000000.zip", "x"), "", 10, backup.ErrNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			// Given a Drive holding that file
			client, _, _ := newTestClient(t, downloadHandler(t, tc.file, tc.content))
			client.maxDownloadBytes = tc.limit
			var dst bytes.Buffer

			// When downloading the backup
			err := client.Download(context.Background(), "folder-1", backupName, &dst)

			// Then only an intact copy passes
			require.ErrorIs(t, err, tc.want)
			if tc.want == nil {
				assert.Equal(t, tc.content, dst.String())
			}
			assert.LessOrEqual(t, dst.Len(), 11)
		})
	}
}

func TestDownload_stopsWhenTheConnectionStalls(t *testing.T) {
	// Given a Drive that stops sending
	release := make(chan struct{})
	inner := downloadHandler(t, driveFile(backupName, "0123456789"), "")
	client, _, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("alt") != "media" {
			inner(w, r)
			return
		}
		_, _ = io.WriteString(w, "012")
		w.(http.Flusher).Flush()
		<-release
	})
	defer close(release)
	client.idleTimeout = 30 * time.Millisecond

	// When downloading, then it gives up
	err := client.Download(context.Background(), "folder-1", backupName, io.Discard)
	assert.ErrorIs(t, err, backup.ErrRemoteUnavailable)
}

func TestTrash_movesTheFileToTheTrash(t *testing.T) {
	// Given a stored backup
	var patched string
	inner := downloadHandler(t, driveFile(backupName, "0123456789"), "")
	client, _, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			body, _ := io.ReadAll(r.Body)
			patched = r.URL.Path + " " + string(body)
			writeJSON(t, w, http.StatusOK, map[string]any{"id": "file-1"})
			return
		}
		assert.Equal(t, http.MethodGet, r.Method)
		inner(w, r)
	})

	// When trashing it
	require.NoError(t, client.Trash(context.Background(), "folder-1", backupName))

	// Then it was only marked, never deleted
	assert.Equal(t, `/drive/v3/files/file-1 {"trashed":true}`, patched)

	// and an unknown one, or a hostile name, is not found
	assert.ErrorIs(t, client.Trash(context.Background(), "folder-1", "athena-backup-20200101-000000.zip"), backup.ErrNotFound)
	assert.ErrorIs(t, client.Trash(context.Background(), "folder-1", "../x"), backup.ErrNotFound)
}

func TestErrors_areTranslatedWithoutTheBody(t *testing.T) {
	reason := func(r string) string {
		return `{"error":{"message":"sentinel-body","errors":[{"reason":"` + r + `"}]}}`
	}
	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
		calls  int
	}{
		"quota":           {403, reason("storageQuotaExceeded"), backup.ErrRemoteQuota, 1},
		"api disabled":    {403, reason("accessNotConfigured"), backup.ErrRemoteAPIDisabled, 1},
		"rate limit":      {403, reason("userRateLimitExceeded"), backup.ErrRemoteUnavailable, maxAttempts},
		"forbidden":       {403, reason("other"), backup.ErrRemoteUnavailable, 1},
		"unauthorized":    {401, reason("authError"), backup.ErrReconnect, 2},
		"server error":    {500, "sentinel-body", backup.ErrRemoteUnavailable, maxAttempts},
		"not json at all": {200, "sentinel-body", backup.ErrRemoteUnavailable, 1},
	} {
		t.Run(name, func(t *testing.T) {
			// Given a Drive that answers that
			calls := 0
			client, _, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})

			// When calling it
			_, err := client.EnsureFolder(context.Background(), "Mine")

			// Then the error is a known one and carries no body
			require.ErrorIs(t, err, tc.want)
			assert.NotContains(t, err.Error(), "sentinel-body")
			assert.Equal(t, tc.calls, calls)
		})
	}
}

func TestClient_refreshesARejectedTokenOnce(t *testing.T) {
	// Given a token Google stopped accepting
	client, tokens, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer token-0" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeJSON(t, w, http.StatusOK, map[string]any{"files": []any{map[string]any{"id": "folder-1"}}})
	})

	// When calling, then a fresh token is used
	_, err := client.EnsureFolder(context.Background(), "Mine")
	require.NoError(t, err)
	assert.Equal(t, 1, tokens.dropped)
}

func TestClient_neverFollowsARedirect(t *testing.T) {
	// Given an answer that redirects to another host
	stranger := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("redirect followed") }))
	defer stranger.Close()
	client, _, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, stranger.URL, http.StatusFound)
	})

	// When calling, then it fails there
	_, err := client.EnsureFolder(context.Background(), "Mine")
	assert.ErrorIs(t, err, backup.ErrRemoteUnavailable)
}

func TestClient_networkErrorsHideTheURLAndCancellationIsKept(t *testing.T) {
	// Given a Drive that is unreachable
	client, _, server := newTestClient(t, func(http.ResponseWriter, *http.Request) {})
	server.Close()

	// When calling it
	_, err := client.EnsureFolder(context.Background(), "secret-name")

	// Then the error has no URL
	require.ErrorIs(t, err, backup.ErrRemoteUnavailable)
	assert.NotContains(t, err.Error(), "secret-name")
	assert.NotContains(t, err.Error(), url.QueryEscape("secret-name"))

	// and a cancelled call says it was cancelled
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = client.EnsureFolder(ctx, "Mine")
	assert.ErrorIs(t, err, context.Canceled)
}
