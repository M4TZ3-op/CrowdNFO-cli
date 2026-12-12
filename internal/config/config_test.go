package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"crowdnfo-cli/internal/i18n"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "crowdnfo-cli.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadAppliesDefaults(t *testing.T) {
	path := writeConfig(t, `{"scan_folders":["/data/downloads"]}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.APIBaseURL != "https://crowdnfo.net/api/releases" {
		t.Errorf("APIBaseURL = %q", cfg.APIBaseURL)
	}
	if !cfg.UploadNFO || !cfg.UploadMediaInfo || !cfg.UploadFileList {
		t.Error("upload defaults should be enabled")
	}
	if cfg.RetryMaxAttempts != 4 {
		t.Errorf("RetryMaxAttempts = %d", cfg.RetryMaxAttempts)
	}
	if cfg.FailureBackoffInitialMinutes != 1 || cfg.FailureBackoffMaxMinutes != 60 {
		t.Errorf("failure backoff defaults = %d/%d", cfg.FailureBackoffInitialMinutes, cfg.FailureBackoffMaxMinutes)
	}
	if cfg.WatchHeartbeatSeconds != 3600 {
		t.Errorf("WatchHeartbeatSeconds = %d", cfg.WatchHeartbeatSeconds)
	}
	if cfg.WebhookTimeoutSeconds != 10 {
		t.Errorf("WebhookTimeoutSeconds = %d", cfg.WebhookTimeoutSeconds)
	}
	if cfg.StatusFile != "" {
		t.Errorf("StatusFile = %q, want empty", cfg.StatusFile)
	}
	wantState := filepath.Join(filepath.Dir(path), "crowdnfo-cli-state.json")
	if cfg.StateFile != wantState {
		t.Errorf("StateFile = %q, want %q", cfg.StateFile, wantState)
	}
}

func TestLoadRejectsUnknownKeys(t *testing.T) {
	path := writeConfig(t, `{"scan_folders":["/tmp"],"unknown_key":true}`)
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "unknown_key") {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestLoadRejectsTrailingContent(t *testing.T) {
	path := writeConfig(t, `{"scan_folders":["/tmp"]} {}`)
	if _, err := Load(path); err == nil {
		t.Fatal("Load() accepted trailing content")
	}
}

func TestLoadRejectsEmptyFile(t *testing.T) {
	path := writeConfig(t, "  \n")
	if _, err := Load(path); err == nil {
		t.Fatal("Load() accepted an empty file")
	}
}

func TestValidateRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		reason string
	}{
		{"no folders", func(c *Config) { c.ScanFolders = nil }, "no scan folders"},
		{"bad category", func(c *Config) { c.Category = "Filme" }, "invalid category"},
		{"bad language", func(c *Config) { c.Language = "fr" }, "invalid language"},
		{"bad mapping", func(c *Config) {
			c.CategoryMappings = []CategoryMapping{{Category: "Filme", Keywords: []string{"x"}}}
		}, "invalid category"},
		{"empty keywords", func(c *Config) {
			c.CategoryMappings = []CategoryMapping{{Category: "TV"}}
		}, "at least one keyword"},
		{"bad url", func(c *Config) { c.APIBaseURL = "crowdnfo.net" }, "scheme"},
		{"bad retries", func(c *Config) { c.RetryMaxAttempts = 0 }, "at least 1"},
		{"bad interval", func(c *Config) { c.WatchIntervalSeconds = 0 }, "at least 1"},
		{"negative hash limit", func(c *Config) { c.MaxHashFileSizeBytes = -1 }, "negative"},
		{"empty ignore", func(c *Config) { c.FileListIgnore = []string{"  "} }, "filelist_ignore"},
		{"invalid ignore", func(c *Config) { c.FileListIgnore = []string{"["} }, "not a valid pattern"},
		{"invalid webhook", func(c *Config) { c.WebhookURL = "ftp://example.com/hook" }, "webhook_url"},
		{"invalid backoff", func(c *Config) {
			c.FailureBackoffInitialMinutes = 10
			c.FailureBackoffMaxMinutes = 5
		}, "failure_backoff_max_minutes"},
		{"negative heartbeat", func(c *Config) { c.WatchHeartbeatSeconds = -1 }, "watch_heartbeat_seconds"},
		{"blank status file", func(c *Config) { c.StatusFile = "   " }, "status_file"},
		{"state/log collision", func(c *Config) {
			c.StateFile = "same.json"
			c.LogFile = "same.json"
		}, "must point to different files"},
		{"state/status collision", func(c *Config) {
			c.StateFile = "same.json"
			c.StatusFile = "same.json"
		}, "must point to different files"},
	}
	for _, test := range tests {
		cfg := Defaults()
		cfg.ScanFolders = []string{"/tmp"}
		test.mutate(cfg)
		err := cfg.Validate()
		if err == nil {
			t.Errorf("%s: Validate() = nil", test.name)
			continue
		}
		if !strings.Contains(err.Error(), test.reason) {
			t.Errorf("%s: error = %q, want it to mention %q", test.name, err, test.reason)
		}
	}
}

func TestValidateLocalizedGerman(t *testing.T) {
	cfg := Defaults()
	cfg.ScanFolders = nil
	err := cfg.ValidateLocalized(i18n.New(i18n.German))
	if err == nil || !strings.Contains(err.Error(), "Scan-Ordner") {
		t.Errorf("German validation error = %v", err)
	}
}

func TestResolveAPIKeyPrecedence(t *testing.T) {
	t.Setenv("CROWDNFO_TEST_KEY", "from-env")
	cfg := Defaults()
	cfg.APIKeyEnv = "CROWDNFO_TEST_KEY"
	cfg.APIKey = "from-config"
	keyFile := filepath.Join(t.TempDir(), "key.txt")
	if err := os.WriteFile(keyFile, []byte("from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.APIKeyFile = keyFile

	key, source, err := cfg.ResolveAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if key != "from-env" || !strings.Contains(source, "environment") {
		t.Errorf("key = %q, source = %q", key, source)
	}

	t.Setenv("CROWDNFO_TEST_KEY", "")
	key, source, err = cfg.ResolveAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if key != "from-file" || !strings.Contains(source, "file") {
		t.Errorf("key = %q, source = %q", key, source)
	}

	cfg.APIKeyFile = ""
	key, source, err = cfg.ResolveAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if key != "from-config" || !strings.Contains(source, "config") {
		t.Errorf("key = %q, source = %q", key, source)
	}

	cfg.APIKey = ""
	if _, _, err := cfg.ResolveAPIKey(); err == nil || !strings.Contains(err.Error(), "CROWDNFO_TEST_KEY") {
		t.Fatalf("ResolveAPIKey() error = %v", err)
	}
}

func TestResolveAPIKeyRejectsEmptyFile(t *testing.T) {
	cfg := Defaults()
	cfg.APIKeyEnv = "CROWDNFO_TEST_EMPTY_KEY"
	t.Setenv("CROWDNFO_TEST_EMPTY_KEY", "")
	keyFile := filepath.Join(t.TempDir(), "key.txt")
	if err := os.WriteFile(keyFile, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.APIKeyFile = keyFile
	if _, _, err := cfg.ResolveAPIKey(); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("ResolveAPIKey() error = %v", err)
	}
}

func TestResolveCategoryUsesOrderedMappings(t *testing.T) {
	cfg := Defaults()
	cfg.Category = "Other"
	cfg.CategoryMappings = []CategoryMapping{
		{Category: "TV", Keywords: []string{"sonarr", "tv"}},
		{Category: "Movies", Keywords: []string{"movies"}},
	}

	tests := []struct {
		relative string
		name     string
		want     string
	}{
		{"tv/Show.S01E01-GRP", "Show.S01E01-GRP", "TV"},
		{"Movies/Film.2024-GRP", "Film.2024-GRP", "Movies"},
		{"downloads/Film.2024-GRP", "Film.2024-GRP", "Other"},
	}
	for _, test := range tests {
		if got := cfg.ResolveCategory(test.relative, test.name); got != test.want {
			t.Errorf("ResolveCategory(%q) = %q, want %q", test.relative, got, test.want)
		}
	}

	cfg.Category = ""
	if got := cfg.ResolveCategory("unknown/Release", "Release"); got != "" {
		t.Errorf("ResolveCategory without fallback = %q, want empty", got)
	}
}

func TestLoadResolvesStatusFile(t *testing.T) {
	path := writeConfig(t, `{"scan_folders":["/tmp"],"status_file":"status.json","webhook_url":"https://example.com/hook"}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(filepath.Dir(path), "status.json")
	if cfg.StatusFile != want {
		t.Errorf("StatusFile = %q, want %q", cfg.StatusFile, want)
	}
	if cfg.WebhookURL != "https://example.com/hook" {
		t.Errorf("WebhookURL = %q", cfg.WebhookURL)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	cfg := Defaults()
	cfg.ScanFolders = []string{"/data/downloads"}
	cfg.Category = "TV"
	cfg.APIKeyFile = filepath.Join(t.TempDir(), "key.txt")
	cfg.StatusFile = filepath.Join(t.TempDir(), "status.json")
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.ScanFolders) != 1 || loaded.ScanFolders[0] != "/data/downloads" {
		t.Errorf("ScanFolders = %v", loaded.ScanFolders)
	}
	if loaded.Category != "TV" || loaded.APIKeyFile != cfg.APIKeyFile || loaded.StatusFile != cfg.StatusFile {
		t.Errorf("loaded = %+v", loaded)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("config mode = %04o, want 0600", info.Mode().Perm())
		}
	}
}

func TestCategoriesSorted(t *testing.T) {
	categories := Categories()
	if len(categories) != 9 {
		t.Fatalf("Categories() = %v", categories)
	}
	for i := 1; i < len(categories); i++ {
		if categories[i-1] >= categories[i] {
			t.Errorf("Categories() is not sorted: %v", categories)
		}
	}
	for _, category := range categories {
		if !IsValidCategory(category) {
			t.Errorf("IsValidCategory(%q) = false", category)
		}
	}
	if !IsValidCategory("") {
		t.Error("IsValidCategory(empty) = false")
	}
	if IsValidCategory("Filme") {
		t.Error("IsValidCategory(Filme) = true")
	}
}

func TestWarningsMentionInlineKey(t *testing.T) {
	path := writeConfig(t, `{"scan_folders":["/tmp"],"api_key":"abc"}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings()) == 0 {
		t.Fatal("Warnings() is empty for an inline API key")
	}
}
