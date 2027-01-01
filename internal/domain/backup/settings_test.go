package backup

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/santaniello/athena/internal/domain/config"
)

func TestSettingsFromConfig_keepsThePreferencesAndDropsTheKey(t *testing.T) {
	// Given a config holding a key and preferences
	cfg := config.Config{
		OpenRouterKey: "sk-or-secret",
		Models:        config.ModelSettings{Study: "model/study", Embedding: "model/embed"},
		PassScore:     70,
		Logging:       config.Logging{Level: "debug", RetentionDays: 7, InvalidKeys: []string{"level"}},
	}

	// When taking the settings to back up
	settings := SettingsFromConfig(cfg)

	// Then the preferences are there; the key has no place in the type and
	// the keys the file failed to read are not carried
	assert.Equal(t, Settings{
		Models:    config.ModelSettings{Study: "model/study", Embedding: "model/embed"},
		PassScore: 70,
		Logging:   config.Logging{Level: "debug", RetentionDays: 7},
	}, settings)
}

func TestSettingsApplyTo_replacesThePreferencesAndKeepsTheCurrentKey(t *testing.T) {
	// Given the current config with its own key and preferences
	current := config.Config{
		OpenRouterKey: "sk-or-current",
		Models:        config.ModelSettings{Study: "old/study"},
		PassScore:     90,
	}
	settings := Settings{
		Models:    config.ModelSettings{Quiz: "new/quiz"},
		PassScore: 60,
		Logging:   config.Logging{Level: "info"},
	}

	// When applying the backed-up settings
	result := settings.ApplyTo(current)

	// Then the preferences come from the backup and the key stays the current one
	assert.Equal(t, config.Config{
		OpenRouterKey: "sk-or-current",
		Models:        config.ModelSettings{Quiz: "new/quiz"},
		PassScore:     60,
		Logging:       config.Logging{Level: "info"},
	}, result)
}

func TestSettings_ApplyTo_keepsTheCurrentGoogleDriveSettings(t *testing.T) {
	// Given a config connected to Google Drive
	drive := config.GoogleDrive{Connected: true, Enabled: true, FolderName: "Mine", FolderID: "f"}

	// When applying the preferences of a backup made elsewhere
	got := Settings{PassScore: 60}.ApplyTo(config.Config{GoogleDrive: drive})

	// Then the connection stays as it was
	assert.Equal(t, drive, got.GoogleDrive)
}
