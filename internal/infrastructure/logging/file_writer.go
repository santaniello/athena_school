package logging

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// fileWriter is an io.WriteCloser that writes each event with a single Write, rotates by size
// and falls back to stderr on any file failure. It never returns write errors.
type fileWriter struct {
	mu       sync.Mutex
	dir      string
	base     string // athena-<start>
	cfg      Config
	now      func() time.Time
	stderr   io.Writer
	file     *os.File
	name     string
	size     int64
	seq      int
	fallback bool
	closed   bool
}

func newFileWriter(dir string, cfg Config, now func() time.Time, stderr io.Writer) *fileWriter {
	w := &fileWriter{
		dir:    dir,
		base:   "athena-" + now().Format(nameTimeLayout),
		cfg:    cfg,
		now:    now,
		stderr: stderr,
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		w.fail(err)
		return w
	}
	cleanup(dir, "", cfg, now(), stderr)
	if err := w.openNext(); err != nil {
		w.fail(err)
	}
	return w
}

// fail switches to stderr, reporting only once.
func (w *fileWriter) fail(err error) {
	if w.fallback {
		return
	}
	w.fallback = true
	if w.file != nil {
		_ = w.file.Close() // already failing; the original error is what gets reported
		w.file = nil
	}
	// The report is best effort: failing to write to stderr cannot be reported anywhere else.
	_, _ = fmt.Fprintf(w.stderr, "athena logging: file logging disabled, using stderr: %v\n", err)
}

// openNext opens the next free segment of this execution; existing files are never overwritten.
func (w *fileWriter) openNext() error {
	root, err := os.OpenRoot(w.dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // read-only directory handle; nothing to flush
	for {
		w.seq++
		name := w.base + ".log"
		if w.seq > 1 {
			name = fmt.Sprintf("%s_%03d.log", w.base, w.seq)
		}
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		w.file, w.name, w.size = f, name, 0
		return nil
	}
}

func (w *fileWriter) rotate() error {
	if err := w.file.Close(); err != nil {
		w.file = nil
		return err
	}
	w.file = nil
	if err := w.openNext(); err != nil {
		return err
	}
	cleanup(w.dir, w.name, w.cfg, w.now(), w.stderr)
	return nil
}

func (w *fileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return len(p), nil
	}
	if !w.fallback && w.size > 0 && w.size+int64(len(p)) > w.cfg.MaxFileSize {
		if err := w.rotate(); err != nil {
			w.fail(err)
		}
	}
	if !w.fallback {
		n, err := w.file.Write(p)
		w.size += int64(n)
		if err == nil {
			return len(p), nil
		}
		w.fail(err)
	}
	// Last resort: if stderr also fails there is nowhere left to report, and a logging failure
	// must never stop the application (spec 6.1, decision 10).
	_, _ = w.stderr.Write(p)
	return len(p), nil
}

// Close closes the active file; it is idempotent.
func (w *fileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}
