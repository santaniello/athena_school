package googledrive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/santaniello/athena/internal/domain/backup"
)

// Upload stores a backup in the folder with a resumable upload and verifies
// the stored copy.
func (c *Client) Upload(ctx context.Context, folderID string, info backup.Info, content io.Reader) error {
	existing, err := c.find(ctx, folderID, info.Name)
	if err == nil {
		return checkSame(existing, info, content)
	}
	if !errors.Is(err, backup.ErrNotFound) {
		return err
	}
	session, err := c.startUpload(ctx, folderID, info)
	if err != nil {
		return err
	}
	hash := sha256.New()
	stored, err := c.sendContent(ctx, session, info.SizeBytes, io.TeeReader(content, hash))
	if err != nil {
		return err
	}
	if stored.SHA256 != hex.EncodeToString(hash.Sum(nil)) {
		return errors.Join(backup.ErrRemoteCorrupt, c.trashFile(ctx, stored.ID))
	}
	return nil
}

// checkSame accepts a copy that is already in Drive only when it has the very
// same content. A corrupt one that could not be moved to the trash has the
// same size, and must not pass for a good copy.
func checkSame(existing driveFileResource, info backup.Info, content io.Reader) error {
	if existing.Size != info.SizeBytes {
		return backup.ErrRemoteExists
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, content); err != nil {
		return fmt.Errorf("googledrive: reading the backup: %w", err)
	}
	if existing.SHA256 != hex.EncodeToString(hash.Sum(nil)) {
		return backup.ErrRemoteExists
	}
	return nil
}

// startUpload opens an upload session and returns its URL, which must be on
// the API's own host: the access token is sent to it.
func (c *Client) startUpload(ctx context.Context, folderID string, info backup.Info) (string, error) {
	resp, err := c.call(ctx, http.MethodPost, "/upload/drive/v3/files?uploadType=resumable&fields=id,sha256Checksum",
		fileMetadata{
			Name: info.Name, MimeType: backupMimeType, Parents: []string{folderID}, AppProperties: properties(info.Manifest),
		},
		http.Header{
			"X-Upload-Content-Type":   {backupMimeType},
			"X-Upload-Content-Length": {strconv.FormatInt(info.SizeBytes, 10)},
		})
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	base, baseErr := url.Parse(c.baseURL)
	session, sessionErr := url.Parse(resp.Header.Get("Location"))
	if baseErr != nil || sessionErr != nil || session.Scheme != base.Scheme || session.Host != base.Host {
		return "", fmt.Errorf("%w: unexpected upload address", backup.ErrRemoteUnavailable)
	}
	return session.String(), nil
}

// sendContent uploads total bytes chunk by chunk. A chunk that fails is resumed
// from what Drive says it has, until maxAttempts failures in a row.
func (c *Client) sendContent(ctx context.Context, session string, total int64, content io.Reader) (driveFileResource, error) {
	chunk := make([]byte, min(c.chunkSize, total))
	var start int64
	for start < total {
		size := min(int64(len(chunk)), total-start)
		if _, err := io.ReadFull(content, chunk[:size]); err != nil {
			return driveFileResource{}, fmt.Errorf("googledrive: reading the backup: %w", err)
		}
		stored, err := c.sendChunk(ctx, session, start, total, chunk[:size])
		if err != nil {
			return driveFileResource{}, err
		}
		if stored != nil {
			return *stored, nil
		}
		start += size
	}
	return driveFileResource{}, fmt.Errorf("%w: the upload did not finish", backup.ErrRemoteUnavailable)
}

