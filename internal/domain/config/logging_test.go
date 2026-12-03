package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLogging_Effective_appliesDefaultsWhenEmpty(t *testing.T) {
	// Given an empty logging section
	logging := Logging{}

	// When resolving the effective values
	got := logging.Effective()

	// Then every default applies and nothing is flagged invalid
	assert.Equal(t, EffectiveLogging{
		Level:                "INFO",
		RetentionDays:        7,
		MaxTotalSizeMB:       100,
		MaxFileSizeMB:        20,
		SlowOperationSeconds: 30,
		DBWaitWarnSeconds:    5,
		DBWaitTimeoutSeconds: 30,
	}, got)
}

func TestLogging_Effective_keepsUserValuesAndDefaultsTheRest(t *testing.T) {
	// Given a partial section
	logging := Logging{Level: "debug", RetentionDays: 3, DBWaitWarnSeconds: 2}

	// When resolving
	got := logging.Effective()

	// Then user values are kept (level upper-cased) and the rest defaults
	assert.Equal(t, "DEBUG", got.Level)
	assert.Equal(t, 3, got.RetentionDays)
	assert.Equal(t, 2, got.DBWaitWarnSeconds)
	assert.Equal(t, 100, got.MaxTotalSizeMB)
	assert.Equal(t, 30, got.SlowOperationSeconds)
	assert.False(t, got.InvalidLevel)
}

func TestLogging_Effective_negativeNumbersTakeTheDefault(t *testing.T) {
	// Given negative numbers
	logging := Logging{RetentionDays: -1, MaxTotalSizeMB: -5, MaxFileSizeMB: -1,
		SlowOperationSeconds: -1, DBWaitWarnSeconds: -1, DBWaitTimeoutSeconds: -1}

	// When resolving
	got := logging.Effective()

	// Then the defaults apply
	assert.Equal(t, Logging{}.Effective(), got)
}

func TestLogging_Effective_invalidLevelTakesInfoAndIsFlagged(t *testing.T) {
	// Given an unknown level
	logging := Logging{Level: "LOUD"}

	// When resolving
	got := logging.Effective()

	// Then INFO applies and the invalid level is reported
	assert.Equal(t, "INFO", got.Level)
	assert.True(t, got.InvalidLevel)
	assert.Equal(t, "LOUD", got.RawLevel)
}

func TestLogging_Effective_acceptsEveryValidLevel(t *testing.T) {
	for _, level := range []string{"DEBUG", "INFO", "WARN", "ERROR", " warn "} {
		// Given a valid level in any case
		got := Logging{Level: level}.Effective()

		// Then it is accepted
		assert.False(t, got.InvalidLevel, level)
	}
}

func TestLogging_Effective_invalidKeysTakeTheDefaultAndAreReported(t *testing.T) {
	// Given a section whose retention_days could not be read
	logging := Logging{InvalidKeys: []string{"retention_days"}}

	// When resolving
	got := logging.Effective()

	// Then the default applies and the key is reported
	assert.Equal(t, 7, got.RetentionDays)
	assert.Equal(t, []string{"logging.retention_days could not be read, using the default"}, got.Corrections)
}

func TestLogging_Effective_sizesAboveTheMaximumTakeTheDefault(t *testing.T) {
	// Given sizes above the 1 TiB maximum
	logging := Logging{MaxTotalSizeMB: maxLogSizeMB + 1, MaxFileSizeMB: maxLogSizeMB + 1}

	// When resolving
	got := logging.Effective()

	// Then both take their default and each is reported
	assert.Equal(t, 100, got.MaxTotalSizeMB)
	assert.Equal(t, 20, got.MaxFileSizeMB)
	assert.Len(t, got.Corrections, 2)
}

func TestLogging_Effective_fileSizeAboveTotalIsLoweredToTheTotal(t *testing.T) {
	// Given a file size above the total size
	logging := Logging{MaxTotalSizeMB: 100, MaxFileSizeMB: 500}

	// When resolving
	got := logging.Effective()

	// Then the file size is lowered to the total and reported
	assert.Equal(t, 100, got.MaxFileSizeMB)
	assert.Equal(t, 100, got.MaxTotalSizeMB)
	assert.Len(t, got.Corrections, 1)
}

func TestLogging_Effective_dbWaitWarnNotBelowTimeoutTakesTheDefaults(t *testing.T) {
	// Given a warning that could never fire before the timeout
	logging := Logging{DBWaitWarnSeconds: 60, DBWaitTimeoutSeconds: 30}

	// When resolving
	got := logging.Effective()

	// Then both take their defaults and it is reported
	assert.Equal(t, 5, got.DBWaitWarnSeconds)
	assert.Equal(t, 30, got.DBWaitTimeoutSeconds)
	assert.Len(t, got.Corrections, 1)
}
