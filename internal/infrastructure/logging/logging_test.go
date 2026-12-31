package logging

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 3, 10, 30, 0, 0, time.Local)

func fixed(t time.Time) func() time.Time { return func() time.Time { return t } }

func readLines(t *testing.T, path string) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("invalid json line %q: %v", sc.Text(), err)
		}
		out = append(out, m)
	}
	return out
}

func closeLogger(t *testing.T, c io.Closer) {
	t.Helper()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func logFiles(t *testing.T, dir string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, "athena-*.log"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestNewCreatesNamedFileWithPermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	root, c := New(dir, DefaultConfig(), fixed(t0))
	Module(root, "chat").Info("hello", "session_id", "s1")
	closeLogger(t, c)

	di, err := os.Stat(dir)
	if err != nil || di.Mode().Perm() != 0o700 {
		t.Fatalf("dir perm: %v %v", di, err)
	}
	path := filepath.Join(dir, "athena-2026-12-03_10-30-00.log")
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("file perm %v", fi.Mode().Perm())
	}
	lines := readLines(t, path)
	if len(lines) != 1 {
		t.Fatalf("lines: %d", len(lines))
	}
	for _, k := range []string{"time", "level", "module", "msg"} {
		if _, ok := lines[0][k]; !ok {
			t.Errorf("missing %s", k)
		}
	}
	if lines[0]["module"] != "chat" {
		t.Errorf("module %v", lines[0]["module"])
	}
	if !strings.ContainsAny(lines[0]["time"].(string), "+-Z") {
		t.Errorf("time without zone")
	}
}

func TestRootLoggerGetsDefaultModuleWithoutDuplicates(t *testing.T) {
	dir := t.TempDir()
	root, c := New(dir, DefaultConfig(), fixed(t0))
	root.Info("a")
	Module(root, "x").Info("b")
	root.WithGroup("g").Info("c", "k", "v")
	root.Info("d", "module", "chat")
	closeLogger(t, c)
	raw := readFile(t, logFiles(t, dir)[0])
	ls := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if strings.Count(ls[0], `"module"`) != 1 || !strings.Contains(ls[0], `"module":"app"`) {
		t.Errorf("root line: %s", ls[0])
	}
	if strings.Count(ls[1], `"module"`) != 1 || !strings.Contains(ls[1], `"module":"x"`) {
		t.Errorf("module line: %s", ls[1])
	}
	if !strings.Contains(ls[2], `"msg":"c","module":"app","g":{"k":"v"}`) {
		t.Errorf("group line: %s", ls[2])
	}
	if strings.Count(ls[3], `"module"`) != 1 || !strings.Contains(ls[3], `"module":"chat"`) {
		t.Errorf("explicit module line: %s", ls[3])
	}
}

func TestSameSecondStartsNeverOverwrite(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 3; i++ {
		root, c := New(dir, DefaultConfig(), fixed(t0))
		root.Info(fmt.Sprint("run", i))
		closeLogger(t, c)
	}
	files := logFiles(t, dir)
	if len(files) != 3 {
		t.Fatalf("files: %v", files)
	}
	for _, n := range []string{"athena-2026-12-03_10-30-00.log", "athena-2026-12-03_10-30-00_002.log", "athena-2026-12-03_10-30-00_003.log"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("missing %s", n)
		}
	}
}

func TestLevels(t *testing.T) {
	dir := t.TempDir()
	root, c := New(dir, DefaultConfig(), fixed(t0))
	root.Debug("d")
	root.Info("i")
	closeLogger(t, c)
	if n := len(readLines(t, logFiles(t, dir)[0])); n != 1 {
		t.Fatalf("INFO should drop debug, got %d lines", n)
	}

	dir = t.TempDir()
	cfg := DefaultConfig()
	cfg.Level = slog.LevelDebug
	root, c = New(dir, cfg, fixed(t0))
	root.Debug("d")
	root.Info("i")
	root.Warn("w")
	root.Error("e")
	closeLogger(t, c)
	lines := readLines(t, logFiles(t, dir)[0])
	got := []string{}
	for _, l := range lines {
		got = append(got, l["level"].(string))
	}
	if strings.Join(got, ",") != "DEBUG,INFO,WARN,ERROR" {
		t.Errorf("levels: %v", got)
	}
}

