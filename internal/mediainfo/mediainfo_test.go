package mediainfo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindBinaryRejectsMissingPath(t *testing.T) {
	_, err := FindBinary(filepath.Join(t.TempDir(), "missing"))
	if err == nil || !strings.Contains(err.Error(), "not accessible") {
		t.Fatalf("FindBinary() error = %v", err)
	}
}

func TestFindBinaryAcceptsConfiguredFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mediainfo")
	if err := os.WriteFile(path, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := FindBinary(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != path {
		t.Errorf("FindBinary() = %q, want %q", got, path)
	}
}

func TestGenerateAcceptsValidOutput(t *testing.T) {
	valid := []byte(`{"media":{"@ref":"x","track":[{"@type":"Video"}]}}`)
	generator := Generator{
		Binary: "mediainfo",
		Run: func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			if name != "mediainfo" {
				t.Errorf("binary = %q", name)
			}
			if len(args) != 2 || args[0] != "--Output=JSON" {
				t.Errorf("args = %v", args)
			}
			return valid, nil, nil
		},
	}
	got, err := generator.Generate(context.Background(), "movie.mkv")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(valid) {
		t.Errorf("Generate() = %s", got)
	}
}

func TestGenerateRejectsInvalidJSON(t *testing.T) {
	generator := Generator{
		Binary: "mediainfo",
		Run: func(context.Context, string, ...string) ([]byte, []byte, error) {
			return []byte("not json"), nil, nil
		},
	}
	if _, err := generator.Generate(context.Background(), "movie.mkv"); err == nil || !strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("Generate() error = %v", err)
	}
}

func TestGenerateRejectsOutputWithoutMedia(t *testing.T) {
	generator := Generator{
		Binary: "mediainfo",
		Run: func(context.Context, string, ...string) ([]byte, []byte, error) {
			return []byte(`{"creatingLibrary":{}}`), nil, nil
		},
	}
	if _, err := generator.Generate(context.Background(), "movie.mkv"); err == nil || !strings.Contains(err.Error(), "media section") {
		t.Fatalf("Generate() error = %v", err)
	}
}

func TestGenerateReportsRunnerError(t *testing.T) {
	generator := Generator{
		Binary: "mediainfo",
		Run: func(context.Context, string, ...string) ([]byte, []byte, error) {
			return nil, []byte("cannot open file"), errors.New("exit status 1")
		},
	}
	_, err := generator.Generate(context.Background(), "movie.mkv")
	if err == nil || !strings.Contains(err.Error(), "cannot open file") {
		t.Fatalf("Generate() error = %v", err)
	}
}

func TestGenerateRequiresBinary(t *testing.T) {
	generator := Generator{}
	if _, err := generator.Generate(context.Background(), "movie.mkv"); err == nil {
		t.Fatal("Generate() = nil error without binary")
	}
}
