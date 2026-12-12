package setup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"crowdnfo-cli/internal/config"
)

type outcome struct {
	result Result
	output string
	err    error
}

func runInteractive(t *testing.T, configPath, input string, secret func() (string, error), testConn func(context.Context, string) error) outcome {
	t.Helper()
	var output bytes.Buffer
	result, err := Run(Options{
		ConfigPath:     configPath,
		In:             strings.NewReader(input),
		Out:            &output,
		Interactive:    true,
		SecretReader:   secret,
		TestConnection: testConn,
		Now:            func() time.Time { return time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC) },
	})
	return outcome{result: result, output: output.String(), err: err}
}

func fixedSecret(value string) func() (string, error) {
	return func() (string, error) { return value, nil }
}

func TestSetupCreatesConfigAndKeyFile(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	input := "\n" + root + "\n\n\n\nn\nn\n2\n\nn\n\n"
	secret := "super-secret-key"

	out := runInteractive(t, configPath, input, fixedSecret(secret), nil)
	if out.err != nil {
		t.Fatalf("Run() error = %v\n%s", out.err, out.output)
	}
	if !out.result.Saved {
		t.Fatalf("result = %+v", out.result)
	}
	if strings.Contains(out.output, secret) {
		t.Fatal("setup output contains the API key")
	}
	if !strings.Contains(out.output, "Zusammenfassung:") || !strings.Contains(out.output, "--dry-run") {
		t.Errorf("setup output is missing summary or next steps: %s", out.output)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.ScanFolders) != 1 || cfg.ScanFolders[0] != root {
		t.Errorf("ScanFolders = %v, want %q", cfg.ScanFolders, root)
	}
	if cfg.APIKey != "" {
		t.Error("inline API key was stored in the config")
	}
	if cfg.APIKeyFile == "" {
		t.Fatal("api_key_file is empty")
	}
	keyData, err := os.ReadFile(cfg.APIKeyFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(keyData) != secret {
		t.Error("key file content does not match the entered key")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(cfg.APIKeyFile)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("key file mode = %04o, want 0600", info.Mode().Perm())
		}
	}
	configData, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(configData), secret) {
		t.Error("config file contains the API key")
	}
}

func TestSetupUsesEnvironmentKey(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "env-secret")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	input := "\n" + root + "\n\n\n\nn\nn\n1\nn\n\n"
	secretCalls := 0

	out := runInteractive(t, configPath, input, func() (string, error) {
		secretCalls++
		return "unused-secret", nil
	}, nil)
	if out.err != nil {
		t.Fatalf("Run() error = %v\n%s", out.err, out.output)
	}
	if secretCalls != 0 {
		t.Errorf("secret reader was called %d times in env mode", secretCalls)
	}
	if strings.Contains(out.output, "env-secret") {
		t.Error("setup output contains the environment key")
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "" || cfg.APIKeyFile != "" {
		t.Errorf("config contains a stored key: api_key=%q api_key_file=%q", cfg.APIKey, cfg.APIKeyFile)
	}
	if cfg.APIKeyEnv != "CROWDNFO_API_KEY" {
		t.Errorf("APIKeyEnv = %q", cfg.APIKeyEnv)
	}
}

func TestSetupAbortsWithoutOverwriting(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	root := t.TempDir()
	keyPath := filepath.Join(t.TempDir(), "key.txt")
	if err := os.WriteFile(keyPath, []byte("existing-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Defaults()
	cfg.ScanFolders = []string{root}
	cfg.APIKeyFile = keyPath
	cfg.StateFile = filepath.Join(t.TempDir(), "state.json")
	cfg.LogFile = ""
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}

	input := "\n\n\n\n\nn\nn\n\nn\nn\n"
	out := runInteractive(t, configPath, input, fixedSecret("unused"), nil)
	if out.err != nil {
		t.Fatalf("Run() error = %v\n%s", out.err, out.output)
	}
	if !out.result.Canceled || out.result.Saved {
		t.Fatalf("result = %+v, want canceled", out.result)
	}
	if strings.Contains(out.output, "existing-key") {
		t.Error("setup output contains the existing API key")
	}
	after, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("config file was modified after abort")
	}
}

