package config

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func writeRawConfig(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "crowdnfo-cli.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func encodeUTF16Config(content string, order binary.ByteOrder) []byte {
	buffer := &bytes.Buffer{}
	if order == binary.LittleEndian {
		buffer.Write([]byte{0xFF, 0xFE})
	} else {
		buffer.Write([]byte{0xFE, 0xFF})
	}
	for _, unit := range utf16.Encode([]rune(content)) {
		_ = binary.Write(buffer, order, unit)
	}
	return buffer.Bytes()
}

func TestLoadAcceptsUTF8BOM(t *testing.T) {
	content := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"scan_folders":["/tmp"]}`)...)
	cfg, err := Load(writeRawConfig(t, content))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(cfg.ScanFolders) != 1 || cfg.ScanFolders[0] != "/tmp" {
		t.Errorf("ScanFolders = %v", cfg.ScanFolders)
	}
}

func TestLoadAcceptsUTF16LEWithBOM(t *testing.T) {
	content := encodeUTF16Config(`{"scan_folders":["/tv"],"category":"TV"}`, binary.LittleEndian)
	cfg, err := Load(writeRawConfig(t, content))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.Category != "TV" {
		t.Errorf("Category = %q", cfg.Category)
	}
}

func TestLoadAcceptsUTF16BEWithBOM(t *testing.T) {
	content := encodeUTF16Config(`{"scan_folders":["/tv"]}`, binary.BigEndian)
	cfg, err := Load(writeRawConfig(t, content))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(cfg.ScanFolders) != 1 {
		t.Errorf("ScanFolders = %v", cfg.ScanFolders)
	}
}

func TestLoadRejectsUTF32(t *testing.T) {
	content := append([]byte{0xFF, 0xFE, 0x00, 0x00}, []byte(`{"scan_folders":["/tmp"]}`)...)
	_, err := Load(writeRawConfig(t, content))
	if err == nil || !strings.Contains(err.Error(), "UTF-32") {
		t.Fatalf("Load() error = %v, want UTF-32 hint", err)
	}
}

func TestLoadRejectsUTF16WithoutBOM(t *testing.T) {
	content := []byte{'{', 0x00, '}', 0x00}
	_, err := Load(writeRawConfig(t, content))
	if err == nil || !strings.Contains(err.Error(), "NUL bytes") {
		t.Fatalf("Load() error = %v, want NUL byte hint", err)
	}
}

func TestLoadRejectsOddUTF16Length(t *testing.T) {
	content := []byte{0xFF, 0xFE, '{'}
	_, err := Load(writeRawConfig(t, content))
	if err == nil || !strings.Contains(err.Error(), "odd") {
		t.Fatalf("Load() error = %v, want odd length error", err)
	}
}

func TestLoadRejectsInvalidUTF8(t *testing.T) {
	content := []byte("{\"scan_folders\":[\"\xFF\"]}")
	_, err := Load(writeRawConfig(t, content))
	if err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("Load() error = %v, want UTF-8 error", err)
	}
}
