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
	// Given every level name and the slog level it stands for
	want := map[string]slog.Level{
		"DEBUG": slog.LevelDebug,
		"INFO":  slog.LevelInfo,
		"WARN":  slog.LevelWarn,
		"ERROR": slog.LevelError,
	}

	for name, level := range want {
		// When parsing the name
		got := parseLogLevel(name)

		// Then it maps to its slog level
		assert.Equal(t, level, got, name)
	}
}

func TestBuildVersion_neverEmpty(t *testing.T) {
	// Given a test binary, which has no stamped module version

	// When reading the build version
	got := buildVersion()

	// Then a version is always reported
	assert.NotEmpty(t, got)
}

func TestToLoggingConfig_hugeSizesNeverOverflow(t *testing.T) {
	// Given sizes far beyond what fits in bytes
	effective := domainconfig.Logging{MaxTotalSizeMB: 9_000_000_000_000, MaxFileSizeMB: 9_000_000_000_000}.Effective()

	// When mapping them
	got := toLoggingConfig(effective)

	// Then the byte budgets stay positive (the defaults)
	assert.Equal(t, int64(100<<20), got.MaxTotalSize)
	assert.Equal(t, int64(20<<20), got.MaxFileSize)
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

	// Then the first is INFO, the second a WARN with the error, and nothing else is logged
	lines := readLogLines(t, dir)
	require.Len(t, lines, 3)
	assert.Contains(t, lines[0], `"level":"INFO"`)
	assert.Contains(t, lines[0], "Config not found")
	assert.Contains(t, lines[1], `"level":"WARN"`)
	assert.Contains(t, lines[1], "bad yaml")
}

func TestLogConfigLoaded_warnsOncePerCorrectedSetting(t *testing.T) {
	// Given settings with an unreadable key and a file size above the total
	dir := t.TempDir()
	effective := domainconfig.Logging{
		MaxTotalSizeMB: 10, MaxFileSizeMB: 50, InvalidKeys: []string{"retention_days"},
	}.Effective()
	lifecycle := newAppLifecycle(dir, effective)

	// When recording the config outcome
	logConfigLoaded(lifecycle.log, effective, nil)
	lifecycle.Shutdown()

	// Then each correction is a WARN of its own
	lines := readLogLines(t, dir)
	require.Len(t, lines, 4)
	assert.Contains(t, lines[1], `"level":"WARN"`)
	assert.Contains(t, lines[1], "logging.retention_days could not be read")
	assert.Contains(t, lines[2], `"level":"WARN"`)
	assert.Contains(t, lines[2], "logging.max_file_size_mb (50)")
}

func TestAppLifecycle_releasesResourcesBeforeClosingTheLogFile(t *testing.T) {
	// Given two resources registered with the lifecycle, the second failing to close
	dir := t.TempDir()
	lifecycle := newAppLifecycle(dir, domainconfig.Logging{}.Effective())
	var released []string
	lifecycle.CloseOnShutdown(func() { released = append(released, "first") })
	lifecycle.CloseOnShutdown(func() {
		released = append(released, "second")
		lifecycle.log.Error("closing database failed", "error", "disk I/O")
	})

	// When shutting down twice (Wails OnShutdown, then the defer)
	lifecycle.Shutdown()
	lifecycle.Shutdown()

	// Then resources are released once in reverse order and their error is logged before shutdown
	assert.Equal(t, []string{"second", "first"}, released)
	lines := readLogLines(t, dir)
	require.Len(t, lines, 2)
	assert.Contains(t, lines[0], "closing database failed")
	assert.Contains(t, lines[1], `"msg":"Athena shutting down"`)
}
