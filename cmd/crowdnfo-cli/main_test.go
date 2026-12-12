package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"crowdnfo-cli/internal/config"
	"crowdnfo-cli/internal/i18n"
	"crowdnfo-cli/internal/state"
)

func writeCLIConfig(t *testing.T, values map[string]any) string {
	t.Helper()
	data, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func createCLIRelease(t *testing.T, root, name string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".nfo"), []byte("<nfo/>"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChooseLanguage(t *testing.T) {
	var output bytes.Buffer
	language, err := chooseLanguage(strings.NewReader("2\n"), &output, i18n.German)
	if err != nil || language != i18n.English {
		t.Fatalf("chooseLanguage = %v, %v", language, err)
	}
	if !strings.Contains(output.String(), "Deutsch") || !strings.Contains(output.String(), "English") {
		t.Errorf("language prompt = %q", output.String())
	}
	language, err = chooseLanguage(strings.NewReader("\n"), &output, i18n.English)
	if err != nil || language != i18n.English {
		t.Fatalf("default language = %v, %v", language, err)
	}
}

func TestGlobalLanguageFlagBeforeCommand(t *testing.T) {
	var output, diagnostics bytes.Buffer
	if code := run([]string{"--lang", "en", "--help"}, &output, &diagnostics); code != exitOK {
		t.Fatalf("run --help = %d, stderr=%s", code, diagnostics.String())
	}
	if !strings.Contains(output.String(), "Commands:") {
		t.Errorf("help output is not English: %s", output.String())
	}

	output.Reset()
	diagnostics.Reset()
	if code := run([]string{"--lang=en", "version"}, &output, &diagnostics); code != exitOK {
		t.Fatalf("run version = %d, stderr=%s", code, diagnostics.String())
	}
	if !strings.Contains(output.String(), version) {
		t.Errorf("version output = %q", output.String())
	}

	diagnostics.Reset()
	if code := run([]string{"--lang", "fr", "version"}, &output, &diagnostics); code != exitUsage {
		t.Fatalf("invalid global language = %d, want %d", code, exitUsage)
	}
}

func TestRunWithoutArgumentsPrintsWelcome(t *testing.T) {
	t.Setenv("CROWDNFO_NO_INTERACTIVE", "1")
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "Willkommen") || !strings.Contains(stdout.String(), "crowdnfo-cli setup") {
		t.Errorf("welcome/setup hint missing: stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}

func TestRunWithoutArgumentsUsesEnglishEnvironment(t *testing.T) {
	t.Setenv("CROWDNFO_NO_INTERACTIVE", "1")
	t.Setenv("CROWDNFO_LANG", "en")
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Welcome") || !strings.Contains(stdout.String(), "crowdnfo-cli setup") {
		t.Errorf("English welcome/setup hint missing: %q", stdout.String())
	}
	if strings.Contains(stdout.String(), "Willkommen") {
		t.Errorf("German text in English no-config output: %s", stdout.String())
	}
}

func TestRunStartShowsOverviewAndActions(t *testing.T) {
	root := t.TempDir()
	configPath := writeCLIConfig(t, map[string]any{
		"scan_folders": []string{root},
		"state_file":   filepath.Join(t.TempDir(), "state.json"),
		"log_file":     "",
	})
	var stdout, stderr bytes.Buffer
	if code := runStart([]string{"--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	for _, want := range []string{"CrowdNFO Dashboard", "Verfügbare Befehle", "scan --dry-run", "API-Key fehlt"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("start output missing %q: %s", want, stdout.String())
		}
	}
}

func TestRunHelpEnglish(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"help", "--lang", "en"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if !strings.Contains(stdout.String(), "Commands:") || !strings.Contains(stdout.String(), "Language for this invocation") {
		t.Errorf("English help missing: %s", stdout.String())
	}
}

func TestRunStartEnglish(t *testing.T) {
	root := t.TempDir()
	configPath := writeCLIConfig(t, map[string]any{
		"language":     "en",
		"scan_folders": []string{root},
		"state_file":   filepath.Join(t.TempDir(), "state.json"),
		"log_file":     "",
	})
	var stdout, stderr bytes.Buffer
	if code := runStart([]string{"--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	for _, want := range []string{"Available commands", "Configuration:", "System"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("English start output missing %q: %s", want, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "Verfügbare Befehle") {
		t.Errorf("German text in English start output: %s", stdout.String())
	}
}

func TestRunScanDryRunEnglish(t *testing.T) {
	root := t.TempDir()
	configPath := writeCLIConfig(t, map[string]any{
		"language":     "en",
		"scan_folders": []string{root},
		"state_file":   filepath.Join(t.TempDir(), "state.json"),
		"log_file":     "",
	})
	var stdout, stderr bytes.Buffer
	if code := run([]string{"scan", "--config", configPath, "--dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	for _, want := range []string{"Summary", "Found:", "Result: DRY-RUN"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("English scan output missing %q: %s", want, stdout.String())
		}
	}
}

func TestRunLanguageChangesPersistedLanguage(t *testing.T) {
	root := t.TempDir()
	configPath := writeCLIConfig(t, map[string]any{
		"scan_folders": []string{root},
		"state_file":   filepath.Join(t.TempDir(), "state.json"),
		"log_file":     "",
	})
	var stdout, stderr bytes.Buffer
	if code := run([]string{"language", "en", "--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Language saved") {
		t.Errorf("language output = %q", stdout.String())
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Language != "en" {
		t.Errorf("language = %q, want en", cfg.Language)
	}
}

func TestJSONOutputIsLanguageIndependent(t *testing.T) {
	root := t.TempDir()
	configPath := writeCLIConfig(t, map[string]any{
		"scan_folders": []string{root},
		"state_file":   filepath.Join(t.TempDir(), "state.json"),
		"log_file":     "",
	})
	runOnce := func(language string) map[string]any {
		var stdout, stderr bytes.Buffer
		code := run([]string{"scan", "--config", configPath, "--dry-run", "--json", "--lang", language}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("%s scan exit = %d, stderr = %s", language, code, stderr.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
			t.Fatalf("%s output is not JSON: %v", language, err)
		}
		return payload
	}
	german := runOnce("de")
	english := runOnce("en")
	for _, key := range []string{"mode", "result", "found_nfos", "valid_releases", "uploaded", "duplicates", "rejected", "skipped", "failed", "planned"} {
		if german[key] != english[key] {
			t.Errorf("JSON field %q differs by language: de=%v en=%v", key, german[key], english[key])
		}
	}
	if german["mode"] != "scan" || german["result"] != "dry-run" {
		t.Errorf("unexpected JSON values: %v", german)
	}
}

func TestRunScanMissingConfigShowsSetupHint(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "missing.json")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"scan", "--config", configPath, "--dry-run"}, &stdout, &stderr); code != exitUsage {
		t.Errorf("exit code = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(stderr.String(), "Einrichtung fehlt") || !strings.Contains(stderr.String(), "crowdnfo-cli setup") {
		t.Errorf("setup hint missing: %s", stderr.String())
	}
}

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"version"}, &stdout, &stderr); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), version) {
		t.Errorf("version output = %q", stdout.String())
	}
}