func TestRetentionByAgeAndIgnoresForeignFiles(t *testing.T) {
	dir := t.TempDir()
	touch := func(name string, size int) {
		if err := os.WriteFile(filepath.Join(dir, name), bytes.Repeat([]byte("x"), size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	touch("athena-2026-11-01_00-00-00.log", 10)     // old
	touch("athena-2026-11-01_00-00-00_002.log", 10) // old segment
	touch("athena-2026-12-02_00-00-00.log", 10)     // recent
	touch("notes.txt", 10)
	touch("athena-old.log", 10)
	touch("athena-2020-01-01_00-00-00.log.bak", 10)
	// unparsable date in name falls back to mtime
	touch("athena-2026-13-45_99-99-99.log", 10)
	old := t0.AddDate(0, 0, -30)
	if err := os.Chtimes(filepath.Join(dir, "athena-2026-13-45_99-99-99.log"), old, old); err != nil {
		t.Fatal(err)
	}

	_, c := New(dir, DefaultConfig(), fixed(t0))
	closeLogger(t, c)

	exists := func(n string) bool { _, err := os.Stat(filepath.Join(dir, n)); return err == nil }
	for _, n := range []string{"athena-2026-11-01_00-00-00.log", "athena-2026-11-01_00-00-00_002.log", "athena-2026-13-45_99-99-99.log"} {
		if exists(n) {
			t.Errorf("%s should be deleted", n)
		}
	}
	for _, n := range []string{"athena-2026-12-02_00-00-00.log", "notes.txt", "athena-old.log", "athena-2020-01-01_00-00-00.log.bak"} {
		if !exists(n) {
			t.Errorf("%s should be kept", n)
		}
	}
}

func TestRetentionTotalSize(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"athena-2026-12-01_00-00-00.log", "athena-2026-12-02_00-00-00.log", "athena-2026-12-02_12-00-00.log"} {
		writeFile(t, filepath.Join(dir, n), bytes.Repeat([]byte("x"), 100))
	}
	writeFile(t, filepath.Join(dir, "other.txt"), bytes.Repeat([]byte("x"), 1000))
	cfg := Config{MaxTotalSize: 250}.withDefaults()
	cleanup(dir, "", cfg, t0, os.Stderr)
	if _, err := os.Stat(filepath.Join(dir, "athena-2026-12-01_00-00-00.log")); err == nil {
		t.Error("oldest should be deleted")
	}
	if _, err := os.Stat(filepath.Join(dir, "athena-2026-12-02_00-00-00.log")); err != nil {
		t.Error("second should remain")
	}
	if _, err := os.Stat(filepath.Join(dir, "other.txt")); err != nil {
		t.Error("foreign file touched")
	}
}

func TestRetentionActiveNeverDeleted(t *testing.T) {
	dir := t.TempDir()
	active := "athena-2026-12-03_10-30-00.log"
	writeFile(t, filepath.Join(dir, active), bytes.Repeat([]byte("x"), 500))
	writeFile(t, filepath.Join(dir, "athena-2026-12-02_00-00-00.log"), []byte("x"))
	cleanup(dir, active, Config{MaxTotalSize: 100}.withDefaults(), t0, os.Stderr)
	if _, err := os.Stat(filepath.Join(dir, active)); err != nil {
		t.Error("active deleted")
	}
	if got := logFiles(t, dir); len(got) != 1 {
		t.Errorf("historical should be gone: %v", got)
	}
}

func TestCleanupMissingDirReportsOnStderr(t *testing.T) {
	var buf bytes.Buffer
	cleanup(filepath.Join(t.TempDir(), "nope"), "", DefaultConfig(), t0, &buf)
	if !strings.Contains(buf.String(), "retention scan failed") {
		t.Errorf("stderr: %q", buf.String())
	}
}

func TestRotationNeverSplitsEvents(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig()
	cfg.MaxFileSize = 600
	root, c := New(dir, cfg, fixed(t0))
	log := Module(root, "m")
	total := 0
	for i := 0; i < 20; i++ {
		log.Info("event", "n", i, "pad", strings.Repeat("a", 50))
		total++
	}
	big := strings.Repeat("b", 2000) // larger than the limit
	log.Info("big", "pad", big)
	total++
	log.Info("after")
	total++
	closeLogger(t, c)

	files := logFiles(t, dir)
	if len(files) < 3 {
		t.Fatalf("expected rotation, files: %v", files)
	}
	count := 0
	for _, f := range files {
		lines := readLines(t, f)
		count += len(lines)
		st, err := os.Stat(f)
		if err != nil {
			t.Fatal(err)
		}
		if st.Size() > cfg.MaxFileSize && len(lines) != 1 {
			t.Errorf("%s exceeds limit with %d events", f, len(lines))
		}
	}
	if count != total {
		t.Errorf("events: %d want %d", count, total)
	}
	if _, err := os.Stat(filepath.Join(dir, "athena-2026-12-03_10-30-00_002.log")); err != nil {
		t.Error("missing _002 segment")
	}
}

func TestRotationRunsRetention(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{MaxFileSize: 300, MaxTotalSize: 700}
	root, c := New(dir, cfg, fixed(t0))
	for i := 0; i < 60; i++ {
		root.Info("event", "pad", strings.Repeat("a", 60))
	}
	closeLogger(t, c)
	var total int64
	for _, f := range logFiles(t, dir) {
		st, err := os.Stat(f)
		if err != nil {
			t.Fatal(err)
		}
		total += st.Size()
	}
	if total > 700+300 {
		t.Errorf("total size %d not bounded", total)
	}
}

func TestConcurrentWritesProduceCompleteLines(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig()
	cfg.MaxFileSize = 4096
	root, c := New(dir, cfg, fixed(t0))
	var wg sync.WaitGroup
	for g := 0; g < 100; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l := Module(root, "c")
			for i := 0; i < 20; i++ {
				l.Info("msg", "g", g, "i", i)
			}
		}()
	}
	wg.Wait()
	closeLogger(t, c)
	n := 0
	for _, f := range logFiles(t, dir) {
		n += len(readLines(t, f))
	}
	if n != 2000 {
		t.Errorf("lines: %d", n)
	}
}

