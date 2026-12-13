package runlock

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAcquireRejectsSecondInstance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.lock")
	first, err := Acquire(path, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Release()

	_, err = Acquire(path, time.Minute)
	if !errors.Is(err, ErrLocked) {
		t.Fatalf("second Acquire() error = %v, want ErrLocked", err)
	}
	// The message must name the lock file and show how fresh the heartbeat is,
	// otherwise users cannot tell a live watcher from a leftover lock.
	for _, want := range []string{"PID", "heartbeat", path} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestReleaseAllowsReacquire(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.lock")
	first, err := Acquire(path, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Release(); err != nil {
		t.Fatal(err)
	}
	second, err := Acquire(path, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	second.Release()
}

func TestStaleLockIsTakenOver(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.lock")
	stale := Info{PID: 12345, StartedAt: time.Now().Add(-2 * time.Hour), Heartbeat: time.Now().Add(-2 * time.Hour)}
	data, err := json.Marshal(stale)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	lock, err := Acquire(path, time.Minute)
	if err != nil {
		t.Fatalf("Acquire() on stale lock: %v", err)
	}
	defer lock.Release()
}

func TestRefreshWritesCurrentHeartbeat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.lock")
	lock, err := Acquire(path, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()

	before := time.Now().Add(-time.Second)
	if err := lock.Refresh(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var current Info
	if err := json.Unmarshal(data, &current); err != nil {
		t.Fatal(err)
	}
	if current.Heartbeat.Before(before) {
		t.Errorf("heartbeat = %v, want a recent timestamp", current.Heartbeat)
	}
	if current.PID != os.Getpid() {
		t.Errorf("pid = %d, want %d", current.PID, os.Getpid())
	}
}

func TestReadReturnsLockInfo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.lock")
	lock, err := Acquire(path, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()

	current, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if current.PID != os.Getpid() {
		t.Errorf("pid = %d, want %d", current.PID, os.Getpid())
	}
	if current.StartedAt.IsZero() || current.Heartbeat.IsZero() {
		t.Error("timestamps are missing")
	}
	if current.Stale(time.Now()) {
		t.Error("fresh lock reported as stale")
	}
	if !current.Stale(time.Now().Add(StaleAfter + time.Minute)) {
		t.Error("old heartbeat not reported as stale")
	}
}

func TestReadMissingLock(t *testing.T) {
	if _, err := Read(filepath.Join(t.TempDir(), "missing.lock")); !os.IsNotExist(err) {
		t.Fatalf("Read() error = %v, want not exist", err)
	}
}