// sendChunk returns the stored file when this was the last chunk. An answer
// that takes nothing of the chunk counts as a failure, or it would loop.
func (c *Client) sendChunk(ctx context.Context, session string, start, total int64, chunk []byte) (*driveFileResource, error) {
	end := start + int64(len(chunk))
	offset := start
	failures := 0
	for {
		next, stored, err := c.putRange(ctx, session, fmt.Sprintf("bytes %d-%d/%d", offset, end-1, total), chunk[offset-start:])
		if errors.Is(err, errTransient) || (err == nil && stored == nil && next == offset) {
			failures++
			if failures == maxAttempts {
				return nil, fmt.Errorf("%w: the upload kept failing", backup.ErrRemoteUnavailable)
			}
			if err := c.pause(ctx, failures); err != nil {
				return nil, err
			}
			next, stored, err = c.putRange(ctx, session, fmt.Sprintf("bytes */%d", total), nil)
			if errors.Is(err, errTransient) {
				continue
			}
		}
		if err != nil || stored != nil {
			return stored, err
		}
		if next == end {
			return nil, nil
		}
		if next < offset || next > end {
			return nil, fmt.Errorf("%w: the upload lost its place", backup.ErrRemoteUnavailable)
		}
		if next > offset {
			failures = 0
		}
		offset = next
	}
}

// errTransient marks a chunk request worth resuming; it never leaves this file.
var errTransient = errors.New("transient upload failure")

// putRange sends a part of the content, or asks for the state of the session
// when there is none. It returns how many bytes Drive has, or the stored file.
func (c *Client) putRange(ctx context.Context, session, contentRange string, part []byte) (int64, *driveFileResource, error) {
	requestCtx, cancel := context.WithTimeout(ctx, chunkRequestTimeout)
	defer cancel()
	resp, err := c.send(requestCtx, http.MethodPut, session, http.Header{"Content-Range": {contentRange}}, part)
	if err != nil {
		if ctx.Err() == nil && (requestCtx.Err() != nil || errors.Is(err, backup.ErrRemoteUnavailable)) {
			return 0, nil, errTransient
		}
		return 0, nil, err
	}
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated:
		defer func() { _ = resp.Body.Close() }()
		var stored driveFileResource
		if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&stored); err != nil {
			return 0, nil, errTransient
		}
		return 0, &stored, nil
	case http.StatusPermanentRedirect: // "Resume Incomplete" in this protocol
		_ = resp.Body.Close()
		return receivedBytes(resp.Header.Get("Range")), nil, nil
	}
	retry, err := translate(resp)
	if retry {
		return 0, nil, errTransient
	}
	if errors.Is(err, backup.ErrNotFound) {
		err = fmt.Errorf("%w: the upload session expired", backup.ErrRemoteUnavailable)
	}
	return 0, nil, err
}

// receivedBytes reads "bytes=0-N"; without a readable header Drive has nothing.
func receivedBytes(header string) int64 {
	last, err := strconv.ParseInt(strings.TrimPrefix(header, "bytes=0-"), 10, 64)
	if err != nil {
		return 0
	}
	return last + 1
}

// Download writes the backup called name to dst. The content must have the size
// and the hash Drive lists for it; dst must be discarded on an error.
func (c *Client) Download(ctx context.Context, folderID, name string, dst io.Writer) error {
	file, err := c.find(ctx, folderID, name)
	if err != nil {
		return err
	}
	if file.Size > c.maxDownloadBytes {
		return fmt.Errorf("%w: it is too large", backup.ErrInvalid)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	resp, err := c.call(ctx, http.MethodGet, filePath(file.ID)+"?alt=media", nil, nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	stalled := time.AfterFunc(c.idleTimeout, func() {
		cancel(fmt.Errorf("%w: the download stalled", backup.ErrRemoteUnavailable))
	})
	defer stalled.Stop()
	hash := sha256.New()
	body := &progressReader{source: io.LimitReader(resp.Body, file.Size+1), onRead: func() { stalled.Reset(c.idleTimeout) }}
	if _, err := io.Copy(io.MultiWriter(dst, hash), body); err != nil {
		if body.err != nil {
			return networkError(ctx, body.err)
		}
		return fmt.Errorf("googledrive: writing the download: %w", err)
	}
	if file.SHA256 == "" || file.SHA256 != hex.EncodeToString(hash.Sum(nil)) {
		return backup.ErrRemoteCorrupt
	}
	return nil
}

// progressReader reports every read, and remembers its own failure to tell it
// from one of the writer.
type progressReader struct {
	source io.Reader
	onRead func()
	err    error
}

func (r *progressReader) Read(p []byte) (int, error) {
	n, err := r.source.Read(p)
	r.onRead()
	if err != nil && !errors.Is(err, io.EOF) {
		r.err = err
	}
	return n, err
}
