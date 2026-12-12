package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"strings"

	"crowdnfo-cli/internal/i18n"
)

var validCategories = map[string]bool{
	"Movies":     true,
	"TV":         true,
	"Games":      true,
	"Software":   true,
	"Music":      true,
	"Books":      true,
	"Audiobooks": true,
	"Other":      true,
	"Unknown":    true,
}

// CategoryMapping maps keywords found in the path below a scan folder to an API category.
type CategoryMapping struct {
	Category string   `json:"category"`
	Keywords []string `json:"keywords"`
}

type Config struct {
	ScanFolders []string `json:"scan_folders"`

	Language string `json:"language"`

	APIBaseURL string `json:"api_base_url"`
	APIKeyEnv  string `json:"api_key_env"`
	APIKeyFile string `json:"api_key_file"`
	APIKey     string `json:"api_key"`

	Category         string            `json:"category"`
	CategoryMappings []CategoryMapping `json:"category_mappings"`

	UploadNFO       bool `json:"upload_nfo"`
	UploadMediaInfo bool `json:"upload_mediainfo"`
	UploadFileList  bool `json:"upload_filelist"`

	FileListIgnore []string `json:"filelist_ignore"`

	MediaInfoPath           string `json:"media_info_path"`
	MediaInfoTimeoutSeconds int    `json:"media_info_timeout_seconds"`

	ComputeFileHash      bool  `json:"compute_file_hash"`
	MaxHashFileSizeBytes int64 `json:"max_hash_file_size_bytes"`

	StateFile  string `json:"state_file"`
	StatusFile string `json:"status_file"`

	WebhookURL            string `json:"webhook_url"`
	WebhookTimeoutSeconds int    `json:"webhook_timeout_seconds"`

	FailureBackoffInitialMinutes int `json:"failure_backoff_initial_minutes"`
	FailureBackoffMaxMinutes     int `json:"failure_backoff_max_minutes"`
	WatchHeartbeatSeconds        int `json:"watch_heartbeat_seconds"`

	LogFile         string `json:"log_file"`
	LogMaxSizeBytes int64  `json:"log_max_size_bytes"`
	LogMaxBackups   int    `json:"log_max_backups"`

	WatchIntervalSeconds  int `json:"watch_interval_seconds"`
	FileStableSeconds     int `json:"file_stable_seconds"`
	RequestTimeoutSeconds int `json:"request_timeout_seconds"`

	RetryMaxAttempts      int `json:"retry_max_attempts"`
	RetryInitialBackoffMS int `json:"retry_initial_backoff_ms"`
	RetryMaxBackoffMS     int `json:"retry_max_backoff_ms"`

	path    string
	baseDir string
}

func Defaults() *Config {
	return &Config{
		Language:                     "de",
		APIBaseURL:                   "https://crowdnfo.net/api/releases",
		APIKeyEnv:                    "CROWDNFO_API_KEY",
		UploadNFO:                    true,
		UploadMediaInfo:              true,
		UploadFileList:               true,
		MediaInfoTimeoutSeconds:      120,
		MaxHashFileSizeBytes:         8 << 30,
		StateFile:                    "crowdnfo-cli-state.json",
		WebhookTimeoutSeconds:        10,
		FailureBackoffInitialMinutes: 1,
		FailureBackoffMaxMinutes:     60,
		WatchHeartbeatSeconds:        3600,
		LogFile:                      "crowdnfo-cli.log",
		LogMaxSizeBytes:              5 << 20,
		LogMaxBackups:                5,
		WatchIntervalSeconds:         60,
		FileStableSeconds:            15,
		RequestTimeoutSeconds:        120,
		RetryMaxAttempts:             4,
		RetryInitialBackoffMS:        1000,
		RetryMaxBackoffMS:            30000,
	}
}

