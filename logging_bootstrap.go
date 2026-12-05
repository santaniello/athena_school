package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"runtime/debug"
	"sync"
	"time"

	domainconfig "github.com/santaniello/athena/internal/domain/config"
	"github.com/santaniello/athena/internal/infrastructure/logging"
)

const (
	bytesPerMB     = 1 << 20
	unknownVersion = "dev"
)

// toLoggingConfig maps the effective config settings to the logging package's
// Config. It lives here so the domain never imports infrastructure.
func toLoggingConfig(effective domainconfig.EffectiveLogging) logging.Config {
	return logging.Config{
		Level:         parseLogLevel(effective.Level),
		RetentionDays: effective.RetentionDays,
		MaxTotalSize:  int64(effective.MaxTotalSizeMB) * bytesPerMB,
		MaxFileSize:   int64(effective.MaxFileSizeMB) * bytesPerMB,
	}
}

func parseLogLevel(name string) slog.Level {
	switch name {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// buildVersion returns the module version stamped into the binary, or "dev"
// when it is not available (go run, wails dev).
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return unknownVersion
	}
	return info.Main.Version
}

// appLifecycle owns the application logger and its shutdown. Shutdown is safe
// to call from several places (Wails OnShutdown, a defer, fatal exits).
type appLifecycle struct {
	root   *slog.Logger
	log    *slog.Logger
	closer io.Closer
	once   sync.Once

	mu        sync.Mutex
	resources []func()
}

func newAppLifecycle(logsDir string, effective domainconfig.EffectiveLogging) *appLifecycle {
	root, closer := logging.New(logsDir, toLoggingConfig(effective), time.Now)
	return &appLifecycle{root: root, log: logging.Module(root, "application"), closer: closer}
}

// module returns a logger scoped to the named module.
func (a *appLifecycle) module(name string) *slog.Logger {
	return logging.Module(a.root, name)
}

// CloseOnShutdown registers a resource to release on Shutdown, before the log
// file is closed, so errors from releasing it still reach the log. Resources
// are released in reverse order of registration, like defers.
func (a *appLifecycle) CloseOnShutdown(release func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.resources = append(a.resources, release)
}

// Shutdown releases the registered resources, records the shutting down event
// and closes the log file, all once.
func (a *appLifecycle) Shutdown() {
	a.once.Do(func() {
		a.mu.Lock()
		resources := a.resources
		a.resources = nil
		a.mu.Unlock()
		for i := len(resources) - 1; i >= 0; i-- {
			resources[i]()
		}
		a.log.Info("Athena shutting down")
		if err := a.closer.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "athena: closing log file: %v\n", err)
		}
	})
}

// Fatal records the error, shuts the logger down and exits with status 1.
func (a *appLifecycle) Fatal(msg string, err error) {
	a.log.Error(msg, "error", err)
	fmt.Fprintf(os.Stderr, "athena: %s: %v\n", msg, err)
	a.Shutdown()
	os.Exit(1)
}

// failBeforeLogger reports a startup failure that happens before the logger
// exists, on stderr only.
func failBeforeLogger(msg string, err error) {
	fmt.Fprintf(os.Stderr, "athena: %s: %v\n", msg, err)
	os.Exit(1)
}

// logConfigLoaded records the config outcome and, once, a WARN for an invalid
// logging level and for each corrected logging value. A missing config file is the normal first run, not a warning.
func logConfigLoaded(appLog *slog.Logger, effective domainconfig.EffectiveLogging, loadErr error) {
	switch {
	case loadErr == nil:
		appLog.Info("Config loaded")
	case errors.Is(loadErr, fs.ErrNotExist):
		appLog.Info("Config not found, using defaults")
	default:
		appLog.Warn("Config could not be loaded, using defaults", "error", loadErr)
	}
	if effective.InvalidLevel {
		appLog.Warn("Invalid logging level, using INFO", "configured_level", effective.RawLevel)
	}
	for _, correction := range effective.Corrections {
		appLog.Warn("Invalid logging setting", "correction", correction)
	}
}
