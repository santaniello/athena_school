// Package oplog holds the logging helpers shared by the application services. It depends on the
// standard library only, so the application layer keeps ADR-001's dependency rule.
package oplog

import "log/slog"

// Safe returns logger, or a logger that discards everything when it is nil. Services built as
// struct literals in tests have no logger; they must never panic on a log call.
func Safe(logger *slog.Logger) *slog.Logger {
	if logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return logger
}
