package stability

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTrackerRequiresTwoObservations(t *testing.T) {
	tracker := New(0)
	now := time.Unix(1000, 0)
	snapshot := Snapshot{"file": {Size: 1, ModTimeNS: 1}}

	if tracker.Ready("release", snapshot, now) {
		t.Fatal("Ready() = true after the first observation")
	}
	if !tracker.Ready("release", snapshot, now) {
		t.Fatal("Ready() = false after the second observation")
	}
}

func TestTrackerWaitsForStableDuration(t *testing.T) {
	tracker := New(10 * time.Second)
	now := time.Unix(1000, 0)
	snapshot := Snapshot{"file": {Size: 1, ModTimeNS: 1}}

	tracker.Ready("release", snapshot, now)
	if tracker.Ready("release", snapshot, now.Add(5*time.Second)) {
		t.Fatal("Ready() = true before the stable duration elapsed")
	}
	if !tracker.Ready("release", snapshot, now.Add(10*time.Second)) {
		t.Fatal("Ready() = false after the stable duration elapsed")
	}
}

func TestTrackerResetsWhenSnapshotChanges(t *testing.T) {
	tracker := New(10 * time.Second)
	now := time.Unix(1000, 0)
	first := Snapshot{"file": {Size: 1, ModTimeNS: 1}}
	second := Snapshot{"file": {Size: 2, ModTimeNS: 2}}

	tracker.Ready("release", first, now)
	tracker.Ready("release", first, now.Add(10*time.Second))
	if tracker.Ready("release", second, now.Add(11*time.Second)) {
		t.Fatal("Ready() = true immediately after the snapshot changed")
	}
	if !tracker.Ready("release", second, now.Add(21*time.Second)) {
		t.Fatal("Ready() = false after the new snapshot stayed stable")
	}
}

func TestTrackerKeepPrunesMissingReleases(t *testing.T) {
	tracker := New(0)
	snapshot := Snapshot{"file": {Size: 1}}
	tracker.Ready("kept", snapshot, time.Unix(1, 0))
	tracker.Ready("dropped", snapshot, time.Unix(1, 0))

	tracker.Keep(map[string]bool{"kept": true})
	if _, ok := tracker.items["dropped"]; ok {
		t.Error("Keep() did not prune the missing release")
	}
	if _, ok := tracker.items["kept"]; !ok {
		t.Error("Keep() pruned a present release")
	}
}

func TestTakeWithOptionsExcludesToolFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "release.nfo"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(dir, "state.json")
	if err := os.WriteFile(statePath, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".crowdnfo-state-123.tmp"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	snapshot, err := TakeWithOptions(dir, Options{ExcludeAbsolute: []string{statePath}})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot) != 1 {
		t.Fatalf("snapshot = %+v, want only release.nfo", snapshot)
	}
	if _, ok := snapshot["release.nfo"]; !ok {
		t.Errorf("snapshot = %+v", snapshot)
	}
}

func TestTakeSnapshotTracksSizeAndModification(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.bin")
	if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}

	snapshot, err := Take(dir)
	if err != nil {
		t.Fatal(err)
	}
	stamp, ok := snapshot["file.bin"]
	if !ok || stamp.Size != 3 {
		t.Fatalf("snapshot = %+v", snapshot)
	}

	if err := os.WriteFile(path, []byte("abcdef"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, time.Now().Add(time.Minute), time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	updated, err := Take(dir)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Equal(updated) {
		t.Error("snapshots are equal after the file changed")
	}
}