func TestVersionStringIncludesBuildMetadata(t *testing.T) {
	oldVersion, oldCommit, oldBuildTime := version, commit, buildTime
	defer func() {
		version, commit, buildTime = oldVersion, oldCommit, oldBuildTime
	}()
	version = "9.8.7"
	commit = "abc1234"
	buildTime = "2026-01-02T03:04:05Z"

	got := versionString()
	want := "crowdnfo-cli 9.8.7 (commit abc1234, built 2026-01-02T03:04:05Z)"
	if got != want {
		t.Errorf("versionString() = %q, want %q", got, want)
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"bogus"}, &stdout, &stderr); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
}

func TestRunScanDryRunNeedsNoAPIKey(t *testing.T) {
	root := t.TempDir()
	createCLIRelease(t, root, "Dry.Run.Release-GRP")
	configPath := writeCLIConfig(t, map[string]any{
		"scan_folders":     []string{root},
		"state_file":       filepath.Join(t.TempDir(), "state.json"),
		"log_file":         "",
		"upload_mediainfo": false,
	})

	var stdout, stderr bytes.Buffer
	code := run([]string{"scan", "--config", configPath, "--dry-run"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "DRY-RUN") || !strings.Contains(stdout.String(), "Dry.Run.Release-GRP") {
		t.Errorf("dry-run output = %q", stdout.String())
	}
}

func TestRunScanUploadsAndPersistsState(t *testing.T) {
	var uploads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		uploads.Add(1)
		writer.WriteHeader(http.StatusCreated)
		if strings.HasSuffix(request.URL.Path, "/filelists") {
			writer.Write([]byte(`{"isNewFileList":true}`))
			return
		}
		writer.Write([]byte(`{"isNewFile":true,"status":"Pending"}`))
	}))
	defer server.Close()

	root := t.TempDir()
	const name = "Cli.Release.2024-GRP"
	createCLIRelease(t, root, name)
	statePath := filepath.Join(t.TempDir(), "state.json")
	configPath := writeCLIConfig(t, map[string]any{
		"scan_folders":       []string{root},
		"api_base_url":       server.URL + "/releases",
		"api_key":            "test-key",
		"upload_mediainfo":   false,
		"state_file":         statePath,
		"log_file":           "",
		"retry_max_attempts": 1,
	})

	var stdout, stderr bytes.Buffer
	if code := run([]string{"scan", "--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("first scan exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Ergebnis: OK") {
		t.Errorf("first scan output = %q", stdout.String())
	}
	if uploads.Load() != 2 {
		t.Fatalf("uploads = %d, want 2", uploads.Load())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"scan", "--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("second scan exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
	if uploads.Load() != 2 {
		t.Errorf("second scan uploaded again: %d requests", uploads.Load())
	}
	if !strings.Contains(stdout.String(), "bereits verarbeitet") {
		t.Errorf("second scan output = %q", stdout.String())
	}

	stdout.Reset()
	if code := run([]string{"state", "list", "--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("state list exit = %d", code)
	}
	if !strings.Contains(stdout.String(), "nfo") || !strings.Contains(stdout.String(), "uploaded") {
		t.Errorf("state list output = %q", stdout.String())
	}
	if _, err := os.Stat(statePath); err != nil {
		t.Errorf("state file missing: %v", err)
	}
}

func TestRunScanReportsFailureExitCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if strings.HasSuffix(request.URL.Path, "/filelists") {
			writer.WriteHeader(http.StatusCreated)
			writer.Write([]byte(`{"isNewFileList":true}`))
			return
		}
		writer.WriteHeader(http.StatusBadRequest)
		writer.Write([]byte(`{"message":"invalid NFO"}`))
	}))
	defer server.Close()

	root := t.TempDir()
	createCLIRelease(t, root, "Failing.Release-GRP")
	configPath := writeCLIConfig(t, map[string]any{
		"scan_folders":       []string{root},
		"api_base_url":       server.URL + "/releases",
		"api_key":            "test-key",
		"upload_mediainfo":   false,
		"state_file":         filepath.Join(t.TempDir(), "state.json"),
		"log_file":           "",
		"retry_max_attempts": 1,
	})

	var stdout, stderr bytes.Buffer
	if code := run([]string{"scan", "--config", configPath}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit code = %d, want 1 (stdout = %s)", code, stdout.String())
	}
	if !strings.Contains(stdout.String(), "FEHLGESCHLAGEN") {
		t.Errorf("output = %q, want explicit failure", stdout.String())
	}
}

