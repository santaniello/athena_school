// Package configfile provides the local file-backed implementation of
// config.Store: a YAML file at ~/.athena/config.yaml (path chosen by the
// caller, not this package — see internal/infrastructure/athenahome).
package configfile

import (
	"fmt"
	"os"
	"path/filepath"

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
	OpenRouterKey string      `yaml:"openrouter_key"`
	Models        modelsFile  `yaml:"models,omitempty"`
	PassScore     int         `yaml:"pass_score,omitempty"`
	Logging       loggingFile `yaml:"logging,omitempty"`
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
		Logging:   loggingFile(cfg.Logging),
	})
	if err != nil {
		return fmt.Errorf("configfile: encoding config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("configfile: creating config directory: %w", err)
	}
	if err := os.WriteFile(s.path, data, 0o600); err != nil {
		return fmt.Errorf("configfile: writing config file: %w", err)
	}
	return nil
}

// Load reads the config from disk.
func (s *Store) Load() (config.Config, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return config.Config{}, fmt.Errorf("configfile: reading config file: %w", err)
	}
	var file configFile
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
		PassScore: file.PassScore,
		Logging:   config.Logging(file.Logging),
	}, nil
}
