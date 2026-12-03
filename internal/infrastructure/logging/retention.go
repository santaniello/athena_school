package logging

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

const nameTimeLayout = "2006-01-02_15-04-05"

var athenaFile = regexp.MustCompile(`^athena-(\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2})(_\d{3,})?\.log$`)

type historicalFile struct {
	name string
	when time.Time
	size int64
}

// cleanup applies the retention policy to dir. The active file (may be empty) is never deleted
// but counts toward the total size. Failures are reported on stderr and never returned.
func cleanup(dir, active string, cfg Config, now time.Time, stderr io.Writer) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "athena logging: retention scan failed: %v\n", err)
		return
	}
	var files []historicalFile
	var activeSize int64
	for _, e := range entries {
		m := athenaFile.FindStringSubmatch(e.Name())
		if m == nil || e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "athena logging: cannot stat %s: %v\n", e.Name(), err)
			continue
		}
		if e.Name() == active {
			activeSize = info.Size()
			continue
		}
		when, perr := time.ParseInLocation(nameTimeLayout, m[1], now.Location())
		if perr != nil {
			when = info.ModTime()
		}
		files = append(files, historicalFile{e.Name(), when, info.Size()})
	}
	sort.Slice(files, func(i, j int) bool {
		if !files[i].when.Equal(files[j].when) {
			return files[i].when.Before(files[j].when)
		}
		return files[i].name < files[j].name
	})

	remove := func(f historicalFile) bool {
		if err := os.Remove(filepath.Join(dir, f.name)); err != nil {
			_, _ = fmt.Fprintf(stderr, "athena logging: cannot delete %s: %v\n", f.name, err)
			return false
		}
		return true
	}

	cutoff := now.AddDate(0, 0, -cfg.RetentionDays)
	kept := files[:0]
	for _, f := range files {
		if f.when.Before(cutoff) && remove(f) {
			continue
		}
		kept = append(kept, f)
	}

	total := activeSize
	for _, f := range kept {
		total += f.size
	}
	for _, f := range kept {
		if total <= cfg.MaxTotalSize {
			break
		}
		if remove(f) {
			total -= f.size
		}
	}
}