func TestSetupRepromptsOnInvalidFolder(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	root := t.TempDir()
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	configPath := filepath.Join(t.TempDir(), "config.json")
	input := "\n" + missing + "\n" + root + "\n\n\n\nn\nn\n2\n\nn\n\n"

	out := runInteractive(t, configPath, input, fixedSecret("secret"), nil)
	if out.err != nil {
		t.Fatalf("Run() error = %v\n%s", out.err, out.output)
	}
	if !strings.Contains(out.output, "Ungültig:") {
		t.Errorf("output does not show the invalid folder: %s", out.output)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.ScanFolders) != 1 || cfg.ScanFolders[0] != root {
		t.Errorf("ScanFolders = %v, want %q", cfg.ScanFolders, root)
	}
}

func TestSetupMigratesInlineKey(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Defaults()
	cfg.ScanFolders = []string{root}
	cfg.APIKey = "inline-secret"
	cfg.StateFile = filepath.Join(t.TempDir(), "state.json")
	cfg.LogFile = ""
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}

	input := "\n\n\n\n\nn\nn\n2\n\nj\nn\nj\n"
	out := runInteractive(t, configPath, input, fixedSecret("unused"), nil)
	if out.err != nil {
		t.Fatalf("Run() error = %v\n%s", out.err, out.output)
	}
	if !out.result.Saved {
		t.Fatalf("result = %+v", out.result)
	}
	if strings.Contains(out.output, "inline-secret") {
		t.Fatal("setup output contains the inline key")
	}
	saved, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if saved.APIKey != "" {
		t.Error("inline API key was not removed")
	}
	if saved.APIKeyFile == "" {
		t.Fatal("api_key_file is empty after migration")
	}
	keyData, err := os.ReadFile(saved.APIKeyFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(keyData) != "inline-secret" {
		t.Error("migrated key file has the wrong content")
	}
	configData, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(configData), "inline-secret") {
		t.Error("config file still contains the inline key")
	}
}

func TestSetupTestsConnectionWithoutUpload(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "env-secret")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	input := "https://example.test/api/releases\n" + root + "\n\n\n\nn\nn\n1\nj\n\n"
	var testedURL string
	conn := func(ctx context.Context, baseURL string) error {
		testedURL = baseURL
		return nil
	}

	out := runInteractive(t, configPath, input, fixedSecret("unused"), conn)
	if out.err != nil {
		t.Fatalf("Run() error = %v\n%s", out.err, out.output)
	}
	if testedURL != "https://example.test/api/releases" {
		t.Errorf("tested URL = %q", testedURL)
	}
	if !strings.Contains(out.output, "API erreichbar") {
		t.Errorf("output = %s", out.output)
	}
}

func TestSetupNonInteractiveMissingConfig(t *testing.T) {
	var output bytes.Buffer
	result, err := Run(Options{
		ConfigPath:  filepath.Join(t.TempDir(), "missing.json"),
		Out:         &output,
		Interactive: false,
	})
	if !errors.Is(err, ErrIncomplete) {
		t.Fatalf("Run() error = %v, want ErrIncomplete", err)
	}
	if result.Saved || result.Complete {
		t.Errorf("result = %+v", result)
	}
	message := err.Error() + output.String()
	if !strings.Contains(message, "interaktive Eingabe") || !strings.Contains(message, "Konfigurationsdatei fehlt") {
		t.Errorf("message = %q", message)
	}
}

func TestSetupNonInteractiveCompleteConfig(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "env-secret")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Defaults()
	cfg.ScanFolders = []string{root}
	cfg.StateFile = filepath.Join(t.TempDir(), "state.json")
	cfg.LogFile = ""
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	result, err := Run(Options{ConfigPath: configPath, Out: &output, Interactive: false})
	if err != nil {
		t.Fatalf("Run() error = %v (%s)", err, output.String())
	}
	if !result.Complete || result.Saved {
		t.Errorf("result = %+v", result)
	}
	after, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("non-interactive setup modified the config")
	}
}

