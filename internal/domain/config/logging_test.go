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
