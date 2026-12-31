package backup

import "github.com/santaniello/athena/internal/domain/config"

// Settings are the preferences of config.yaml a backup carries. It has no
// OpenRouter key field on purpose: the key cannot end up in a backup, nor be
// replaced by a restore.
type Settings struct {
	Models    config.ModelSettings
	PassScore int
	Logging   config.Logging
}

// SettingsFromConfig takes the backed-up preferences out of cfg.
func SettingsFromConfig(cfg config.Config) Settings {
	logging := cfg.Logging
	logging.InvalidKeys = nil
	return Settings{Models: cfg.Models, PassScore: cfg.PassScore, Logging: logging}
}

// ApplyTo returns current with its preferences replaced by the settings.
// Everything the settings do not hold, the OpenRouter key included, stays as
// it is in current.
func (s Settings) ApplyTo(current config.Config) config.Config {
	current.Models = s.Models
	current.PassScore = s.PassScore
	current.Logging = s.Logging
	return current
}
