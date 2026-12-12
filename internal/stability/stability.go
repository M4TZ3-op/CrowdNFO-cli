package stability

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

const (
	stateTempPrefix  = ".crowdnfo-state-"
	statusTempPrefix = ".crowdnfo-status-"
)

type Options struct {
	// ExcludeAbsolute lists absolute paths that must not affect stability
	// (for example the tool's own state, status and log files).
	ExcludeAbsolute []string
}

type Stamp struct {
	Size      int64
	ModTimeNS int64
}

type Snapshot map[string]Stamp

func (s Snapshot) Equal(other Snapshot) bool {
	if len(s) != len(other) {
		return false
	}
	for path, stamp := range s {
		if other[path] != stamp {
			return false
		}
	}
	return true
}

// Take records size and modification time of all regular files below dir.
func Take(dir string) (Snapshot, error) {
	return TakeWithOptions(dir, Options{})
}

func TakeWithOptions(dir string, options Options) (Snapshot, error) {
	excluded := make(map[string]bool, len(options.ExcludeAbsolute))
	for _, path := range options.ExcludeAbsolute {
		if strings.TrimSpace(path) == "" {
			continue
		}
		excluded[absolutePath(path)] = true
	}

	snapshot := Snapshot{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, stateTempPrefix) || strings.HasPrefix(name, statusTempPrefix) {
			return nil
		}
		if excluded[absolutePath(path)] {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return fmt.Errorf("cannot determine relative path for %q: %w", path, err)
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("cannot inspect %q: %w", path, err)
		}
		snapshot[filepath.ToSlash(rel)] = Stamp{Size: info.Size(), ModTimeNS: info.ModTime().UnixNano()}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return snapshot, nil
}

func absolutePath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

type item struct {
	snapshot     Snapshot
	since        time.Time
	observations int
}

type Tracker struct {
	stableFor time.Duration
	items     map[string]*item
}

func New(stableFor time.Duration) *Tracker {
	if stableFor < 0 {
		stableFor = 0
	}
	return &Tracker{stableFor: stableFor, items: map[string]*item{}}
}

// Ready reports whether key has been unchanged for the configured duration and
// has been observed at least twice, which protects against half-written files.
func (t *Tracker) Ready(key string, snapshot Snapshot, now time.Time) bool {
	entry, ok := t.items[key]
	if !ok || !entry.snapshot.Equal(snapshot) {
		t.items[key] = &item{snapshot: snapshot, since: now, observations: 1}
		return false
	}
	entry.observations++
	return entry.observations >= 2 && now.Sub(entry.since) >= t.stableFor
}

// Keep drops all tracked keys that are not present in the current scan.
func (t *Tracker) Keep(keys map[string]bool) {
	for key := range t.items {
		if !keys[key] {
			delete(t.items, key)
		}
	}
}
