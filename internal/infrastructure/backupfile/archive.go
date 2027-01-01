// Package backupfile stores backups as zip files in one directory, normally
// ~/.athena/backups. Every access goes through an os.Root, and names are
// checked with backup.ValidName, so nothing can reach outside the directory.
// See specs/phases/phase-01-desktop-mvp/17-backup.md.
package backupfile

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"time"

	"github.com/santaniello/athena/internal/domain/backup"
	"github.com/santaniello/athena/internal/domain/config"
)

const (
	manifestEntry = "manifest.json"
	settingsEntry = "settings.json"
	databaseEntry = "athena.db"

	stagingPrefix = ".staging-"
	tempPrefix    = ".tmp-"
	openPrefix    = ".open-"
	// downloadPrefix names a backup that is being downloaded to be restored.
	downloadPrefix = ".download-"

	// maxJSONBytes bounds the manifest and settings entries.
	maxJSONBytes = 1 << 20
	// defaultMaxDatabaseBytes bounds the database entry once uncompressed, so
	// a crafted zip cannot fill the disk.
	defaultMaxDatabaseBytes = 8 << 30
)

var errTooLarge = errors.New("entry is larger than allowed")

// Archive is a directory of backup zip files. It implements backup.Archive.
type Archive struct {
	dir              string
	maxDatabaseBytes int64
}

// NewArchive creates an Archive that keeps its backups in dir. The directory
// is created, owner-only, on the first backup.
func NewArchive(dir string) *Archive {
	return &Archive{dir: dir, maxDatabaseBytes: defaultMaxDatabaseBytes}
}

type manifestFile struct {
	FormatVersion int       `json:"formatVersion"`
	AppVersion    string    `json:"appVersion"`
	SchemaVersion int       `json:"schemaVersion"`
	CreatedAt     time.Time `json:"createdAt"`
}

// settingsFile is the settings.json layout. It has no key field, so no
// OpenRouter key can be written to it.
type settingsFile struct {
	Models    modelsFile  `json:"models"`
	PassScore int         `json:"passScore"`
	Logging   loggingFile `json:"logging"`
}

type modelsFile struct {
	Study               string `json:"study"`
	ConversationSummary string `json:"conversationSummary"`
	QueryEnrichment     string `json:"queryEnrichment"`
	NoteFormatting      string `json:"noteFormatting"`
	ArchitectureLab     string `json:"architectureLab"`
	Quiz                string `json:"quiz"`
	MindMap             string `json:"mindMap"`
	Embedding           string `json:"embedding"`
}

type loggingFile struct {
	Level                string `json:"level"`
	RetentionDays        int    `json:"retentionDays"`
	MaxTotalSizeMB       int    `json:"maxTotalSizeMB"`
	MaxFileSizeMB        int    `json:"maxFileSizeMB"`
	SlowOperationSeconds int    `json:"slowOperationSeconds"`
	DBWaitWarnSeconds    int    `json:"dbWaitWarnSeconds"`
	DBWaitTimeoutSeconds int    `json:"dbWaitTimeoutSeconds"`
}

func toSettingsFile(s backup.Settings) settingsFile {
	return settingsFile{
		Models: modelsFile{
			Study:               s.Models.Study,
			ConversationSummary: s.Models.ConversationSummary,
			QueryEnrichment:     s.Models.QueryEnrichment,
			NoteFormatting:      s.Models.NoteFormatting,
			ArchitectureLab:     s.Models.ArchitectureLab,
			Quiz:                s.Models.Quiz,
			MindMap:             s.Models.MindMap,
			Embedding:           s.Models.Embedding,
		},
		PassScore: s.PassScore,
		Logging: loggingFile{
			Level:                s.Logging.Level,
			RetentionDays:        s.Logging.RetentionDays,
			MaxTotalSizeMB:       s.Logging.MaxTotalSizeMB,
			MaxFileSizeMB:        s.Logging.MaxFileSizeMB,
			SlowOperationSeconds: s.Logging.SlowOperationSeconds,
			DBWaitWarnSeconds:    s.Logging.DBWaitWarnSeconds,
			DBWaitTimeoutSeconds: s.Logging.DBWaitTimeoutSeconds,
		},
	}
}

func (f settingsFile) toSettings() backup.Settings {
	return backup.Settings{
		Models: config.ModelSettings{
			Study:               f.Models.Study,
			ConversationSummary: f.Models.ConversationSummary,
			QueryEnrichment:     f.Models.QueryEnrichment,
			NoteFormatting:      f.Models.NoteFormatting,
			ArchitectureLab:     f.Models.ArchitectureLab,
			Quiz:                f.Models.Quiz,
			MindMap:             f.Models.MindMap,
			Embedding:           f.Models.Embedding,
		},
		PassScore: f.PassScore,
		Logging: config.Logging{
			Level:                f.Logging.Level,
			RetentionDays:        f.Logging.RetentionDays,
			MaxTotalSizeMB:       f.Logging.MaxTotalSizeMB,
			MaxFileSizeMB:        f.Logging.MaxFileSizeMB,
			SlowOperationSeconds: f.Logging.SlowOperationSeconds,
			DBWaitWarnSeconds:    f.Logging.DBWaitWarnSeconds,
			DBWaitTimeoutSeconds: f.Logging.DBWaitTimeoutSeconds,
		},
	}
}

