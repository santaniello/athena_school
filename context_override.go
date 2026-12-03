package main

import (
	"log/slog"

	"github.com/santaniello/athena/internal/application/modelcatalog"
	domainllm "github.com/santaniello/athena/internal/domain/llm"
)

// newContextResolver returns the catalog service as-is unless the development
// override is on, in which case every model reports the overridden window.
// An invalid value is logged and ignored, never silently applied. A nil
// logger falls back to slog.Default.
func newContextResolver(catalog *modelcatalog.Service, appLog *slog.Logger) domainllm.ModelContextResolver {
	if appLog == nil {
		appLog = slog.Default()
	}
	length, err := modelcatalog.ParseContextWindowOverride(contextWindowOverrideSetting())
	if err != nil {
		appLog.Warn("ignoring invalid context window override", "env", contextWindowOverrideEnv, "error", err)
		return catalog
	}
	if length == 0 {
		return catalog
	}
	appLog.Warn("context window override is on", "env", contextWindowOverrideEnv, "tokens", length)
	return modelcatalog.NewOverrideResolver(catalog, length)
}
