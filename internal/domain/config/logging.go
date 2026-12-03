package config

import (
	"fmt"
	"strings"
)

const (
	defaultLogLevel             = "INFO"
	defaultLogRetentionDays     = 7
	defaultLogMaxTotalSizeMB    = 100
	defaultLogMaxFileSizeMB     = 20
	defaultSlowOperationSeconds = 30
	defaultDBWaitWarnSeconds    = 5
	defaultDBWaitTimeoutSeconds = 30

	// maxLogSizeMB bounds the size settings (1 TiB) so converting them to
	// bytes can never overflow; a larger value is invalid and takes the
	// default.
	maxLogSizeMB = 1 << 20
)

// Logging holds the optional logging section of the config file. A zero or
// negative value means "use the default". See
// specs/phases/phase-06-logs/02-config-and-bootstrap.md.
type Logging struct {
	Level                string
	RetentionDays        int
	MaxTotalSizeMB       int
	MaxFileSizeMB        int
	SlowOperationSeconds int
	DBWaitWarnSeconds    int
	DBWaitTimeoutSeconds int
	// InvalidKeys names the keys of the section the config file had but
	// could not read (wrong type); they take their default. It is never
	// written back.
	InvalidKeys []string
}

// EffectiveLogging is Logging after defaulting.
type EffectiveLogging struct {
	// Level is DEBUG, INFO, WARN or ERROR.
	Level string
	// InvalidLevel reports that the configured level was not recognised and
	// INFO was taken; RawLevel holds what the user wrote.
	InvalidLevel         bool
	RawLevel             string
	RetentionDays        int
	MaxTotalSizeMB       int
	MaxFileSizeMB        int
	SlowOperationSeconds int
	DBWaitWarnSeconds    int
	DBWaitTimeoutSeconds int
	// Corrections describes every configured value that was unreadable, out
	// of range or inconsistent with another and was replaced, so the caller
	// can warn about it once at startup.
	Corrections []string
}

// Effective returns the values to use, replacing missing, zero, negative or
// invalid settings with their defaults. A file size above the total size is
// lowered to the total, and a database wait warning not below the timeout
// makes both take their defaults.
func (l Logging) Effective() EffectiveLogging {
	level, invalid := effectiveLevel(l.Level)
	var corrections []string
	for _, key := range l.InvalidKeys {
		corrections = append(corrections, fmt.Sprintf("logging.%s could not be read, using the default", key))
	}
	effective := EffectiveLogging{
		Level:                level,
		InvalidLevel:         invalid,
		RawLevel:             strings.TrimSpace(l.Level),
		RetentionDays:        positiveOr(l.RetentionDays, defaultLogRetentionDays),
		MaxTotalSizeMB:       sizeOr("max_total_size_mb", l.MaxTotalSizeMB, defaultLogMaxTotalSizeMB, &corrections),
		MaxFileSizeMB:        sizeOr("max_file_size_mb", l.MaxFileSizeMB, defaultLogMaxFileSizeMB, &corrections),
		SlowOperationSeconds: positiveOr(l.SlowOperationSeconds, defaultSlowOperationSeconds),
		DBWaitWarnSeconds:    positiveOr(l.DBWaitWarnSeconds, defaultDBWaitWarnSeconds),
		DBWaitTimeoutSeconds: positiveOr(l.DBWaitTimeoutSeconds, defaultDBWaitTimeoutSeconds),
	}
	if effective.MaxFileSizeMB > effective.MaxTotalSizeMB {
		corrections = append(corrections, fmt.Sprintf(
			"logging.max_file_size_mb (%d) is above max_total_size_mb (%d), using %d",
			effective.MaxFileSizeMB, effective.MaxTotalSizeMB, effective.MaxTotalSizeMB))
		effective.MaxFileSizeMB = effective.MaxTotalSizeMB
	}
	if effective.DBWaitWarnSeconds >= effective.DBWaitTimeoutSeconds {
		corrections = append(corrections, fmt.Sprintf(
			"logging.db_wait_warn_seconds (%d) is not below db_wait_timeout_seconds (%d), using the defaults (%d and %d)",
			effective.DBWaitWarnSeconds, effective.DBWaitTimeoutSeconds, defaultDBWaitWarnSeconds, defaultDBWaitTimeoutSeconds))
		effective.DBWaitWarnSeconds = defaultDBWaitWarnSeconds
		effective.DBWaitTimeoutSeconds = defaultDBWaitTimeoutSeconds
	}
	effective.Corrections = corrections
	return effective
}

func effectiveLevel(raw string) (level string, invalid bool) {
	trimmed := strings.ToUpper(strings.TrimSpace(raw))
	switch trimmed {
	case "":
		return defaultLogLevel, false
	case "DEBUG", "INFO", "WARN", "ERROR":
		return trimmed, false
	default:
		return defaultLogLevel, true
	}
}

func positiveOr(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}

// sizeOr is positiveOr for a size in MB, also rejecting a value above
// maxLogSizeMB and recording that correction.
func sizeOr(key string, value, fallback int, corrections *[]string) int {
	if value > maxLogSizeMB {
		*corrections = append(*corrections, fmt.Sprintf(
			"logging.%s (%d) is above the maximum of %d, using the default %d", key, value, maxLogSizeMB, fallback))
		return fallback
	}
	return positiveOr(value, fallback)
}
