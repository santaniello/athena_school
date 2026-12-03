package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
	"time"
)

const defaultModule = "app"

// New creates the file-backed root logger writing to a new file inside logsDir. The caller owns
// the returned closer. Failures never abort: the logger falls back to stderr.
func New(logsDir string, cfg Config, now func() time.Time) (*slog.Logger, io.Closer) {
	return newLogger(logsDir, cfg, now, os.Stderr)
}

// Module returns a logger tagged with the given module name.
func Module(root *slog.Logger, name string) *slog.Logger {
	return root.With("module", name)
}

func newLogger(logsDir string, cfg Config, now func() time.Time, stderr io.Writer) (*slog.Logger, io.Closer) {
	cfg = cfg.withDefaults()
	w := newFileWriter(logsDir, cfg, now, stderr)
	inner := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: cfg.Level, ReplaceAttr: replaceAttr})
	return slog.New(&moduleHandler{inner: inner}), w
}

// moduleHandler guarantees every event carries a module: events from a logger that was not
// tagged through Module get the default one.
type moduleHandler struct {
	inner     slog.Handler
	hasModule bool
}

func (h *moduleHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.inner.Enabled(ctx, l)
}

func (h *moduleHandler) Handle(ctx context.Context, r slog.Record) error {
	if !h.hasModule && !recordHasModule(r) {
		r = r.Clone()
		r.AddAttrs(slog.String("module", defaultModule))
	}
	return h.inner.Handle(ctx, r)
}

func recordHasModule(r slog.Record) bool {
	found := false
	r.Attrs(func(a slog.Attr) bool {
		found = a.Key == "module"
		return !found
	})
	return found
}

func (h *moduleHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	has := h.hasModule
	for _, a := range attrs {
		if a.Key == "module" {
			has = true
		}
	}
	return &moduleHandler{inner: h.inner.WithAttrs(attrs), hasModule: has}
}

// WithGroup binds the default module at the root before opening the group, otherwise the
// attribute would be nested as <group>.module.
func (h *moduleHandler) WithGroup(name string) slog.Handler {
	inner := h.inner
	if !h.hasModule {
		inner = inner.WithAttrs([]slog.Attr{slog.String("module", defaultModule)})
	}
	return &moduleHandler{inner: inner.WithGroup(name), hasModule: true}
}
