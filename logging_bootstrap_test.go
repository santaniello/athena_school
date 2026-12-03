package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainconfig "github.com/santaniello/athena/internal/domain/config"
)

func TestToLoggingConfig_mapsLevelAndSizesToBytes(t *testing.T) {
	// Given the effective settings with debug level
	effective := domainconfig.Logging{Level: "DEBUG", RetentionDays: 3, MaxTotalSizeMB: 50, MaxFileSizeMB: 10}.Effective()

	// When mapping them
	got := toLoggingConfig(effective)

	// Then level, retention and sizes (in bytes) carry over
	assert.Equal(t, slog.LevelDebug, got.Level)
	assert.Equal(t, 3, got.RetentionDays)
	assert.Equal(t, int64(50<<20), got.MaxTotalSize)
	assert.Equal(t, int64(10<<20), got.MaxFileSize)
}

func TestParseLogLevel_mapsEveryName(t *testing.T) {
	assert.Equal(t, slog.LevelDebug, parseLogLevel("DEBUG"))
	assert.Equal(t, slog.LevelInfo, parseLogLevel("INFO"))
	assert.Equal(t, slog.LevelWarn, parseLogLevel("WARN"))
	assert.Equal(t, slog.LevelError, parseLogLevel("ERROR"))
}

func TestBuildVersion_neverEmpty(t *testing.T) {
	assert.NotEmpty(t, buildVersion())
}

func readLogLines(t *testing.T, dir string) []string {
	t.Helper()
	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, files, 1)
	data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, files[0].Name())))
	require.NoError(t, err)
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestAppLifecycle_logsLifecycleEventsInTheApplicationModuleAndClosesOnce(t *testing.T) {
	// Given a lifecycle writing to a temp logs directory
	dir := t.TempDir()
	effective := domainconfig.Logging{Level: "LOUD"}.Effective()
	lifecycle := newAppLifecycle(dir, effective)

	// When recording start, config and a double shutdown
	lifecycle.log.Info("Athena starting", "version", "dev")
	logConfigLoaded(lifecycle.log, effective, nil)
	lifecycle.log.Debug("hidden at INFO")
	lifecycle.Shutdown()
	lifecycle.Shutdown()

	// Then the file has the events with module=application, one shutdown, an INFO fallback warning and no debug
	lines := readLogLines(t, dir)
	require.Len(t, lines, 4)
	assert.Contains(t, lines[0], `"msg":"Athena starting"`)
	assert.Contains(t, lines[1], `"msg":"Config loaded"`)
	assert.Contains(t, lines[2], `"msg":"Invalid logging level, using INFO"`)
	assert.Contains(t, lines[3], `"msg":"Athena shutting down"`)
	for _, line := range lines {
		assert.Contains(t, line, `"module":"application"`)
	}
}

func TestLogConfigLoaded_distinguishesMissingFileFromFailure(t *testing.T) {
	// Given a lifecycle at DEBUG level
	dir := t.TempDir()
	effective := domainconfig.Logging{Level: "DEBUG"}.Effective()
	lifecycle := newAppLifecycle(dir, effective)

	// When the config file is missing, then unreadable
	logConfigLoaded(lifecycle.log, effective, fmt.Errorf("wrapped: %w", fs.ErrNotExist))
	logConfigLoaded(lifecycle.log, effective, errors.New("bad yaml"))
	lifecycle.Shutdown()

	// Then the first is INFO and the second a WARN with the error
	lines := readLogLines(t, dir)
	assert.Contains(t, lines[0], `"level":"INFO"`)
	assert.Contains(t, lines[0], "Config not found")
	assert.Contains(t, lines[1], `"level":"WARN"`)
	assert.Contains(t, lines[1], "bad yaml")
}
