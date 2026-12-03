package config

import "strings"

const (
	defaultLogLevel             = "INFO"
	defaultLogRetentionDays     = 7
	defaultLogMaxTotalSizeMB    = 100
	defaultLogMaxFileSizeMB     = 20
	defaultSlowOperationSeconds = 30
	defaultDBWaitWarnSeconds    = 5
	defaultDBWaitTimeoutSeconds = 30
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
}

// Effective returns the values to use, replacing missing, zero, negative or
// invalid settings with their defaults.
func (l Logging) Effective() EffectiveLogging {
	level, invalid := effectiveLevel(l.Level)
	return EffectiveLogging{
		Level:                level,
		InvalidLevel:         invalid,
		RawLevel:             strings.TrimSpace(l.Level),
		RetentionDays:        positiveOr(l.RetentionDays, defaultLogRetentionDays),
		MaxTotalSizeMB:       positiveOr(l.MaxTotalSizeMB, defaultLogMaxTotalSizeMB),
		MaxFileSizeMB:        positiveOr(l.MaxFileSizeMB, defaultLogMaxFileSizeMB),
		SlowOperationSeconds: positiveOr(l.SlowOperationSeconds, defaultSlowOperationSeconds),
		DBWaitWarnSeconds:    positiveOr(l.DBWaitWarnSeconds, defaultDBWaitWarnSeconds),
		DBWaitTimeoutSeconds: positiveOr(l.DBWaitTimeoutSeconds, defaultDBWaitTimeoutSeconds),
	}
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