func TestRunStateListEnglish(t *testing.T) {
	root := t.TempDir()
	configPath := writeCLIConfig(t, map[string]any{
		"language":     "en",
		"scan_folders": []string{root},
		"state_file":   filepath.Join(t.TempDir(), "state.json"),
		"log_file":     "",
	})
	var stdout, stderr bytes.Buffer
	if code := run([]string{"state", "list", "--config", configPath, "--lang", "en"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "No processing state stored.") {
		t.Errorf("English state output = %q", stdout.String())
	}
}

func TestRunScanJSONOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusCreated)
		if strings.HasSuffix(request.URL.Path, "/filelists") {
			writer.Write([]byte(`{"isNewFileList":true}`))
			return
		}
		writer.Write([]byte(`{"isNewFile":true}`))
	}))
	defer server.Close()

	root := t.TempDir()
	createCLIRelease(t, root, "Json.Release-GRP")
	configPath := writeCLIConfig(t, map[string]any{
		"scan_folders":       []string{root},
		"api_base_url":       server.URL + "/releases",
		"api_key":            "test-key",
		"upload_mediainfo":   false,
		"state_file":         filepath.Join(t.TempDir(), "state.json"),
		"log_file":           "",
		"retry_max_attempts": 1,
	})

	var stdout, stderr bytes.Buffer
	if code := run([]string{"scan", "--config", configPath, "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d (%s)", code, stderr.String())
	}
	var report map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout.String())
	}
	if report["result"] != "ok" || report["mode"] != "scan" {
		t.Errorf("report = %v", report)
	}
	if report["uploaded"] != float64(2) {
		t.Errorf("uploaded = %v, want 2", report["uploaded"])
	}
}

func TestRunScanAuthExitCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusUnauthorized)
		writer.Write([]byte(`{"message":"invalid key"}`))
	}))
	defer server.Close()

	root := t.TempDir()
	createCLIRelease(t, root, "Auth.Release-GRP")
	configPath := writeCLIConfig(t, map[string]any{
		"scan_folders":       []string{root},
		"api_base_url":       server.URL + "/releases",
		"api_key":            "test-key",
		"upload_mediainfo":   false,
		"state_file":         filepath.Join(t.TempDir(), "state.json"),
		"log_file":           "",
		"retry_max_attempts": 1,
	})

	var stdout, stderr bytes.Buffer
	if code := run([]string{"scan", "--config", configPath}, &stdout, &stderr); code != exitAuth {
		t.Fatalf("exit code = %d, want %d", code, exitAuth)
	}
}

func TestRunStateForgetAndListJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusCreated)
		if strings.HasSuffix(request.URL.Path, "/filelists") {
			writer.Write([]byte(`{"isNewFileList":true}`))
			return
		}
		writer.Write([]byte(`{"isNewFile":true}`))
	}))
	defer server.Close()

	root := t.TempDir()
	const name = "Forget.Release-GRP"
	dir := filepath.Join(root, name)
	createCLIRelease(t, root, name)
	configPath := writeCLIConfig(t, map[string]any{
		"scan_folders":       []string{root},
		"api_base_url":       server.URL + "/releases",
		"api_key":            "test-key",
		"upload_mediainfo":   false,
		"state_file":         filepath.Join(t.TempDir(), "state.json"),
		"log_file":           "",
		"retry_max_attempts": 1,
	})

	var stdout, stderr bytes.Buffer
	if code := run([]string{"scan", "--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("scan exit = %d (%s)", code, stderr.String())
	}

	stdout.Reset()
	if code := run([]string{"state", "list", "--json", "--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("state list exit = %d", code)
	}
	var listing struct {
		Entries map[string]json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &listing); err != nil {
		t.Fatalf("state list is not JSON: %v", err)
	}
	if len(listing.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(listing.Entries))
	}

	stdout.Reset()
	if code := run([]string{"state", "forget", dir, "--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("state forget exit = %d (%s)", code, stderr.String())
	}

	stdout.Reset()
	if code := run([]string{"state", "list", "--json", "--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("state list exit = %d", code)
	}
	listing.Entries = nil
	if err := json.Unmarshal(stdout.Bytes(), &listing); err != nil {
		t.Fatal(err)
	}
	if len(listing.Entries) != 0 {
		t.Errorf("entries after forget = %d, want 0", len(listing.Entries))
	}
}

func TestRunStatePruneMissing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusCreated)
		if strings.HasSuffix(request.URL.Path, "/filelists") {
			writer.Write([]byte(`{"isNewFileList":true}`))
			return
		}
		writer.Write([]byte(`{"isNewFile":true}`))
	}))
	defer server.Close()

	root := t.TempDir()
	const name = "Prune.Release-GRP"
	dir := filepath.Join(root, name)
	createCLIRelease(t, root, name)
	configPath := writeCLIConfig(t, map[string]any{
		"scan_folders":       []string{root},
		"api_base_url":       server.URL + "/releases",
		"api_key":            "test-key",
		"upload_mediainfo":   false,
		"state_file":         filepath.Join(t.TempDir(), "state.json"),
		"log_file":           "",
		"retry_max_attempts": 1,
	})

	var stdout, stderr bytes.Buffer
	if code := run([]string{"scan", "--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("scan exit = %d (%s)", code, stderr.String())
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	if code := run([]string{"state", "prune", "--missing", "--dry-run", "--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("prune dry-run exit = %d (%s)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "würde entfernen") {
		t.Errorf("dry-run output = %q", stdout.String())
	}

	stdout.Reset()
	if code := run([]string{"state", "prune", "--missing", "--config", configPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("prune exit = %d (%s)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Entfernt: 1") {
		t.Errorf("prune output = %q", stdout.String())
	}
}

func TestParseAge(t *testing.T) {
	tests := []struct {
		value string
		want  time.Duration
	}{
		{"90d", 90 * 24 * time.Hour},
		{"12w", 12 * 7 * 24 * time.Hour},
		{"720h", 720 * time.Hour},
		{"30m", 30 * time.Minute},
		{"", 0},
	}
	for _, test := range tests {
		got, err := parseAge(test.value)
		if err != nil {
			t.Errorf("parseAge(%q) error = %v", test.value, err)
			continue
		}
		if got != test.want {
			t.Errorf("parseAge(%q) = %v, want %v", test.value, got, test.want)
		}
	}
	for _, invalid := range []string{"x", "-1d", "1.5d"} {
		if _, err := parseAge(invalid); err == nil {
			t.Errorf("parseAge(%q) = nil error", invalid)
		}
	}
}

func TestRunRejectsUnknownConfigKey(t *testing.T) {
	configPath := writeCLIConfig(t, map[string]any{
		"scan_folders": []string{t.TempDir()},
		"typo_key":     true,
	})
	var stdout, stderr bytes.Buffer
	if code := run([]string{"scan", "--config", configPath, "--dry-run"}, &stdout, &stderr); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "typo_key") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestRunMissingConfigIsUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"scan", "--config", filepath.Join(t.TempDir(), "missing.json"), "--dry-run"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
}

func TestRunSetupNonInteractiveMissingConfig(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"setup", "--config", filepath.Join(t.TempDir(), "missing.json"), "--non-interactive"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2 (stderr=%s)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "interaktive Eingabe") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestRunSetupNonInteractiveCompleteConfig(t *testing.T) {
	t.Setenv("CROWDNFO_API_KEY", "test-key")
	root := t.TempDir()
	configPath := writeCLIConfig(t, map[string]any{
		"scan_folders": []string{root},
		"state_file":   filepath.Join(t.TempDir(), "state.json"),
		"log_file":     "",
	})
	before, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"setup", "--config", configPath, "--non-interactive"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Konfiguration ist vollständig") {
		t.Errorf("stdout = %q", stdout.String())
	}
	after, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("non-interactive setup changed the config")
	}
}

func createDashboardConfig(t *testing.T) string {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), "state.json")
	store, _, err := state.Open(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Record("/releases/Release.A", "Release.A", "nfo", state.Artifact{
		Fingerprint: "fingerprint-a",
		Result:      "uploaded",
		UpdatedAt:   time.Now().Add(-time.Hour).UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Record("/releases/Release.A", "Release.A", "mediainfo", state.Artifact{
		Fingerprint: "fingerprint-b",
		Result:      "duplicate",
		UpdatedAt:   time.Now().Add(-time.Hour).UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordFailure("/releases/Release.B", "Release.B", "filelist", state.Failure{
		Attempts:      2,
		NextAttemptAt: time.Now().Add(time.Hour).UTC(),
		LastError:     "HTTP 500",
		UpdatedAt:     time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	return writeCLIConfig(t, map[string]any{
		"scan_folders": []string{t.TempDir()},
		"state_file":   statePath,
		"log_file":     "",
	})
}

func TestRunDashboardJSON(t *testing.T) {
	configPath := createDashboardConfig(t)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"dashboard", "--config", configPath, "--json", "--limit", "1"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	var payload struct {
		TotalReleases  int `json:"total_releases"`
		OpenRetryCount int `json:"open_retry_count"`
		Artifacts      []struct {
			Name     string `json:"name"`
			Uploaded int    `json:"uploaded"`
		} `json:"artifacts"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
	if payload.TotalReleases != 2 || payload.OpenRetryCount != 1 {
		t.Errorf("payload = %+v", payload)
	}
	if len(payload.Artifacts) != 3 || payload.Artifacts[0].Name != "NFO" || payload.Artifacts[0].Uploaded != 1 {
		t.Errorf("artifacts = %+v", payload.Artifacts)
	}
	if strings.Contains(stdout.String(), "/releases/Release.A") {
		t.Errorf("JSON exposes a local path:\n%s", stdout.String())
	}
}

func TestRunStatsAliasText(t *testing.T) {
	configPath := createDashboardConfig(t)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"stats", "--config", configPath, "--no-interactive"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	for _, want := range []string{"CrowdNFO Dashboard", "Release.A", "Offene Wiederholungen: 1"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("output does not contain %q:\n%s", want, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "Menü:") {
		t.Error("--no-interactive printed the menu")
	}
}

func TestRunDashboardRejectsInvalidLimit(t *testing.T) {
	configPath := createDashboardConfig(t)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"dashboard", "--config", configPath, "--limit", "0"}, &stdout, &stderr); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "--limit") {
		t.Errorf("stderr = %q", stderr.String())
	}
}