// Create stores a backup called name. The database snapshot is written to a
// private staging directory first and the zip is renamed into place only once
// complete, so a failure never leaves a half-written backup.
func (a *Archive) Create(
	ctx context.Context,
	name string,
	manifest backup.Manifest,
	settings backup.Settings,
	writeDatabase func(ctx context.Context, destPath string) error,
) (err error) {
	if !backup.ValidName(name) {
		return fmt.Errorf("%w: %q is not a backup name", backup.ErrInvalid, name)
	}
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return fmt.Errorf("backupfile: creating the backups directory: %w", err)
	}
	root, err := os.OpenRoot(a.dir)
	if err != nil {
		return fmt.Errorf("backupfile: opening the backups directory: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()

	staging := stagingPrefix + name
	if err := root.RemoveAll(staging); err != nil {
		return fmt.Errorf("backupfile: clearing the staging directory: %w", err)
	}
	if err := root.Mkdir(staging, 0o700); err != nil {
		return fmt.Errorf("backupfile: creating the staging directory: %w", err)
	}
	defer func() { err = errors.Join(err, root.RemoveAll(staging)) }()

	if err := writeDatabase(ctx, filepath.Join(a.dir, staging, databaseEntry)); err != nil {
		return fmt.Errorf("backupfile: writing the database snapshot: %w", err)
	}

	temp := tempPrefix + name
	if err := writeZip(root, temp, path.Join(staging, databaseEntry), manifest, settings, a.maxDatabaseBytes); err != nil {
		return errors.Join(err, root.Remove(temp))
	}
	// A hard link fails when the name is taken, where a rename would silently
	// replace the earlier backup.
	if err := root.Link(temp, name); err != nil {
		if errors.Is(err, fs.ErrExist) {
			err = backup.ErrExists
		} else {
			err = fmt.Errorf("backupfile: moving the backup into place: %w", err)
		}
		return errors.Join(err, root.Remove(temp))
	}
	if err := root.Remove(temp); err != nil {
		return fmt.Errorf("backupfile: removing the temporary backup file: %w", err)
	}
	return nil
}

func writeZip(root *os.Root, zipName, databasePath string, manifest backup.Manifest, settings backup.Settings, maxDatabaseBytes int64) (err error) {
	file, err := root.OpenFile(zipName, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("backupfile: creating the backup file: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	writer := zip.NewWriter(file)
	manifest.CreatedAt = manifest.CreatedAt.UTC()
	if err := writeJSONEntry(writer, manifestEntry, manifestFile{
		FormatVersion: manifest.FormatVersion,
		AppVersion:    manifest.AppVersion,
		SchemaVersion: manifest.SchemaVersion,
		CreatedAt:     manifest.CreatedAt,
	}); err != nil {
		return err
	}
	if err := writeJSONEntry(writer, settingsEntry, toSettingsFile(settings)); err != nil {
		return err
	}
	if err := writeDatabaseEntry(root, writer, databasePath, maxDatabaseBytes); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("backupfile: finishing the backup file: %w", err)
	}
	return nil
}

func writeJSONEntry(writer *zip.Writer, name string, value any) error {
	entry, err := writer.Create(name)
	if err != nil {
		return fmt.Errorf("backupfile: adding %s: %w", name, err)
	}
	if err := json.NewEncoder(entry).Encode(value); err != nil {
		return fmt.Errorf("backupfile: writing %s: %w", name, err)
	}
	return nil
}

func writeDatabaseEntry(root *os.Root, writer *zip.Writer, databasePath string, limit int64) (err error) {
	source, err := root.Open(databasePath)
	if err != nil {
		return fmt.Errorf("backupfile: opening the database snapshot: %w", err)
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	entry, err := writer.Create(databaseEntry)
	if err != nil {
		return fmt.Errorf("backupfile: adding %s: %w", databaseEntry, err)
	}
	// The same cap Open applies, so a backup that is stored can be restored.
	if _, err := copyLimited(entry, source, limit); err != nil {
		if errors.Is(err, errTooLarge) {
			return fmt.Errorf("backupfile: the database is larger than the %d bytes a backup can hold", limit)
		}
		return fmt.Errorf("backupfile: writing %s: %w", databaseEntry, err)
	}
	return nil
}

// List returns the readable backups in the directory, newest first. Files
// that are not backups, and zips that cannot be read, are skipped.
func (a *Archive) List() ([]backup.Info, error) {
	root, err := os.OpenRoot(a.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("backupfile: opening the backups directory: %w", err)
	}
	defer func() { _ = root.Close() }()

	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, fmt.Errorf("backupfile: listing the backups directory: %w", err)
	}
	var infos []backup.Info
	for _, entry := range entries {
		if entry.IsDir() || !backup.ValidName(entry.Name()) {
			continue
		}
		info, err := readInfo(root, entry)
		if err != nil {
			continue
		}
		infos = append(infos, info)
	}
	sort.Slice(infos, func(i, j int) bool {
		if !infos[i].Manifest.CreatedAt.Equal(infos[j].Manifest.CreatedAt) {
			return infos[i].Manifest.CreatedAt.After(infos[j].Manifest.CreatedAt)
		}
		return infos[i].Name > infos[j].Name
	})
	return infos, nil
}

func readInfo(root *os.Root, entry fs.DirEntry) (info backup.Info, err error) {
	fileInfo, err := entry.Info()
	if err != nil {
		return backup.Info{}, err
	}
	file, err := root.Open(entry.Name())
	if err != nil {
		return backup.Info{}, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	reader, err := zip.NewReader(file, fileInfo.Size())
	if err != nil {
		return backup.Info{}, err
	}
	manifest, err := readManifest(reader)
	if err != nil {
		return backup.Info{}, err
	}
	return backup.Info{Name: entry.Name(), SizeBytes: fileInfo.Size(), Manifest: manifest}, nil
}

// openZip opens the zip file called name in root; a missing one is ErrNotFound.
func openZip(root *os.Root, name string) (*os.File, *zip.Reader, int64, error) {
	file, err := root.Open(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, 0, backup.ErrNotFound
	}
	if err != nil {
		return nil, nil, 0, fmt.Errorf("backupfile: opening %s: %w", name, err)
	}
	fileInfo, err := file.Stat()
	if err != nil {
		return nil, nil, 0, errors.Join(fmt.Errorf("backupfile: reading %s: %w", name, err), file.Close())
	}
	reader, err := zip.NewReader(file, fileInfo.Size())
	if err != nil {
		return nil, nil, 0, errors.Join(fmt.Errorf("%w: %v", backup.ErrInvalid, err), file.Close())
	}
	return file, reader, fileInfo.Size(), nil
}

// openRoot opens the backups directory to look for name.
func (a *Archive) openRoot(name string) (*os.Root, error) {
	if !backup.ValidName(name) {
		return nil, backup.ErrNotFound
	}
	root, err := os.OpenRoot(a.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, backup.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("backupfile: opening the backups directory: %w", err)
	}
	return root, nil
}

// Read opens the backup file called name as it is stored. The caller must
// close its Content.
func (a *Archive) Read(name string) (stored *backup.Stored, err error) {
	root, err := a.openRoot(name)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	file, reader, size, err := openZip(root, name)
	if err != nil {
		return nil, err
	}
	manifest, err := readManifest(reader)
	if err == nil {
		_, err = file.Seek(0, io.SeekStart)
	}
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return &backup.Stored{Info: backup.Info{Name: name, SizeBytes: size, Manifest: manifest}, Content: file}, nil
}

// Open unpacks the backup called name: its manifest and settings are read and
// its database is extracted to a private temporary directory inside the
// backups directory, which the returned Close removes.
func (a *Archive) Open(name string) (opened *backup.Opened, err error) {
	root, err := a.openRoot(name)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	return a.unpack(root, name)
}

// OpenFrom unpacks the backup that download writes. The file only exists in a
// temporary owner-only file and is removed as soon as it is unpacked, so it
// never becomes a stored backup.
func (a *Archive) OpenFrom(ctx context.Context, download func(ctx context.Context, dst io.Writer) error) (opened *backup.Opened, err error) {
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return nil, fmt.Errorf("backupfile: creating the backups directory: %w", err)
	}
	root, err := os.OpenRoot(a.dir)
	if err != nil {
		return nil, fmt.Errorf("backupfile: opening the backups directory: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	suffix, err := randomSuffix()
	if err != nil {
		return nil, err
	}
	temp := downloadPrefix + suffix
	defer func() { err = errors.Join(err, root.RemoveAll(temp)) }()
	if err := writeDownload(ctx, root, temp, download); err != nil {
		return nil, err
	}
	return a.unpack(root, temp)
}

func writeDownload(ctx context.Context, root *os.Root, name string, download func(ctx context.Context, dst io.Writer) error) (err error) {
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("backupfile: creating the download: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return download(ctx, file)
}

func (a *Archive) unpack(root *os.Root, name string) (opened *backup.Opened, err error) {
	file, reader, _, err := openZip(root, name)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	manifest, err := readManifest(reader)
	if err != nil {
		return nil, err
	}
	settings, err := readSettings(reader)
	if err != nil {
		return nil, err
	}
	return a.extractDatabase(root, reader, manifest, settings)
}

func (a *Archive) extractDatabase(
	root *os.Root, reader *zip.Reader, manifest backup.Manifest, settings backup.Settings,
) (*backup.Opened, error) {
	entry, err := findEntry(reader, databaseEntry)
	if err != nil {
		return nil, err
	}
	suffix, err := randomSuffix()
	if err != nil {
		return nil, err
	}
	temp := openPrefix + suffix
	if err := root.Mkdir(temp, 0o700); err != nil {
		return nil, fmt.Errorf("backupfile: creating the extraction directory: %w", err)
	}
	if err := extract(root, entry, path.Join(temp, databaseEntry), a.maxDatabaseBytes); err != nil {
		return nil, errors.Join(err, root.RemoveAll(temp))
	}
	tempDir := filepath.Join(a.dir, temp)
	return &backup.Opened{
		Contents: backup.Contents{
			Manifest: manifest,
			Settings: settings,
			DBPath:   filepath.Join(tempDir, databaseEntry),
		},
		Close: func() error { return os.RemoveAll(tempDir) },
	}, nil
}

func extract(root *os.Root, entry *zip.File, destPath string, limit int64) (err error) {
	source, err := entry.Open()
	if err != nil {
		return fmt.Errorf("%w: %v", backup.ErrInvalid, err)
	}
	defer func() { _ = source.Close() }()
	dest, err := root.OpenFile(destPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("backupfile: creating the extracted database: %w", err)
	}
	defer func() { err = errors.Join(err, dest.Close()) }()
	if _, err := copyLimited(dest, source, limit); err != nil {
		if errors.Is(err, errTooLarge) {
			return fmt.Errorf("%w: %s is too large", backup.ErrInvalid, databaseEntry)
		}
		return fmt.Errorf("%w: reading %s: %v", backup.ErrInvalid, databaseEntry, err)
	}
	return nil
}

// copyLimited copies src to dst and fails with errTooLarge when src holds
// more than limit bytes.
func copyLimited(dst io.Writer, src io.Reader, limit int64) (int64, error) {
	written, err := io.Copy(dst, io.LimitReader(src, limit+1))
	if err != nil {
		return written, err
	}
	if written > limit {
		return written, errTooLarge
	}
	return written, nil
}

func findEntry(reader *zip.Reader, name string) (*zip.File, error) {
	for _, file := range reader.File {
		if file.Name == name {
			return file, nil
		}
	}
	return nil, fmt.Errorf("%w: %s is missing", backup.ErrInvalid, name)
}

func readJSONEntry(reader *zip.Reader, name string, target any) error {
	entry, err := findEntry(reader, name)
	if err != nil {
		return err
	}
	source, err := entry.Open()
	if err != nil {
		return fmt.Errorf("%w: %v", backup.ErrInvalid, err)
	}
	defer func() { _ = source.Close() }()
	data, err := io.ReadAll(io.LimitReader(source, maxJSONBytes+1))
	if err != nil {
		return fmt.Errorf("%w: reading %s: %v", backup.ErrInvalid, name, err)
	}
	if len(data) > maxJSONBytes {
		return fmt.Errorf("%w: %s is too large", backup.ErrInvalid, name)
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("%w: %s: %v", backup.ErrInvalid, name, err)
	}
	return nil
}

func readManifest(reader *zip.Reader) (backup.Manifest, error) {
	var file manifestFile
	if err := readJSONEntry(reader, manifestEntry, &file); err != nil {
		return backup.Manifest{}, err
	}
	return backup.Manifest{
		FormatVersion: file.FormatVersion,
		AppVersion:    file.AppVersion,
		SchemaVersion: file.SchemaVersion,
		CreatedAt:     file.CreatedAt,
	}, nil
}

func readSettings(reader *zip.Reader) (backup.Settings, error) {
	var file settingsFile
	if err := readJSONEntry(reader, settingsEntry, &file); err != nil {
		return backup.Settings{}, err
	}
	return file.toSettings(), nil
}

func randomSuffix() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("backupfile: generating a temporary name: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// Delete removes the backup called name.
func (a *Archive) Delete(name string) (err error) {
	if !backup.ValidName(name) {
		return backup.ErrNotFound
	}
	root, err := os.OpenRoot(a.dir)
	if errors.Is(err, os.ErrNotExist) {
		return backup.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("backupfile: opening the backups directory: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if err := root.Remove(name); errors.Is(err, os.ErrNotExist) {
		return backup.ErrNotFound
	} else if err != nil {
		return fmt.Errorf("backupfile: deleting %s: %w", name, err)
	}
	return nil
}