// Load reads the configuration file. Unknown keys are rejected to catch typos.
// Validation is deferred so the caller can apply CLI overrides first.
func Load(path string) (*Config, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("invalid config path %q: %w", path, err)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	data, err = decodeConfigData(data)
	if err != nil {
		return nil, fmt.Errorf("invalid config file %s: %w", abs, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("config file %s is empty", abs)
	}

	cfg := Defaults()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(cfg); err != nil {
		return nil, fmt.Errorf("invalid config file %s: %w", abs, err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, fmt.Errorf("invalid config file %s: unexpected trailing content", abs)
	}
	cfg.path = abs
	cfg.baseDir = filepath.Dir(abs)
	return cfg, nil
}

// SetBaseDir changes the directory that relative state and log paths resolve against.
func (c *Config) SetBaseDir(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("invalid base directory %q: %w", dir, err)
	}
	c.baseDir = abs
	return nil
}

func (c *Config) Path() string { return c.path }

func (c *Config) ResolvePaths() error { return c.resolvePaths() }

// Categories returns the API categories in stable order.
func Categories() []string { return categoryNames() }

// IsValidCategory reports whether value is an allowed API category (or empty).
func IsValidCategory(value string) bool { return value == "" || validCategories[value] }

// Save writes the configuration atomically with mode 0600.
func Save(path string, cfg *Config) error {
	if cfg == nil {
		return fmt.Errorf("config is nil")
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("cannot encode config: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("cannot create config directory %s: %w", dir, err)
	}
	temp, err := os.CreateTemp(dir, ".crowdnfo-config-*")
	if err != nil {
		return fmt.Errorf("cannot create temporary config file: %w", err)
	}
	tempName := temp.Name()
	cleanup := func() {
		temp.Close()
		os.Remove(tempName)
	}
	if err := temp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("cannot set config file permissions: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("cannot write config file: %w", err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("cannot flush config file: %w", err)
	}
	if err := temp.Close(); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("cannot close config file: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("cannot replace config file %s: %w", path, err)
	}
	return nil
}

func (c *Config) Validate() error {
	return c.ValidateLocalized(i18n.New(i18n.English))
}

// ValidateLocalized validates the configuration and returns the first error in
// the selected language.
func (c *Config) ValidateLocalized(tr *i18n.Translator) error {
	if tr == nil {
		tr = i18n.New(i18n.Default)
	}
	if c.Language != "" && c.Language != "de" && c.Language != "en" {
		return fmt.Errorf(tr.T("config.invalid_language"), c.Language)
	}
	if len(c.ScanFolders) == 0 {
		return fmt.Errorf("%s", tr.T("config.no_folders"))
	}
	for i, folder := range c.ScanFolders {
		if strings.TrimSpace(folder) == "" {
			return fmt.Errorf(tr.T("config.folder_empty"), i)
		}
	}

	parsed, err := url.Parse(c.APIBaseURL)
	if err != nil {
		return fmt.Errorf(tr.T("config.api_url_invalid"), c.APIBaseURL, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf(tr.T("config.api_url_scheme"), c.APIBaseURL)
	}
	if parsed.Host == "" {
		return fmt.Errorf(tr.T("config.api_url_host"), c.APIBaseURL)
	}
	c.APIBaseURL = strings.TrimRight(c.APIBaseURL, "/")

	if strings.TrimSpace(c.APIKeyEnv) == "" {
		return fmt.Errorf("%s", tr.T("config.api_key_env_empty"))
	}
	if c.Category != "" && !validCategories[c.Category] {
		return fmt.Errorf(tr.T("config.category_invalid"), c.Category, strings.Join(categoryNames(), ", "))
	}
	c.WebhookURL = strings.TrimSpace(c.WebhookURL)
	for i, mapping := range c.CategoryMappings {
		if !validCategories[mapping.Category] {
			return fmt.Errorf(tr.T("config.mapping_category"), i, mapping.Category)
		}
		if len(mapping.Keywords) == 0 {
			return fmt.Errorf(tr.T("config.mapping_keywords"), i)
		}
		for j, keyword := range mapping.Keywords {
			if strings.TrimSpace(keyword) == "" {
				return fmt.Errorf(tr.T("config.mapping_keyword_empty"), i, j)
			}
		}
	}

	if c.MediaInfoTimeoutSeconds <= 0 {
		return fmt.Errorf("%s", tr.T("config.mediainfo_timeout"))
	}
	for i, pattern := range c.FileListIgnore {
		normalized := strings.ReplaceAll(strings.TrimSpace(pattern), "\\", "/")
		probe := strings.TrimSuffix(normalized, "/")
		if probe == "" {
			return fmt.Errorf(tr.T("config.ignore_empty"), i)
		}
		if _, err := pathpkg.Match(probe, "probe"); err != nil {
			return fmt.Errorf(tr.T("config.ignore_invalid"), i, pattern)
		}
	}
	if c.MaxHashFileSizeBytes < 0 {
		return fmt.Errorf("%s", tr.T("config.hash_negative"))
	}
	if c.RequestTimeoutSeconds <= 0 {
		return fmt.Errorf("%s", tr.T("config.request_timeout"))
	}
	if c.RetryMaxAttempts < 1 {
		return fmt.Errorf("%s", tr.T("config.retry_attempts"))
	}
	if c.RetryInitialBackoffMS < 0 || c.RetryMaxBackoffMS < 0 {
		return fmt.Errorf("%s", tr.T("config.retry_backoff"))
	}
	if c.WatchIntervalSeconds < 1 {
		return fmt.Errorf("%s", tr.T("config.watch_interval"))
	}
	if c.FileStableSeconds < 0 {
		return fmt.Errorf("%s", tr.T("config.stable_negative"))
	}
	if c.LogMaxSizeBytes < 0 || c.LogMaxBackups < 0 {
		return fmt.Errorf("%s", tr.T("config.log_values"))
	}
	if strings.TrimSpace(c.StateFile) == "" {
		return fmt.Errorf("%s", tr.T("config.state_empty"))
	}
	if c.StatusFile != "" && strings.TrimSpace(c.StatusFile) == "" {
		return fmt.Errorf("%s", tr.T("config.status_empty"))
	}
	if strings.TrimSpace(c.WebhookURL) != "" {
		webhookURL, err := url.Parse(c.WebhookURL)
		if err != nil {
			return fmt.Errorf(tr.T("config.webhook_invalid"), c.WebhookURL, err)
		}
		if webhookURL.Scheme != "http" && webhookURL.Scheme != "https" {
			return fmt.Errorf(tr.T("config.webhook_scheme"), c.WebhookURL)
		}
		if webhookURL.Host == "" {
			return fmt.Errorf(tr.T("config.webhook_host"), c.WebhookURL)
		}
	}
	if c.WebhookTimeoutSeconds <= 0 {
		return fmt.Errorf("%s", tr.T("config.webhook_timeout"))
	}
	if c.FailureBackoffInitialMinutes <= 0 {
		return fmt.Errorf("%s", tr.T("config.backoff_initial"))
	}
	if c.FailureBackoffMaxMinutes < c.FailureBackoffInitialMinutes {
		return fmt.Errorf("%s", tr.T("config.backoff_max"))
	}
	if c.WatchHeartbeatSeconds < 0 {
		return fmt.Errorf("%s", tr.T("config.heartbeat_negative"))
	}

	if err := c.resolvePaths(); err != nil {
		return err
	}
	if c.LogFile != "" && samePath(c.StateFile, c.LogFile) {
		return fmt.Errorf("%s", tr.T("config.same_state_log"))
	}
	if c.StatusFile != "" && samePath(c.StateFile, c.StatusFile) {
		return fmt.Errorf("%s", tr.T("config.same_state_status"))
	}
	if c.StatusFile != "" && c.LogFile != "" && samePath(c.StatusFile, c.LogFile) {
		return fmt.Errorf("%s", tr.T("config.same_status_log"))
	}
	return nil
}

func samePath(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func (c *Config) resolvePaths() error {
	base := c.baseDir
	if base == "" {
		wd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("cannot determine working directory: %w", err)
		}
		base = wd
	}
	resolve := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(base, p)
	}
	c.StateFile = resolve(c.StateFile)
	c.StatusFile = resolve(c.StatusFile)
	c.LogFile = resolve(c.LogFile)
	c.APIKeyFile = resolve(c.APIKeyFile)
	return nil
}

// ResolveAPIKey returns the key and a human readable source. The key itself is never logged.
func (c *Config) ResolveAPIKey() (string, string, error) {
	if name := strings.TrimSpace(c.APIKeyEnv); name != "" {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return value, "environment variable " + name, nil
		}
	}
	if c.APIKeyFile != "" {
		data, err := os.ReadFile(c.APIKeyFile)
		if err != nil {
			return "", "", fmt.Errorf("cannot read api_key_file %s: %w", c.APIKeyFile, err)
		}
		value := strings.TrimSpace(string(data))
		if value == "" {
			return "", "", fmt.Errorf("api_key_file %s is empty", c.APIKeyFile)
		}
		return value, "file " + c.APIKeyFile, nil
	}
	if value := strings.TrimSpace(c.APIKey); value != "" {
		return value, "config file", nil
	}
	return "", "", fmt.Errorf("no API key configured: set environment variable %s or configure api_key_file", c.APIKeyEnv)
}

// ResolveCategory maps the path below the scan folder to an API category.
// It returns an empty string when no mapping matches and no fallback is configured.
func (c *Config) ResolveCategory(relativePath, releaseName string) string {
	text := strings.ToLower(filepath.ToSlash(relativePath))
	if text == "" || text == "." {
		text = strings.ToLower(releaseName)
	}
	for _, mapping := range c.CategoryMappings {
		for _, keyword := range mapping.Keywords {
			if strings.Contains(text, strings.ToLower(strings.TrimSpace(keyword))) {
				return mapping.Category
			}
		}
	}
	return c.Category
}

func (c *Config) Warnings() []string {
	return c.WarningsLocalized(i18n.New(i18n.English))
}

// WarningsLocalized returns security warnings in the selected language.
func (c *Config) WarningsLocalized(tr *i18n.Translator) []string {
	if tr == nil {
		tr = i18n.New(i18n.Default)
	}
	var warnings []string
	if strings.TrimSpace(c.APIKey) != "" {
		warnings = append(warnings, tr.T("config.warn.inline_key"))
		if runtime.GOOS != "windows" && c.path != "" {
			if info, err := os.Stat(c.path); err == nil && info.Mode().Perm()&0o077 != 0 {
				warnings = append(warnings, tr.T("config.warn.permissions", c.path, info.Mode().Perm()))
			}
		}
	}
	return warnings
}

func categoryNames() []string {
	names := make([]string, 0, len(validCategories))
	for name := range validCategories {
		names = append(names, name)
	}
	for i := 0; i < len(names); i++ {
		for j := i + 1; j < len(names); j++ {
			if names[j] < names[i] {
				names[i], names[j] = names[j], names[i]
			}
		}
	}
	return names
}
