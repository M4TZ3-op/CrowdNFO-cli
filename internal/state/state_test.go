package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOpenMissingFileDoesNotCreateIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store, warnings, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v", warnings)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Error("Open created the state file")
	}
	if _, ok := store.Lookup("/release", "nfo"); ok {
		t.Error("Lookup on empty store returned an entry")
	}
}

func TestRecordPersistsAndReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "state.json")
	store, _, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	value := Artifact{Fingerprint: "abc", Result: "uploaded", UpdatedAt: time.Now().UTC().Truncate(time.Second)}
	if err := store.Record(`D:\downloads\Release`, "Release", "nfo", value); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("state file was not created: %v", err)
	}

	reloaded, _, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reloaded.Lookup(`D:\downloads\Release`, "nfo")
	if !ok {
		t.Fatal("Lookup after reload returned no entry")
	}
	if got.Fingerprint != "abc" || got.Result != "uploaded" {
		t.Errorf("entry = %+v", got)
	}
	if !got.UpdatedAt.Equal(value.UpdatedAt) {
		t.Errorf("UpdatedAt = %v, want %v", got.UpdatedAt, value.UpdatedAt)
	}
}

func TestRecordOverwritesSameArtifact(t *testing.T) {
	store, _, err := Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Record("/release", "Release", "nfo", Artifact{Fingerprint: "one", Result: "uploaded"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Record("/release", "Release", "nfo", Artifact{Fingerprint: "two", Result: "duplicate"}); err != nil {
		t.Fatal(err)
	}
	got, _ := store.Lookup("/release", "nfo")
	if got.Fingerprint != "two" || got.Result != "duplicate" {
		t.Errorf("entry = %+v", got)
	}
}

func TestRecordClearsFailure(t *testing.T) {
	store, _, err := Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := store.RecordFailure("/release", "Release", "nfo", Failure{
		Attempts:      2,
		NextAttemptAt: now.Add(time.Minute),
		LastError:     "boom",
		Fingerprint:   "fp",
		UpdatedAt:     now,
	}); err != nil {
		t.Fatal(err)
	}
	if failure, ok := store.Failure("/release", "nfo"); !ok || failure.Attempts != 2 {
		t.Fatalf("failure = %+v, ok = %v", failure, ok)
	}
	if err := store.Record("/release", "Release", "nfo", Artifact{Fingerprint: "fp", Result: "uploaded"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Failure("/release", "nfo"); ok {
		t.Error("Record did not clear the failure")
	}
}

func TestFailureAndHashCachePersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store, _, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := store.RecordFailure("/release", "Release", "mediainfo", Failure{
		Attempts:      3,
		NextAttemptAt: now.Add(5 * time.Minute),
		LastError:     "generator failed",
		Fingerprint:   "media|1|2",
		UpdatedAt:     now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordHash("/release", "Release", HashCache{
		Source:    Source{Path: "/release/file.mkv", Size: 10, ModTimeNS: 20},
		Hash:      "abc",
		UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	reloaded, _, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	failure, ok := reloaded.Failure("/release", "mediainfo")
	if !ok || failure.Attempts != 3 || failure.LastError != "generator failed" {
		t.Errorf("failure = %+v", failure)
	}
	cache, ok := reloaded.Hash("/release")
	if !ok || cache.Hash != "abc" || cache.Source.Size != 10 {
		t.Errorf("hash cache = %+v", cache)
	}
}

func TestForgetAndPrune(t *testing.T) {
	store, _, err := Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"/one", "/two", "/three"} {
		if err := store.Record(dir, dir, "nfo", Artifact{Fingerprint: "x", Result: "uploaded"}); err != nil {
			t.Fatal(err)
		}
	}

	removed, err := store.Forget("/two")
	if err != nil {
		t.Fatal(err)
	}
	if !removed {
		t.Error("Forget() = false")
	}
	if removed, err := store.Forget("/missing"); err != nil || removed {
		t.Errorf("Forget(missing) = %v, %v", removed, err)
	}

	count, err := store.Prune(func(dir string, release Release) bool {
		return dir == "/three"
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("Prune() = %d, want 1", count)
	}
	entries := store.Entries()
	if len(entries) != 1 {
		t.Fatalf("entries = %v", entries)
	}
	if _, ok := entries["/one"]; !ok {
		t.Error("Prune removed the wrong entry")
	}
}

func TestLastActivity(t *testing.T) {
	base := time.Now().UTC().Truncate(time.Second)
	release := Release{
		Artifacts: map[string]Artifact{
			"nfo": {UpdatedAt: base},
		},
		Failures: map[string]Failure{
			"mediainfo": {UpdatedAt: base.Add(2 * time.Minute)},
		},
		HashCache: &HashCache{UpdatedAt: base.Add(time.Minute)},
	}
	if got := release.LastActivity(); !got.Equal(base.Add(2 * time.Minute)) {
		t.Errorf("LastActivity() = %v", got)
	}
}

func TestCorruptFileIsMovedAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, warnings, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "corrupt") {
		t.Fatalf("warnings = %v", warnings)
	}
	if len(store.Entries()) != 0 {
		t.Error("corrupt state was not reset")
	}
	matches, globErr := filepath.Glob(path + ".corrupt-*")
	if globErr != nil || len(matches) != 1 {
		t.Fatalf("backup files = %v (%v)", matches, globErr)
	}
}

func TestUnsupportedVersionIsRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"version":99,"entries":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(path); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("Open() error = %v, want unsupported version", err)
	}
}

func TestInMemoryStore(t *testing.T) {
	store, _, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Record("/release", "Release", "filelist", Artifact{Fingerprint: "x", Result: "uploaded"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Lookup("/release", "filelist"); !ok {
		t.Error("Lookup on in-memory store failed")
	}
}
