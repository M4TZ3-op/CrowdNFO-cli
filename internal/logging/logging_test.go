package logging

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRotatesBySizeAndKeepsBackups(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	writer, err := NewRotatingWriter(path, 20, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()

	chunks := []string{"0123456789", "abcdefghij", "XXXXX", "YYYYY", "ZZZZZ", "QQQQQ", "RRRRR"}
	for _, chunk := range chunks {
		if _, err := writer.Write([]byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}

	read := func(name string) string {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("cannot read %s: %v", name, err)
		}
		return string(data)
	}
	if got := read(path); got != "RRRRR" {
		t.Errorf("current log = %q", got)
	}
	if got := read(path + ".1"); got != "XXXXXYYYYYZZZZZQQQQQ" {
		t.Errorf("log.1 = %q", got)
	}
	if got := read(path + ".2"); got != "0123456789abcdefghij" {
		t.Errorf("log.2 = %q", got)
	}
	if _, err := os.Stat(path + ".3"); !os.IsNotExist(err) {
		t.Errorf("log.3 exists although max_backups is 2 (%v)", err)
	}
}

func TestWriteAfterCloseFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	writer, err := NewRotatingWriter(path, 100, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("x")); err == nil {
		t.Error("Write after Close succeeded")
	}
}
