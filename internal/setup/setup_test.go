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
	"crowdnfo-cli/internal/i18n"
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

type setupAnswers struct {
	language    string
	languageSet bool
	apiURL      string
	folders     string
	nfo         string
	media       string
	fileList    string
	category    string
	mediaBin    string
	hash        string
	advanced    string
	test        string
	save        string
}

func defaultAnswers(folder string) setupAnswers {
	return setupAnswers{
		folders:  folder,
		hash:     "n",
		advanced: "n",
		test:     "n",
	}
}

func newAnswers(folder string) setupAnswers {
	a := defaultAnswers(folder)
	a.languageSet = true
	return a
}

func (a setupAnswers) input() string {
	values := make([]string, 0, 12)
	if a.languageSet {
		values = append(values, a.language)
	}
	values = append(values,
		a.apiURL, a.folders, a.nfo, a.media, a.fileList, a.category, a.mediaBin,
		a.hash, a.advanced, a.test, a.save,
	)
	return strings.Join(values, "\n") + "\n"
}

func TestSetupCreatesConfigAndKeyFile(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	input := newAnswers(root).input()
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
	for name, path := range map[string]string{
		"state_file":   cfg.StateFile,
		"status_file":  cfg.StatusFile,
		"log_file":     cfg.LogFile,
		"api_key_file": cfg.APIKeyFile,
	} {
		if path != "" && !filepath.IsAbs(path) {
			t.Errorf("%s = %q, want an absolute path", name, path)
		}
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

func TestSetupStoresEnvironmentKeyInFile(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "env-secret")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	secretCalls := 0

	out := runInteractive(t, configPath, newAnswers(root).input(), func() (string, error) {
		secretCalls++
		return "", nil
	}, nil)
	if out.err != nil {
		t.Fatalf("Run() error = %v\n%s", out.err, out.output)
	}
	if secretCalls != 1 {
		t.Errorf("secret reader was called %d times, want one optional prompt", secretCalls)
	}
	if strings.Contains(out.output, "env-secret") {
		t.Error("setup output contains the environment key")
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "" || cfg.APIKeyFile == "" {
		t.Errorf("config key storage: api_key=%q api_key_file=%q", cfg.APIKey, cfg.APIKeyFile)
	}
	keyData, err := os.ReadFile(cfg.APIKeyFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(keyData) != "env-secret" {
		t.Error("environment key was not migrated to the key file")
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

	input := func() string {
		a := defaultAnswers("")
		a.save = "n"
		return a.input()
	}()
	out := runInteractive(t, configPath, input, fixedSecret(""), nil)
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
	a := newAnswers(root)
	a.folders = missing + "\n" + root
	input := a.input()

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

	a := defaultAnswers("")
	a.save = "j"
	out := runInteractive(t, configPath, a.input(), fixedSecret(""), nil)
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
	a := newAnswers(root)
	a.apiURL = "https://example.test/api/releases"
	a.test = "j"
	input := a.input()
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

func TestSetupEnglishLanguageSelection(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	t.Setenv("CROWDNFO_LANG", "")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	a := newAnswers(root)
	a.language = "2"
	out := runInteractive(t, configPath, a.input(), fixedSecret("secret"), nil)
	if out.err != nil {
		t.Fatalf("Run() error = %v\n%s", out.err, out.output)
	}
	if !out.result.Saved || out.result.Language != i18n.English {
		t.Fatalf("result = %+v", out.result)
	}
	for _, want := range []string{"CrowdNFO CLI – Setup", "1. API access", "Scan folders", "5. Summary:", "Saved:"} {
		if !strings.Contains(out.output, want) {
			t.Errorf("English setup output missing %q:\n%s", want, out.output)
		}
	}
	for _, unwanted := range []string{"Einrichtung", "Konfiguration", "Zusammenfassung", "Nächste Schritte"} {
		if strings.Contains(out.output, unwanted) {
			t.Errorf("German text %q in English setup output:\n%s", unwanted, out.output)
		}
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Language != "en" {
		t.Errorf("language = %q, want en", cfg.Language)
	}
}

func TestSetupNonInteractiveEnglish(t *testing.T) {
	t.Setenv("CROWDNFO_LANG", "")
	configPath := filepath.Join(t.TempDir(), "missing.json")
	var output bytes.Buffer
	_, err := Run(Options{
		ConfigPath:  configPath,
		Out:         &output,
		Interactive: false,
		Language:    "en",
	})
	if err == nil {
		t.Fatal("Run() = nil error, want incomplete setup")
	}
	if !strings.Contains(err.Error(), "Setup requires interactive input") {
		t.Errorf("English non-interactive error = %v", err)
	}
	if strings.Contains(err.Error(), "interaktive Eingabe") {
		t.Errorf("German text in English non-interactive error: %v", err)
	}
}

func TestSetupWritesKeyFileOnlyAfterConfirmation(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	root := t.TempDir()
	configDir := t.TempDir()
	configPath := filepath.Join(configDir, "config.json")
	out := runInteractive(t, configPath, newAnswers(root).input(), fixedSecret("secret"), nil)
	if out.err != nil {
		t.Fatalf("Run() error = %v\n%s", out.err, out.output)
	}
	if !out.result.Saved {
		t.Fatalf("result = %+v", out.result)
	}
	keyPath := filepath.Join(configDir, "api-key.txt")
	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("key file was not written: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		t.Errorf("key file mode = %04o, want no group/other access", info.Mode().Perm())
	}

	// Same flow but abort at the final save prompt: the key file must not be created.
	configDir2 := t.TempDir()
	configPath2 := filepath.Join(configDir2, "config2.json")
	a := newAnswers(root)
	a.save = "n"
	out2 := runInteractive(t, configPath2, a.input(), fixedSecret("secret"), nil)
	if out2.err != nil {
		t.Fatalf("Run() error = %v\n%s", out2.err, out2.output)
	}
	if !out2.result.Canceled {
		t.Fatalf("result = %+v, want canceled", out2.result)
	}
	if _, err := os.Stat(filepath.Join(configDir2, "api-key.txt")); !os.IsNotExist(err) {
		t.Error("key file was created despite canceling")
	}
}

func TestSetupSummaryDoesNotExposeKey(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	secret := "very-secret-value"
	out := runInteractive(t, configPath, newAnswers(root).input(), fixedSecret(secret), nil)
	if out.err != nil {
		t.Fatal(out.err)
	}
	if strings.Contains(out.output, secret) {
		t.Fatal("summary contains the key")
	}
	if !strings.Contains(out.output, "api-key.txt") {
		t.Errorf("summary does not show the key file: %s", out.output)
	}
}

func TestSetupOutputUsesNoSecretInErrors(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	secret := "secret-in-error"
	a := newAnswers(root)
	a.test = "j"
	out := runInteractive(t, configPath, a.input(), fixedSecret(secret), func(context.Context, string) error {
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
