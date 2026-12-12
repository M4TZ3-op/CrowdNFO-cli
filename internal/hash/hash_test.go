package hash

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSumBytesMatchesKnownDigest(t *testing.T) {
	const expected = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := SumBytes([]byte("abc")); got != expected {
		t.Errorf("SumBytes(abc) = %s, want %s", got, expected)
	}
}

func TestSumFileMatchesSumBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.bin")
	if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := SumFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != SumBytes([]byte("abc")) {
		t.Errorf("SumFile() = %s", got)
	}
}

func TestForFileRespectsLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.bin")
	if err := os.WriteFile(path, []byte(strings.Repeat("a", 10)), 0o644); err != nil {
		t.Fatal(err)
	}

	skipped, err := ForFile(path, 5)
	if err != nil {
		t.Fatal(err)
	}
	if !skipped.Skipped || skipped.Hash != "" {
		t.Errorf("ForFile(limit 5) = %+v, want skipped", skipped)
	}
	if !strings.Contains(skipped.Reason, "hash limit") {
		t.Errorf("reason = %q", skipped.Reason)
	}

	hashed, err := ForFile(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	if hashed.Skipped || len(hashed.Hash) != 64 {
		t.Errorf("ForFile(limit 10) = %+v, want hash", hashed)
	}

	unlimited, err := ForFile(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if unlimited.Skipped || unlimited.Hash != SumBytes([]byte(strings.Repeat("a", 10))) {
		t.Errorf("ForFile(limit 0) = %+v", unlimited)
	}
}