func TestSetupNonInteractiveMissingKey(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Defaults()
	cfg.ScanFolders = []string{root}
	cfg.StateFile = filepath.Join(t.TempDir(), "state.json")
	cfg.LogFile = ""
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}

	_, err := Run(Options{ConfigPath: configPath, Out: &bytes.Buffer{}, Interactive: false})
	if !errors.Is(err, ErrIncomplete) {
		t.Fatalf("Run() error = %v, want ErrIncomplete", err)
	}
	if !strings.Contains(err.Error(), "API key") {
		t.Errorf("error = %v, want API key hint", err)
	}
}

func TestSetupNonInteractiveMissingScanFolder(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "env-secret")
	missing := filepath.Join(t.TempDir(), "missing-downloads")
	configPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Defaults()
	cfg.ScanFolders = []string{missing}
	cfg.StateFile = filepath.Join(t.TempDir(), "state.json")
	cfg.LogFile = ""
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}

	_, err := Run(Options{ConfigPath: configPath, Out: &bytes.Buffer{}, Interactive: false})
	if !errors.Is(err, ErrIncomplete) {
		t.Fatalf("Run() error = %v, want ErrIncomplete", err)
	}
	if !strings.Contains(err.Error(), "Scan-Ordner") {
		t.Errorf("error = %v, want scan folder hint", err)
	}
}

func TestSetupNonInteractiveInvalidMediaInfoPath(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "env-secret")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Defaults()
	cfg.ScanFolders = []string{root}
	cfg.MediaInfoPath = filepath.Join(t.TempDir(), "missing-mediainfo")
	cfg.StateFile = filepath.Join(t.TempDir(), "state.json")
	cfg.LogFile = ""
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}

	_, err := Run(Options{ConfigPath: configPath, Out: &bytes.Buffer{}, Interactive: false})
	if !errors.Is(err, ErrIncomplete) {
		t.Fatalf("Run() error = %v, want ErrIncomplete", err)
	}
	if !strings.Contains(err.Error(), "MediaInfo-Programm") {
		t.Errorf("error = %v, want MediaInfo hint", err)
	}
}

func TestSetupInvalidExistingConfigAborts(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(configPath, []byte("{invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	out := runInteractive(t, configPath, "n\n", fixedSecret("unused"), nil)
	if out.err != nil {
		t.Fatalf("Run() error = %v\n%s", out.err, out.output)
	}
	if !out.result.Canceled {
		t.Fatalf("result = %+v, want canceled", out.result)
	}
	after, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("invalid config was modified")
	}
}

func TestSetupEOFCancels(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	out := runInteractive(t, configPath, "", fixedSecret("unused"), nil)
	if out.err != nil {
		t.Fatalf("Run() error = %v", out.err)
	}
	if !out.result.Canceled || out.result.Saved {
		t.Errorf("result = %+v", out.result)
	}
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Error("config file was created after EOF")
	}
}

func TestParseSize(t *testing.T) {
	tests := []struct {
		value string
		want  int64
		ok    bool
	}{
		{"0", 0, true},
		{"1024", 1024, true},
		{"1KB", 1 << 10, true},
		{"512MB", 512 << 20, true},
		{"8GB", 8 << 30, true},
		{"8GiB", 8 << 30, true},
		{"1.5GB", 3 << 29, true},
		{"-1", 0, false},
		{"abc", 0, false},
	}
	for _, test := range tests {
		got, err := parseSize(test.value)
		if test.ok && err != nil {
			t.Errorf("parseSize(%q) error = %v", test.value, err)
			continue
		}
		if !test.ok && err == nil {
			t.Errorf("parseSize(%q) = %d, want error", test.value, got)
			continue
		}
		if test.ok && got != test.want {
			t.Errorf("parseSize(%q) = %d, want %d", test.value, got, test.want)
		}
	}
}

func TestParseUploads(t *testing.T) {
	nfo, media, list, err := parseUploads("nfo,mediainfo,filelist")
	if err != nil || !nfo || !media || !list {
		t.Fatalf("parseUploads() = %v %v %v %v", nfo, media, list, err)
	}
	nfo, media, list, err = parseUploads("alle")
	if err != nil || !nfo || !media || !list {
		t.Fatalf("parseUploads(alle) = %v %v %v %v", nfo, media, list, err)
	}
	if _, _, _, err := parseUploads("nfo,bogus"); err == nil {
		t.Error("parseUploads accepted an unknown type")
	}
	if _, _, _, err := parseUploads(""); err == nil {
		t.Error("parseUploads accepted an empty value")
	}
}

func TestValidateFolderListRejectsFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateFolderList(file); err == nil {
		t.Error("validateFolderList accepted a file")
	}
	if err := validateFolderList(dir); err != nil {
		t.Errorf("validateFolderList(dir) = %v", err)
	}
}

func TestFormatSize(t *testing.T) {
	if got := formatSize(8 << 30); got != "8GiB" {
		t.Errorf("formatSize(8GiB) = %q", got)
	}
	if got := formatSize(0); got != "0" {
		t.Errorf("formatSize(0) = %q", got)
	}
	if got := formatSize(1536); got != "1536" {
		t.Errorf("formatSize(1536) = %q", got)
	}
}

func TestSetupDoesNotStoreInlineKeyWhenEnvChosen(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "env-secret")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Defaults()
	cfg.ScanFolders = []string{root}
	cfg.APIKey = "inline-secret"
	cfg.StateFile = filepath.Join(t.TempDir(), "state.json")
	cfg.LogFile = ""
	if err := config.Save(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	input := "\n\n\n\n\nn\nn\n1\nn\nj\n"
	out := runInteractive(t, configPath, input, fixedSecret("unused"), nil)
	if out.err != nil {
		t.Fatalf("Run() error = %v\n%s", out.err, out.output)
	}
	saved, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if saved.APIKey != "" {
		t.Error("inline key was not removed")
	}
	if strings.Contains(out.output, "inline-secret") || strings.Contains(out.output, "env-secret") {
		t.Error("setup output contains a key")
	}
}

func TestSetupWritesKeyFileOnlyAfterConfirmation(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	keyPath := filepath.Join(t.TempDir(), "new-key.txt")
	input := "\n" + root + "\n\n\n\nn\nn\n2\n" + keyPath + "\nn\n\n"
	out := runInteractive(t, configPath, input, fixedSecret("secret"), nil)
	if out.err != nil {
		t.Fatalf("Run() error = %v\n%s", out.err, out.output)
	}
	if !out.result.Saved {
		t.Fatalf("result = %+v", out.result)
	}
	if _, err := os.Stat(keyPath); err != nil {
		t.Fatalf("key file was not written: %v", err)
	}

	// Same flow but abort at the final save prompt: the key file must not be created.
	keyPath2 := filepath.Join(t.TempDir(), "aborted-key.txt")
	configPath2 := filepath.Join(t.TempDir(), "config2.json")
	input2 := "\n" + root + "\n\n\n\nn\nn\n2\n" + keyPath2 + "\nn\nn\n"
	out2 := runInteractive(t, configPath2, input2, fixedSecret("secret"), nil)
	if out2.err != nil {
		t.Fatalf("Run() error = %v\n%s", out2.err, out2.output)
	}
	if !out2.result.Canceled {
		t.Fatalf("result = %+v, want canceled", out2.result)
	}
	if _, err := os.Stat(keyPath2); !os.IsNotExist(err) {
		t.Error("key file was created despite canceling")
	}
}

func TestSetupSummaryDoesNotExposeKey(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	secret := "very-secret-value"
	input := "\n" + root + "\n\n\n\nn\nn\n2\n\nn\n\n"
	out := runInteractive(t, configPath, input, fixedSecret(secret), nil)
	if out.err != nil {
		t.Fatal(out.err)
	}
	if strings.Contains(out.output, secret) {
		t.Fatal("summary contains the key")
	}
	if !strings.Contains(out.output, "API-Key: Key-Datei") {
		t.Errorf("summary does not show the key source: %s", out.output)
	}
}

func TestSetupOutputUsesNoSecretInErrors(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	secret := "secret-in-error"
	input := "\n" + root + "\n\n\n\nn\nn\n2\n\nj\n\n"
	out := runInteractive(t, configPath, input, fixedSecret(secret), func(context.Context, string) error {
		return fmt.Errorf("connection failed")
	})
	if out.err != nil {
		t.Fatal(out.err)
	}
	if !strings.Contains(out.output, "Verbindungstest fehlgeschlagen") {
		t.Errorf("connection failure was not reported: %s", out.output)
	}
	if strings.Contains(out.output, secret) {
		t.Error("output contains the key")
	}
}
