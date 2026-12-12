package filelist

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkdir(t *testing.T, parent, name string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeTestFile(t *testing.T, dir, name string, size int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), bytes.Repeat([]byte("x"), size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBuildCreatesRelativeSortedEntries(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "Release.Name.nfo", 12)
	sub := mkdir(t, dir, "Sub")
	writeTestFile(t, sub, "extra.sfv", 5)

	entries, err := Build(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2 (%+v)", len(entries), entries)
	}
	if entries[0].FilePath != "Release.Name.nfo" || entries[0].FileSizeBytes != 12 {
		t.Errorf("entries[0] = %+v", entries[0])
	}
	if entries[1].FilePath != "Sub/extra.sfv" || entries[1].FileSizeBytes != 5 {
		t.Errorf("entries[1] = %+v", entries[1])
	}
	for _, entry := range entries {
		if strings.Contains(entry.FilePath, "\\") || filepath.IsAbs(entry.FilePath) {
			t.Errorf("entry %q is not a relative slash path", entry.FilePath)
		}
	}
}

func TestBuildIgnoresSiblingReleases(t *testing.T) {
	parent := t.TempDir()
	releaseDir := mkdir(t, parent, "Wanted.Release")
	writeTestFile(t, releaseDir, "Wanted.Release.nfo", 3)
	other := mkdir(t, parent, "Other.Release")
	writeTestFile(t, other, "Other.Release.nfo", 3)
	writeTestFile(t, parent, "collection.nfo", 3)

	entries, err := Build(releaseDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].FilePath != "Wanted.Release.nfo" {
		t.Fatalf("entries = %+v, want only Wanted.Release.nfo", entries)
	}
}

func TestBuildWithOptionsIgnoresPatterns(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "Release.nfo", 1)
	writeTestFile(t, dir, "junk.tmp", 2)
	writeTestFile(t, dir, "Thumbs.db", 3)
	sub := mkdir(t, dir, "Sub")
	writeTestFile(t, sub, "keep.mkv", 4)
	writeTestFile(t, sub, "ignore.tmp", 5)
	writeTestFile(t, sub, "notes.sfv", 6)
	sample := mkdir(t, dir, "@eaDir")
	writeTestFile(t, sample, "thumb.jpg", 7)

	result, err := BuildWithOptions(dir, Options{
		Ignore: []string{"*.tmp", "thumbs.db", "@eaDir/", "Sub/*.sfv"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Entries) != 2 {
		t.Fatalf("entries = %+v, want Release.nfo and Sub/keep.mkv", result.Entries)
	}
	if result.Entries[0].FilePath != "Release.nfo" || result.Entries[1].FilePath != "Sub/keep.mkv" {
		t.Errorf("entries = %+v", result.Entries)
	}
	if len(result.Ignored) != 5 {
		t.Fatalf("ignored = %+v, want 5", result.Ignored)
	}
	for _, ignored := range result.Ignored {
		if ignored.Reason == "" {
			t.Errorf("ignored entry %q has no reason", ignored.FilePath)
		}
	}
}

func TestBuildWithOptionsExcludesToolFiles(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "Release.nfo", 1)
	statePath := filepath.Join(dir, "state.json")
	writeTestFile(t, dir, "state.json", 2)
	writeTestFile(t, dir, ".crowdnfo-state-123.tmp", 3)

	result, err := BuildWithOptions(dir, Options{ExcludeAbsolute: []string{statePath}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Entries) != 1 || result.Entries[0].FilePath != "Release.nfo" {
		t.Fatalf("entries = %+v, want only Release.nfo", result.Entries)
	}
	if len(result.Ignored) != 2 {
		t.Fatalf("ignored = %+v, want 2", result.Ignored)
	}
}

func TestIgnorePatternsAreCaseInsensitiveAndAcceptBackslashes(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "Release.nfo", 1)
	sub := mkdir(t, dir, "Sub")
	writeTestFile(t, sub, "notes.sfv", 2)

	result, err := BuildWithOptions(dir, Options{Ignore: []string{`SUB\*.SFV`}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Entries) != 1 || len(result.Ignored) != 1 {
		t.Fatalf("entries = %+v, ignored = %+v", result.Entries, result.Ignored)
	}
}

func TestValidateAcceptsApiCompatibleEntries(t *testing.T) {
	entries := []Entry{
		{FilePath: "Release.nfo", FileSizeBytes: 1},
		{FilePath: "Sub/dir/file.mkv", FileSizeBytes: 1 << 30},
		{FilePath: "empty.txt", FileSizeBytes: 0},
	}
	if err := Validate(entries); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
}

func TestValidateRejectsInvalidEntries(t *testing.T) {
	tests := []struct {
		name   string
		entry  Entry
		reason string
	}{
		{"empty", Entry{FilePath: ""}, "empty"},
		{"backslash", Entry{FilePath: `Sub\file.mkv`}, "forward slashes"},
		{"absolute", Entry{FilePath: "/etc/passwd"}, "relative"},
		{"parent", Entry{FilePath: "../outside.mkv"}, "parent segments"},
		{"too long", Entry{FilePath: strings.Repeat("a", MaxPathLength+1)}, "500"},
		{"negative", Entry{FilePath: "file", FileSizeBytes: -1}, "negative"},
	}
	for _, test := range tests {
		err := Validate([]Entry{test.entry})
		if err == nil {
			t.Errorf("%s: Validate() = nil, want error", test.name)
			continue
		}
		if !strings.Contains(err.Error(), test.reason) {
			t.Errorf("%s: error = %q, want it to mention %q", test.name, err, test.reason)
		}
	}
}

func TestFingerprintTracksContentChanges(t *testing.T) {
	first := []Entry{{FilePath: "a.mkv", FileSizeBytes: 10}}
	second := []Entry{{FilePath: "a.mkv", FileSizeBytes: 11}}

	if Fingerprint(first) == "" {
		t.Fatal("Fingerprint() = empty")
	}
	if Fingerprint(first) != Fingerprint(first) {
		t.Error("Fingerprint() is not stable")
	}
	if Fingerprint(first) == Fingerprint(second) {
		t.Error("Fingerprint() ignores size changes")
	}
}

func TestTotalSize(t *testing.T) {
	entries := []Entry{{FileSizeBytes: 2}, {FileSizeBytes: 3}}
	if got := TotalSize(entries); got != 5 {
		t.Errorf("TotalSize() = %d, want 5", got)
	}
}
