package runlock

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

var ErrLocked = errors.New("another instance is already running")

// StaleAfter is the heartbeat age after which an existing lock is considered
// abandoned and may be taken over.
const StaleAfter = 5 * time.Minute

// Info describes the process that currently holds a run lock.
type Info struct {
	PID       int       `json:"pid"`
	StartedAt time.Time `json:"started_at"`
	Heartbeat time.Time `json:"heartbeat"`
}

// Stale reports whether the heartbeat is older than StaleAfter at now.
func (i Info) Stale(now time.Time) bool {
	return now.Sub(i.Heartbeat) > StaleAfter
}

// Read returns the lock file contents. It returns os.ErrNotExist when no lock
// file is present.
func Read(path string) (Info, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Info{}, err
	}
	var payload Info
	if err := json.Unmarshal(data, &payload); err != nil {
		return Info{}, fmt.Errorf("cannot decode lock file %s: %w", path, err)
	}
	return payload, nil
}

type Lock struct {
	path    string
	pid     int
	started time.Time
}

// Acquire creates or takes over the lock file. A lock is stale when its
// heartbeat is older than staleAfter, which allows recovery after a crash.
func Acquire(path string, staleAfter time.Duration) (*Lock, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		var existing Info
		if json.Unmarshal(data, &existing) == nil && existing.Heartbeat.After(time.Now().Add(-staleAfter)) {
			return nil, fmt.Errorf("%w (PID %d, heartbeat %s ago, lock file %s)",
				ErrLocked, existing.PID, time.Since(existing.Heartbeat).Round(time.Second), path)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("cannot read lock file %s: %w", path, err)
	}

	lock := &Lock{path: path, pid: os.Getpid(), started: time.Now().UTC()}
	if err := lock.write(); err != nil {
		return nil, err
	}
	return lock, nil
}

func (l *Lock) Path() string { return l.path }

func (l *Lock) Refresh() error { return l.write() }

func (l *Lock) Release() error {
	if err := os.Remove(l.path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("cannot remove lock file %s: %w", l.path, err)
	}
	return nil
}

func (l *Lock) write() error {
	if dir := filepath.Dir(l.path); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("cannot create lock directory %s: %w", dir, err)
		}
	}
	payload := Info{PID: l.pid, StartedAt: l.started, Heartbeat: time.Now().UTC()}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("cannot encode lock file: %w", err)
	}
	if err := os.WriteFile(l.path, data, 0o600); err != nil {
		return fmt.Errorf("cannot write lock file %s: %w", l.path, err)
	}
	return nil
}