func TestRedaction(t *testing.T) {
	dir := t.TempDir()
	root, c := New(dir, DefaultConfig(), fixed(t0))
	l := Module(root, "r")
	l.Info("call with sk-or-v1-abcdef123456 done",
		"api_key", "k1", "Authorization", "Bearer abc.def", "token", "t", "password", "p",
		"secret", "s", "credential", "c", "prompt", "my prompt", "response", "r", "content", "c", "note", "n",
		"openrouter_api_key", "k2",
		"error", errors.New("failed: Bearer zzz.yyy and sk-or-v1-ZZZ"),
		"detail", "header Bearer tok123",
		"tokens", 42, "count", 3)
	closeLogger(t, c)
	raw := readFile(t, logFiles(t, dir)[0])
	s := string(raw)
	for _, bad := range []string{"sk-or-", "abc.def", "zzz.yyy", "tok123", "my prompt", `"k1"`, `"k2"`, `"p"`} {
		if strings.Contains(s, bad) {
			t.Errorf("leaked %q in %s", bad, s)
		}
	}
	if !strings.Contains(s, `"tokens":42`) || !strings.Contains(s, `"count":3`) {
		t.Errorf("non sensitive attrs altered: %s", s)
	}
}

func TestUnwritableDirFallsBackToStderr(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	writeFile(t, blocker, []byte("x"))
	var buf bytes.Buffer
	root, c := newLogger(filepath.Join(blocker, "logs"), DefaultConfig(), fixed(t0), &buf)
	root.Info("one")
	root.Info("two")
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Count(out, "file logging disabled") != 1 {
		t.Errorf("failure should be reported once: %q", out)
	}
	if !strings.Contains(out, `"msg":"one"`) || !strings.Contains(out, `"msg":"two"`) {
		t.Errorf("events not on stderr: %q", out)
	}
}

