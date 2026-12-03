// Package logging provides centralized, file-only structured logging for Athena.
package logging

import "log/slog"

const (
	defaultRetentionDays = 7
	defaultMaxTotalSize  = 100 << 20
	defaultMaxFileSize   = 20 << 20
)

// Config holds the logging settings. The zero value of each field falls back to its default.
type Config struct {
	Level         slog.Level
	RetentionDays int
	MaxTotalSize  int64 // bytes, whole logs directory
	MaxFileSize   int64 // bytes, one segment
}

// DefaultConfig returns INFO level, 7 days retention, 100 MB total and 20 MB per file.
func DefaultConfig() Config {
	return Config{
		Level:         slog.LevelInfo,
		RetentionDays: defaultRetentionDays,
		MaxTotalSize:  defaultMaxTotalSize,
		MaxFileSize:   defaultMaxFileSize,
	}
}

func (c Config) withDefaults() Config {
	if c.RetentionDays <= 0 {
		c.RetentionDays = defaultRetentionDays
	}
	if c.MaxTotalSize <= 0 {
		c.MaxTotalSize = defaultMaxTotalSize
	}
	if c.MaxFileSize <= 0 {
		c.MaxFileSize = defaultMaxFileSize
	}
	return c
}
