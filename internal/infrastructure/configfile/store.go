// Package configfile provides the local file-backed implementation of
// config.Store: a YAML file at ~/.athena/config.yaml (path chosen by the
// caller, not this package — see internal/infrastructure/athenahome).
package configfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/santaniello/athena/internal/domain/config"
)

// Store is a file-backed implementation of config.Store.
type Store struct {
	path string
}

// NewStore creates a Store that reads and writes the config at path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

type configFile struct {
	OpenRouterKey string          `yaml:"openrouter_key"`
	Models        modelsFile      `yaml:"models,omitempty"`
	PassScore     int             `yaml:"pass_score,omitempty"`
	Logging       loggingFile     `yaml:"logging,omitempty"`
	GoogleDrive   googleDriveFile `yaml:"google_drive,omitempty"`
}

// loadFile is configFile as read: the logging section stays a raw node so a
// wrong value in it defaults that key instead of failing the whole load.
type loadFile struct {
	OpenRouterKey string          `yaml:"openrouter_key"`
	Models        modelsFile      `yaml:"models,omitempty"`
	PassScore     int             `yaml:"pass_score,omitempty"`
	Logging       yaml.Node       `yaml:"logging,omitempty"`
	GoogleDrive   googleDriveFile `yaml:"google_drive,omitempty"`
}

// googleDriveFile is the optional google_drive section. It has no credential
// field on purpose: those live in the keychain.
type googleDriveFile struct {
	Connected  bool   `yaml:"connected,omitempty"`
	Enabled    bool   `yaml:"enabled,omitempty"`
	FolderName string `yaml:"folder_name,omitempty"`
	FolderID   string `yaml:"folder_id,omitempty"`
}

// loggingFile is the optional logging section; every key is optional and a
// zero one is omitted when writing.
type loggingFile struct {
	Level                string `yaml:"level,omitempty"`
	RetentionDays        int    `yaml:"retention_days,omitempty"`
	MaxTotalSizeMB       int    `yaml:"max_total_size_mb,omitempty"`
	MaxFileSizeMB        int    `yaml:"max_file_size_mb,omitempty"`
	SlowOperationSeconds int    `yaml:"slow_operation_seconds,omitempty"`
	DBWaitWarnSeconds    int    `yaml:"db_wait_warn_seconds,omitempty"`
	DBWaitTimeoutSeconds int    `yaml:"db_wait_timeout_seconds,omitempty"`
}

// modelsFile is the optional models section; every key is optional and an
// empty one is omitted when writing.
type modelsFile struct {
	Study               string `yaml:"study,omitempty"`
	ConversationSummary string `yaml:"conversation_summary,omitempty"`
	QueryEnrichment     string `yaml:"query_enrichment,omitempty"`
	NoteFormatting      string `yaml:"note_formatting,omitempty"`
	ArchitectureLab     string `yaml:"architecture_lab,omitempty"`
	Quiz                string `yaml:"quiz,omitempty"`
	MindMap             string `yaml:"mind_map,omitempty"`
	Embedding           string `yaml:"embedding,omitempty"`
}

// Save writes the config to disk with owner-only permissions, creating the
// parent directory if it does not exist.
func (s *Store) Save(cfg config.Config) error {
	data, err := yaml.Marshal(configFile{
		OpenRouterKey: cfg.OpenRouterKey,
		Models: modelsFile{
			Study:               cfg.Models.Study,
			ConversationSummary: cfg.Models.ConversationSummary,
			QueryEnrichment:     cfg.Models.QueryEnrichment,
			NoteFormatting:      cfg.Models.NoteFormatting,
			ArchitectureLab:     cfg.Models.ArchitectureLab,
			Quiz:                cfg.Models.Quiz,
			MindMap:             cfg.Models.MindMap,
			Embedding:           cfg.Models.Embedding,
		},
		PassScore: cfg.PassScore,
		Logging: loggingFile{
			Level:                cfg.Logging.Level,
			RetentionDays:        cfg.Logging.RetentionDays,
			MaxTotalSizeMB:       cfg.Logging.MaxTotalSizeMB,
			MaxFileSizeMB:        cfg.Logging.MaxFileSizeMB,
			SlowOperationSeconds: cfg.Logging.SlowOperationSeconds,
			DBWaitWarnSeconds:    cfg.Logging.DBWaitWarnSeconds,
			DBWaitTimeoutSeconds: cfg.Logging.DBWaitTimeoutSeconds,
		},
		GoogleDrive: googleDriveFile(cfg.GoogleDrive),
	})
	if err != nil {
		return fmt.Errorf("configfile: encoding config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("configfile: creating config directory: %w", err)
	}
	if err := writeFileAtomic(s.path, data); err != nil {
		return fmt.Errorf("configfile: writing config file: %w", err)
	}
	return nil
}

// createTemp creates writeFileAtomic's temporary file; tests replace it to
// make the write fail.
var createTemp = os.CreateTemp

// writeFileAtomic writes data to a temporary owner-only file next to path and
// renames it over path only once it is complete, so a failed write leaves the
// previous file as it was instead of truncated.
func writeFileAtomic(path string, data []byte) (err error) {
	tmp, err := createTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, removeIfPresent(tmp.Name()))
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Sync(); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// removeIfPresent deletes path; a path that is already gone is not an error.
func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Load reads the config from disk.
func (s *Store) Load() (config.Config, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return config.Config{}, fmt.Errorf("configfile: reading config file: %w", err)
	}
	var file loadFile
	if err := yaml.Unmarshal(data, &file); err != nil {
		return config.Config{}, fmt.Errorf("configfile: decoding config file: %w", err)
	}
	return config.Config{
		OpenRouterKey: file.OpenRouterKey,
		Models: config.ModelSettings{
			Study:               file.Models.Study,
			ConversationSummary: file.Models.ConversationSummary,
			QueryEnrichment:     file.Models.QueryEnrichment,
			NoteFormatting:      file.Models.NoteFormatting,
			ArchitectureLab:     file.Models.ArchitectureLab,
			Quiz:                file.Models.Quiz,
			MindMap:             file.Models.MindMap,
			Embedding:           file.Models.Embedding,
		},
		PassScore:   file.PassScore,
		Logging:     decodeLogging(&file.Logging),
		GoogleDrive: config.GoogleDrive(file.GoogleDrive),
	}, nil
}

// decodeLogging reads the logging section one key at a time, so a value of
// the wrong type (retention_days: 7d) only makes that key take its default
// and is reported in InvalidKeys. A section that is not a mapping is
// reported as a whole.
func decodeLogging(node *yaml.Node) config.Logging {
	if node.IsZero() || node.Tag == "!!null" {
		return config.Logging{}
	}
	var raw map[string]yaml.Node
	if err := node.Decode(&raw); err != nil {
		return config.Logging{InvalidKeys: []string{"(section)"}}
	}
	var logging config.Logging
	targets := map[string]any{
		"level":                   &logging.Level,
		"retention_days":          &logging.RetentionDays,
		"max_total_size_mb":       &logging.MaxTotalSizeMB,
		"max_file_size_mb":        &logging.MaxFileSizeMB,
		"slow_operation_seconds":  &logging.SlowOperationSeconds,
		"db_wait_warn_seconds":    &logging.DBWaitWarnSeconds,
		"db_wait_timeout_seconds": &logging.DBWaitTimeoutSeconds,
	}
	for key, value := range raw {
		target, known := targets[key]
		if !known {
			continue
		}
		if err := value.Decode(target); err != nil {
			logging.InvalidKeys = append(logging.InvalidKeys, key)
		}
	}
	sort.Strings(logging.InvalidKeys)
	return logging
}