func TestWriteFailureFallsBackAndDoesNotRecreate(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	root, c := newLogger(dir, DefaultConfig(), fixed(t0), &buf)
	root.Info("before")
	w := c.(*fileWriter)
	if err := w.file.Close(); err != nil { // force write errors
		t.Fatal(err)
	}
	root.Info("after")
	root.Info("again")
	closeLogger(t, c)
	if strings.Count(buf.String(), "file logging disabled") != 1 {
		t.Errorf("stderr: %q", buf.String())
	}
	if !strings.Contains(buf.String(), `"msg":"after"`) || !strings.Contains(buf.String(), `"msg":"again"`) {
		t.Errorf("events lost: %q", buf.String())
	}
	if len(logFiles(t, dir)) != 1 {
		t.Error("file should not be recreated")
	}
}

func TestRotationFailureFallsBack(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	cfg := Config{MaxFileSize: 100}
	root, c := newLogger(dir, cfg, fixed(t0), &buf)
	root.Info("first", "pad", strings.Repeat("a", 60))
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	root.Info("second", "pad", strings.Repeat("a", 60))
	closeLogger(t, c)
	if !strings.Contains(buf.String(), `"msg":"second"`) {
		t.Errorf("fallback expected: %q", buf.String())
	}
}

func TestCloseIdempotentAndWritesAfterCloseAreDropped(t *testing.T) {
	dir := t.TempDir()
	root, c := New(dir, DefaultConfig(), fixed(t0))
	root.Info("x")
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	root.Info("late")
	if n := len(readLines(t, logFiles(t, dir)[0])); n != 1 {
		t.Errorf("lines: %d", n)
	}
}

func TestDefaultConfig(t *testing.T) {
	c := DefaultConfig()
	if c.Level != slog.LevelInfo || c.RetentionDays != 7 || c.MaxTotalSize != 100<<20 || c.MaxFileSize != 20<<20 {
		t.Errorf("defaults: %+v", c)
	}
	if (Config{}).withDefaults() != c {
		t.Error("zero config should resolve to defaults")
	}
}

func TestRedactionGroupsAndCompositeValues(t *testing.T) {
	dir := t.TempDir()
	root, c := New(dir, DefaultConfig(), fixed(t0))
	var nilErr *fs.PathError
	root.Info("x",
		slog.Group("prompt", slog.String("text", "private text")),
		slog.Group("meta", slog.String("ok", "visible"), slog.String("api_key", "k9")),
		"detail", map[string]any{"authorization": "tokval", "list": []string{"Bearer abc123", "fine"}, "n": 5},
		"payload", struct {
			Password string `json:"password"`
			Name     string `json:"name"`
		}{"pw1", "keepme"},
		"bad", make(chan int),
		"error", nilErr)
	closeLogger(t, c)
	s := string(readFile(t, logFiles(t, dir)[0]))
	for _, leak := range []string{"private text", "tokval", "abc123", "pw1", "k9"} {
		if strings.Contains(s, leak) {
			t.Errorf("leaked %q: %s", leak, s)
		}
	}
	for _, keep := range []string{"visible", "keepme", `"n":5`, "fine"} {
		if !strings.Contains(s, keep) {
			t.Errorf("lost %q: %s", keep, s)
		}
	}
}

func TestRetentionCountsSegmentsAbove999(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "athena-2026-11-01_00-00-00_1000.log"), []byte("x"))
	cleanup(dir, "", DefaultConfig(), t0, os.Stderr)
	if len(logFiles(t, dir)) != 0 {
		t.Error("segment _1000 should be retained by age")
	}
}

func TestRedaction_masksGoogleCredentials(t *testing.T) {
	// Given Google credentials inside free text and under their usual keys
	dir := t.TempDir()
	root, c := New(dir, DefaultConfig(), fixed(t0))
	Module(root, "r").Info("token ya29.a0Af_x-1 done",
		"error", errors.New("refresh 1//0gAbc_d-9 and GOCSPX-se_cr-et failed"),
		"client_secret", "k3", "refresh_token", "k4")

	// When reading the log
	closeLogger(t, c)
	s := string(readFile(t, logFiles(t, dir)[0]))

	// Then none is there
	for _, bad := range []string{"ya29.", "a0Af", "0gAbc", "GOCSPX", "se_cr", `"k3"`, `"k4"`} {
		if strings.Contains(s, bad) {
			t.Errorf("leaked %q in %s", bad, s)
		}
	}
	if !strings.Contains(s, "done") || !strings.Contains(s, "failed") {
		t.Errorf("surrounding text altered: %s", s)
	}
}
