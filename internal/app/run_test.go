package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"crowdnfo-cli/internal/config"
	"crowdnfo-cli/internal/filelist"
	"crowdnfo-cli/internal/hash"
	"crowdnfo-cli/internal/i18n"
	"crowdnfo-cli/internal/release"
	"crowdnfo-cli/internal/stability"
	"crowdnfo-cli/internal/state"
)

type uploadRecord struct {
	Path             string
	FileType         string
	OriginalFileName string
	Category         string
	FileHash         string
	FileName         string
	Content          []byte
	FileList         struct {
		ReleaseName string           `json:"releaseName"`
		Category    string           `json:"category"`
		FileHash    string           `json:"fileHash"`
		Entries     []filelist.Entry `json:"entries"`
	}
}

type testAPI struct {
	server  *httptest.Server
	mu      sync.Mutex
	records []uploadRecord
	respond func(uploadRecord) (int, string)
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	api := &testAPI{
		respond: func(record uploadRecord) (int, string) {
			if strings.HasSuffix(record.Path, "/filelists") {
				return http.StatusCreated, `{"isNewFileList":true,"status":"Pending","entryCount":1}`
			}
			return http.StatusCreated, `{"isNewFile":true,"status":"Pending","fileId":"f-1","releaseId":7}`
		},
	}
	api.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Errorf("cannot read request: %v", err)
		}
		record := uploadRecord{Path: request.URL.Path}
		if strings.HasSuffix(request.URL.Path, "/filelists") {
			if err := json.Unmarshal(body, &record.FileList); err != nil {
				t.Errorf("cannot decode file list: %v", err)
			}
		} else {
			mediaType, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
			if err != nil || mediaType != "multipart/form-data" {
				t.Errorf("unexpected content type %q", request.Header.Get("Content-Type"))
			} else {
				form, err := multipart.NewReader(bytes.NewReader(body), params["boundary"]).ReadForm(1 << 20)
				if err != nil {
					t.Errorf("cannot parse multipart form: %v", err)
				} else {
					record.FileType = firstValue(form.Value, "FileType")
					record.OriginalFileName = firstValue(form.Value, "OriginalFileName")
					record.Category = firstValue(form.Value, "Category")
					record.FileHash = firstValue(form.Value, "FileHash")
					if files := form.File["File"]; len(files) > 0 {
						record.FileName = files[0].Filename
						file, err := files[0].Open()
						if err != nil {
							t.Errorf("cannot open file part: %v", err)
						} else {
							record.Content, _ = io.ReadAll(file)
							file.Close()
						}
					}
				}
			}
		}

		api.mu.Lock()
		api.records = append(api.records, record)
		api.mu.Unlock()

		status, responseBody := api.respond(record)
		writer.WriteHeader(status)
		io.WriteString(writer, responseBody)
	}))
	t.Cleanup(api.server.Close)
	return api
}

func firstValue(values map[string][]string, key string) string {
	if entries, ok := values[key]; ok && len(entries) > 0 {
		return entries[0]
	}
	return ""
}

func (a *testAPI) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.records)
}

func (a *testAPI) snapshot() []uploadRecord {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]uploadRecord(nil), a.records...)
}

func testConfig(t *testing.T, api *testAPI, root, statePath, mediaInfoPath string) *config.Config {
	t.Helper()
	cfg := config.Defaults()
	cfg.ScanFolders = []string{root}
	cfg.APIBaseURL = api.server.URL + "/releases"
	cfg.APIKey = "test-key"
	cfg.StateFile = statePath
	cfg.LogFile = ""
	cfg.MediaInfoPath = mediaInfoPath
	cfg.RetryMaxAttempts = 1
	cfg.FileStableSeconds = 0
	cfg.WatchIntervalSeconds = 1
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func mediaInfoFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mediainfo")
	if err := os.WriteFile(path, []byte("fake"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func createRelease(t *testing.T, root, name string, withMedia bool) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".nfo"), []byte("<nfo>"+name+"</nfo>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if withMedia {
		if err := os.WriteFile(filepath.Join(dir, name+".mkv"), bytes.Repeat([]byte("m"), 4096), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func newRunner(t *testing.T, cfg *config.Config, dryRun bool) *Runner {
	t.Helper()
	return newRunnerWith(t, cfg, Options{DryRun: dryRun})
}

func newRunnerWith(t *testing.T, cfg *config.Config, options Options) *Runner {
	t.Helper()
	options.Config = cfg
	if options.Logger == nil {
		options.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if options.Out == nil {
		options.Out = io.Discard
	}
	if options.MediaInfoRunner == nil {
		options.MediaInfoRunner = func(context.Context, string, ...string) ([]byte, []byte, error) {
			return []byte(`{"media":{"track":[{"@type":"Video"}]}}`), nil, nil
		}
	}
	runner, _, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	return runner
}

func artifactMap(t *testing.T, summary Summary) map[string]ArtifactResult {
	t.Helper()
	if len(summary.Releases) != 1 {
		t.Fatalf("releases = %d, want 1", len(summary.Releases))
	}
	artifacts := map[string]ArtifactResult{}
	for _, artifact := range summary.Releases[0].Artifacts {
		artifacts[artifact.Artifact] = artifact
	}
	return artifacts
}

func TestPrintEnglishSummary(t *testing.T) {
	cfg := config.Defaults()
	cfg.ScanFolders = []string{t.TempDir()}
	cfg.StateFile = filepath.Join(t.TempDir(), "state.json")
	cfg.LogFile = ""
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	runner := newRunnerWith(t, cfg, Options{
		DryRun: true,
		Out:    &output,
		Lang:   i18n.English,
	})
	runner.print(Summary{FoundNFOs: 2, ValidReleases: 1, Planned: 1}, "scan")
	text := output.String()
	for _, want := range []string{"Summary", "Found:", "NFO file(s), 1 valid release(s)", "Result: DRY-RUN"} {
		if !strings.Contains(text, want) {
			t.Errorf("English summary missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Zusammenfassung") || strings.Contains(text, "Gefunden:") {
		t.Errorf("German text in English summary:\n%s", text)
	}
}

func TestScanUploadsNFOMediaInfoAndFileList(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	statePath := filepath.Join(t.TempDir(), "state.json")
	const name = "Movie.Name.2024.1080p.BluRay.x264-GRP"
	createRelease(t, root, name, true)
	cfg := testConfig(t, api, root, statePath, mediaInfoFixture(t))

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Uploaded != 3 || summary.Failed != 0 || summary.ValidReleases != 1 || summary.FoundNFOs != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	if api.count() != 3 {
		t.Fatalf("requests = %d, want 3", api.count())
	}

	var nfo, mediaInfo, list uploadRecord
	var seenNFO, seenMediaInfo, seenList bool
	for _, record := range api.snapshot() {
		switch record.FileType {
		case "NFO":
			nfo, seenNFO = record, true
		case "MediaInfo":
			mediaInfo, seenMediaInfo = record, true
		default:
			list, seenList = record, true
		}
	}
	if !seenNFO || nfo.OriginalFileName != name+".nfo" || string(nfo.Content) != "<nfo>"+name+"</nfo>" {
		t.Fatalf("NFO upload = %+v", nfo)
	}
	if !seenMediaInfo || mediaInfo.FileName != name+".json" || !bytes.Contains(mediaInfo.Content, []byte(`"media"`)) {
		t.Fatalf("MediaInfo upload = %+v", mediaInfo)
	}
	if !seenList || list.FileList.ReleaseName != name {
		t.Fatalf("file list upload = %+v", list)
	}
	if len(list.FileList.Entries) != 2 {
		t.Fatalf("file list entries = %+v", list.FileList.Entries)
	}
	sizes := map[string]int64{}
	for _, entry := range list.FileList.Entries {
		sizes[entry.FilePath] = entry.FileSizeBytes
		if strings.Contains(entry.FilePath, "\\") {
			t.Errorf("entry path %q is not slash separated", entry.FilePath)
		}
	}
	if sizes[name+".nfo"] != int64(len("<nfo>"+name+"</nfo>")) || sizes[name+".mkv"] != 4096 {
		t.Errorf("file list sizes = %v", sizes)
	}

	store, _, err := state.Open(statePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, artifact := range []string{"nfo", "mediainfo", "filelist"} {
		if _, ok := store.Lookup(filepath.Join(root, name), artifact); !ok {
			t.Errorf("state is missing artifact %q", artifact)
		}
	}
}

func TestScanWithoutMediaSkipsOnlyMediaInfo(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	const name = "Release.Without.Media-GRP"
	createRelease(t, root, name, false)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Uploaded != 2 || summary.Skipped != 1 || summary.Failed != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	artifacts := artifactMap(t, summary)
	if artifacts["NFO"].Status != StatusUploaded {
		t.Errorf("NFO = %+v", artifacts["NFO"])
	}
	if artifacts["MediaInfo"].Status != StatusSkipped || !strings.Contains(artifacts["MediaInfo"].Detail, "keine Mediendatei") {
		t.Errorf("MediaInfo = %+v", artifacts["MediaInfo"])
	}
	if artifacts["FileList"].Status != StatusUploaded {
		t.Errorf("FileList = %+v", artifacts["FileList"])
	}
	for _, record := range api.snapshot() {
		if strings.HasSuffix(record.Path, "/filelists") && len(record.FileList.Entries) != 1 {
			t.Errorf("file list entries = %+v, want only the NFO", record.FileList.Entries)
		}
	}
}

func TestScanWithoutMediaInfoBinarySkipsOnlyMediaInfo(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	const name = "Release.No.Binary-GRP"
	createRelease(t, root, name, true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), filepath.Join(t.TempDir(), "missing-mediainfo"))

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Uploaded != 2 || summary.Skipped != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	artifacts := artifactMap(t, summary)
	if !strings.Contains(artifacts["MediaInfo"].Detail, "MediaInfo nicht verfügbar") {
		t.Errorf("MediaInfo = %+v", artifacts["MediaInfo"])
	}
	if artifacts["NFO"].Status != StatusUploaded || artifacts["FileList"].Status != StatusUploaded {
		t.Errorf("artifacts = %+v", artifacts)
	}
}

func TestScanArtifactFailureDoesNotBlockOthers(t *testing.T) {
	api := newTestAPI(t)
	api.respond = func(record uploadRecord) (int, string) {
		if record.FileType == "NFO" {
			return http.StatusBadRequest, `{"message":"NFO rejected by validation"}`
		}
		if strings.HasSuffix(record.Path, "/filelists") {
			return http.StatusCreated, `{"isNewFileList":true}`
		}
		return http.StatusCreated, `{"isNewFile":true}`
	}
	root := t.TempDir()
	const name = "Partial.Failure-GRP"
	createRelease(t, root, name, true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Failed != 1 || summary.Uploaded != 2 || !summary.HasFailures() {
		t.Fatalf("summary = %+v", summary)
	}
	artifacts := artifactMap(t, summary)
	if artifacts["NFO"].Status != StatusFailed {
		t.Errorf("NFO = %+v", artifacts["NFO"])
	}
	if artifacts["MediaInfo"].Status != StatusUploaded || artifacts["FileList"].Status != StatusUploaded {
		t.Errorf("artifacts = %+v", artifacts)
	}

	store, _, err := state.Open(cfg.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Lookup(filepath.Join(root, name), "nfo"); ok {
		t.Error("failed NFO upload must not be recorded as processed")
	}
}

func TestScanHonoursDisabledArtifacts(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	const name = "Disabled.Artifacts-GRP"
	createRelease(t, root, name, true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.UploadMediaInfo = false
	cfg.UploadFileList = false

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Uploaded != 1 || summary.Skipped != 2 || api.count() != 1 {
		t.Fatalf("summary = %+v, requests = %d", summary, api.count())
	}
	artifacts := artifactMap(t, summary)
	if !strings.Contains(artifacts["MediaInfo"].Detail, "deaktiviert") || !strings.Contains(artifacts["FileList"].Detail, "deaktiviert") {
		t.Errorf("artifacts = %+v", artifacts)
	}
}

func TestScanSkipsProcessedContentAcrossRunners(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	statePath := filepath.Join(t.TempDir(), "state.json")
	const name = "Restart.Release-GRP"
	createRelease(t, root, name, true)
	cfg := testConfig(t, api, root, statePath, mediaInfoFixture(t))

	if _, err := newRunner(t, cfg, false).Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	firstRunRequests := api.count()
	if firstRunRequests != 3 {
		t.Fatalf("first run requests = %d, want 3", firstRunRequests)
	}

	restarted := testConfig(t, api, root, statePath, mediaInfoFixture(t))
	summary, err := newRunner(t, restarted, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Uploaded != 0 || summary.Skipped != 3 || summary.Failed != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	if api.count() != firstRunRequests {
		t.Errorf("requests after restart = %d, want %d", api.count(), firstRunRequests)
	}
}

func TestScanReuploadsChangedNFO(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	statePath := filepath.Join(t.TempDir(), "state.json")
	const name = "Changed.NFO-GRP"
	dir := createRelease(t, root, name, false)
	cfg := testConfig(t, api, root, statePath, mediaInfoFixture(t))

	if _, err := newRunner(t, cfg, false).Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".nfo"), []byte("<nfo>changed</nfo>"), 0o644); err != nil {
		t.Fatal(err)
	}

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	artifacts := artifactMap(t, summary)
	if artifacts["NFO"].Status != StatusUploaded {
		t.Errorf("NFO = %+v, want re-upload", artifacts["NFO"])
	}
	records := api.snapshot()
	last := records[len(records)-1]
	if last.FileType != "NFO" && !strings.HasSuffix(last.Path, "/filelists") {
		t.Errorf("unexpected last request %+v", last)
	}
}

func TestScanDryRunDoesNotUploadOrWriteState(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	statePath := filepath.Join(t.TempDir(), "state.json")
	const name = "Dry.Run-GRP"
	createRelease(t, root, name, true)
	cfg := testConfig(t, api, root, statePath, mediaInfoFixture(t))
	cfg.APIKey = ""
	cfg.APIBaseURL = "http://127.0.0.1:1/releases"

	summary, err := newRunner(t, cfg, true).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Planned != 3 || summary.Uploaded != 0 || summary.Failed != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	if api.count() != 0 {
		t.Errorf("requests = %d, want 0", api.count())
	}
	if _, err := os.Stat(statePath); !os.IsNotExist(err) {
		t.Errorf("dry-run created the state file (%v)", err)
	}
}

func TestScanCountsDuplicateResponses(t *testing.T) {
	api := newTestAPI(t)
	api.respond = func(record uploadRecord) (int, string) {
		if strings.HasSuffix(record.Path, "/filelists") {
			return http.StatusCreated, `{"isNewFileList":false}`
		}
		return http.StatusCreated, `{"isNewFile":false}`
	}
	root := t.TempDir()
	createRelease(t, root, "Duplicate.Release-GRP", true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Duplicates != 3 || summary.Uploaded != 0 || summary.Failed != 0 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestScanAppliesCategoryMapping(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	const name = "Category.Release-GRP"
	createRelease(t, filepath.Join(root, "tv"), name, true)
	cfg := testConfig(t, api, filepath.Join(root, "tv"), filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.ScanFolders = []string{root}
	cfg.CategoryMappings = []config.CategoryMapping{{Category: "TV", Keywords: []string{"tv"}}}

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Uploaded != 3 {
		t.Fatalf("summary = %+v", summary)
	}
	for _, record := range api.snapshot() {
		if strings.HasSuffix(record.Path, "/filelists") {
			if record.FileList.Category != "TV" {
				t.Errorf("file list category = %q", record.FileList.Category)
			}
			continue
		}
		if record.Category != "TV" {
			t.Errorf("upload %s category = %q", record.FileType, record.Category)
		}
	}
}

func TestScanSendsFileHashOnlyForMainMedia(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	const name = "Hash.Release-GRP"
	createRelease(t, root, name, true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.ComputeFileHash = true
	cfg.MaxHashFileSizeBytes = 0

	if _, err := newRunner(t, cfg, false).Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, record := range api.snapshot() {
		hash := record.FileHash
		if strings.HasSuffix(record.Path, "/filelists") {
			hash = record.FileList.FileHash
		}
		if len(hash) != 64 {
			t.Errorf("hash for %q = %q, want 64 hex characters", record.Path, hash)
		}
	}
}

func TestScanSkipsHashAboveLimit(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	createRelease(t, root, "Hash.Limit-GRP", true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.ComputeFileHash = true
	cfg.MaxHashFileSizeBytes = 10

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range api.snapshot() {
		if record.FileHash != "" {
			t.Errorf("hash = %q, want empty", record.FileHash)
		}
		if strings.HasSuffix(record.Path, "/filelists") && record.FileList.FileHash != "" {
			t.Errorf("file list hash = %q, want empty", record.FileList.FileHash)
		}
	}
	notes := strings.Join(summary.Releases[0].Notes, " ")
	if !strings.Contains(notes, "FileHash übersprungen") {
		t.Errorf("notes = %q", notes)
	}
}

func TestScanAppliesFileListIgnoreRules(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	const name = "Ignore.Rules-GRP"
	dir := createRelease(t, root, name, true)
	if err := os.WriteFile(filepath.Join(dir, "Thumbs.db"), []byte("junk"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.tmp"), []byte("junk"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.FileListIgnore = []string{"*.tmp", "Thumbs.db"}

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Uploaded != 3 {
		t.Fatalf("summary = %+v", summary)
	}

	var entries []filelist.Entry
	for _, record := range api.snapshot() {
		if strings.HasSuffix(record.Path, "/filelists") {
			entries = record.FileList.Entries
		}
	}
	if len(entries) != 2 {
		t.Fatalf("file list entries = %+v, want NFO and MKV only", entries)
	}
	for _, entry := range entries {
		if entry.FilePath == "Thumbs.db" || entry.FilePath == "notes.tmp" {
			t.Errorf("ignored file %q is part of the file list", entry.FilePath)
		}
	}
	notes := strings.Join(summary.Releases[0].Notes, " ")
	if !strings.Contains(notes, "ausgeschlossene Einträge: 2") {
		t.Errorf("notes = %q", notes)
	}
}

func TestScanDefersFailedArtifactsWithBackoff(t *testing.T) {
	api := newTestAPI(t)
	api.respond = func(record uploadRecord) (int, string) {
		if strings.HasSuffix(record.Path, "/filelists") {
			return http.StatusCreated, `{"isNewFileList":true}`
		}
		if record.FileType == "NFO" {
			return http.StatusBadRequest, `{"message":"invalid nfo"}`
		}
		return http.StatusCreated, `{"isNewFile":true}`
	}
	root := t.TempDir()
	const name = "Backoff.Release-GRP"
	createRelease(t, root, name, true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.FailureBackoffInitialMinutes = 1
	cfg.FailureBackoffMaxMinutes = 60
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	first, err := newRunnerWith(t, cfg, Options{Now: func() time.Time { return base }}).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if first.Failed != 1 {
		t.Fatalf("first summary = %+v", first)
	}
	requests := api.count()

	second, err := newRunnerWith(t, cfg, Options{Now: func() time.Time { return base.Add(30 * time.Second) }}).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if second.Failed != 0 {
		t.Fatalf("second summary = %+v", second)
	}
	if api.count() != requests {
		t.Errorf("backoff run made %d new requests", api.count()-requests)
	}
	artifacts := artifactMap(t, second)
	if artifacts["NFO"].Status != StatusSkipped || !strings.Contains(artifacts["NFO"].Detail, "zurückgestellt") {
		t.Errorf("NFO = %+v", artifacts["NFO"])
	}
	if !second.Releases[0].PendingRetry {
		t.Error("PendingRetry = false")
	}
	if second.PendingRetries != 1 {
		t.Errorf("PendingRetries = %d, want 1", second.PendingRetries)
	}

	third, err := newRunnerWith(t, cfg, Options{Now: func() time.Time { return base.Add(2 * time.Minute) }}).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if third.Failed != 1 {
		t.Fatalf("third summary = %+v", third)
	}
	if api.count() == requests {
		t.Error("backoff did not expire")
	}
}

func TestBackoffResetsWhenContentChanges(t *testing.T) {
	api := newTestAPI(t)
	api.respond = func(record uploadRecord) (int, string) {
		if strings.HasSuffix(record.Path, "/filelists") {
			return http.StatusCreated, `{"isNewFileList":true}`
		}
		if record.FileType == "NFO" {
			return http.StatusBadRequest, `{"message":"invalid nfo"}`
		}
		return http.StatusCreated, `{"isNewFile":true}`
	}
	root := t.TempDir()
	const name = "Backoff.Change-GRP"
	dir := createRelease(t, root, name, true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.FailureBackoffInitialMinutes = 10
	cfg.FailureBackoffMaxMinutes = 60
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	if _, err := newRunnerWith(t, cfg, Options{Now: func() time.Time { return base }}).Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	requests := api.count()

	if err := os.WriteFile(filepath.Join(dir, name+".nfo"), []byte("<nfo>changed content</nfo>"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := newRunnerWith(t, cfg, Options{Now: func() time.Time { return base.Add(30 * time.Second) }}).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if api.count() == requests {
		t.Error("changed NFO was not retried despite active backoff")
	}
	if artifactMap(t, second)["NFO"].Status != StatusFailed {
		t.Errorf("NFO = %+v", artifactMap(t, second)["NFO"])
	}

	store, _, err := state.Open(cfg.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range store.Entries() {
		failure, ok := entry.Failures["nfo"]
		if !ok {
			t.Fatal("missing NFO failure after changed content")
		}
		if failure.Attempts != 1 {
			t.Errorf("attempts after content change = %d, want 1 (backoff reset)", failure.Attempts)
		}
	}
}

func TestForceBypassesLocalState(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	createRelease(t, root, "Force.Release-GRP", true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))

	if _, err := newRunner(t, cfg, false).Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if api.count() != 3 {
		t.Fatalf("first run requests = %d", api.count())
	}

	summary, err := newRunnerWith(t, cfg, Options{Force: true}).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Uploaded != 3 {
		t.Fatalf("force summary = %+v", summary)
	}
	if api.count() != 6 {
		t.Errorf("force requests = %d, want 6", api.count())
	}

	if _, err := newRunner(t, cfg, false).Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if api.count() != 6 {
		t.Errorf("post-force run requests = %d, want 6", api.count())
	}
}

func TestHashIsComputedLazilyAndCached(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	const name = "Lazy.Hash-GRP"
	dir := createRelease(t, root, name, true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.ComputeFileHash = true
	cfg.MaxHashFileSizeBytes = 0

	calls := 0
	hashFn := func(path string, maxBytes int64) (hash.Result, error) {
		calls++
		return hash.ForFile(path, maxBytes)
	}
	run := func() Summary {
		summary, err := newRunnerWith(t, cfg, Options{HashFile: hashFn}).Scan(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return summary
	}

	if summary := run(); summary.Uploaded != 3 {
		t.Fatalf("first run = %+v", summary)
	}
	if calls != 1 {
		t.Fatalf("hash calls = %d, want 1", calls)
	}
	run()
	if calls != 1 {
		t.Errorf("hash was recomputed without pending uploads: %d", calls)
	}

	if err := os.WriteFile(filepath.Join(dir, "extra.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	run()
	if calls != 1 {
		t.Errorf("hash cache was not reused for an unchanged media file: %d", calls)
	}

	mediaPath := filepath.Join(dir, name+".mkv")
	file, err := os.OpenFile(mediaPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("changed")); err != nil {
		t.Fatal(err)
	}
	file.Close()
	changed := time.Now().Add(time.Minute)
	if err := os.Chtimes(mediaPath, changed, changed); err != nil {
		t.Fatal(err)
	}
	run()
	if calls != 2 {
		t.Errorf("hash calls after media change = %d, want 2", calls)
	}
}

func TestMediaInfoGenerationIsCachedByMediaIdentity(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	const name = "Cached.MediaInfo-GRP"
	dir := createRelease(t, root, name, true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))

	calls := 0
	mediaRunner := func(context.Context, string, ...string) ([]byte, []byte, error) {
		calls++
		return []byte(`{"media":{"track":[{"@type":"Video"}]}}`), nil, nil
	}
	run := func() Summary {
		summary, err := newRunnerWith(t, cfg, Options{MediaInfoRunner: mediaRunner}).Scan(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return summary
	}

	run()
	if calls != 1 {
		t.Fatalf("MediaInfo calls = %d, want 1", calls)
	}
	run()
	if calls != 1 {
		t.Errorf("MediaInfo was regenerated without changes: %d", calls)
	}

	if err := os.WriteFile(filepath.Join(dir, "extra.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	run()
	if calls != 1 {
		t.Errorf("MediaInfo regenerated for an unrelated file change: %d", calls)
	}

	mediaPath := filepath.Join(dir, name+".mkv")
	file, err := os.OpenFile(mediaPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	file.Write([]byte("changed"))
	file.Close()
	changed := time.Now().Add(time.Minute)
	if err := os.Chtimes(mediaPath, changed, changed); err != nil {
		t.Fatal(err)
	}
	run()
	if calls != 2 {
		t.Errorf("MediaInfo calls after media change = %d, want 2", calls)
	}
}

func TestISOReleaseUsesISOForFileHash(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	const name = "Game.Release-GRP"
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".nfo"), []byte("<nfo>game</nfo>"), 0o644); err != nil {
		t.Fatal(err)
	}
	isoPath := filepath.Join(dir, "game.iso")
	if err := os.WriteFile(isoPath, bytes.Repeat([]byte("i"), 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.ComputeFileHash = true
	cfg.MaxHashFileSizeBytes = 0

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Uploaded != 2 || summary.Skipped != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	artifacts := artifactMap(t, summary)
	if !strings.Contains(artifacts["MediaInfo"].Detail, "keine Mediendatei") {
		t.Errorf("MediaInfo = %+v", artifacts["MediaInfo"])
	}

	expectedHash, err := hash.SumFile(isoPath)
	if err != nil {
		t.Fatal(err)
	}
	seenFileHash := false
	seenListHash := false
	for _, record := range api.snapshot() {
		if record.FileType == "NFO" {
			if record.FileHash != expectedHash {
				t.Errorf("NFO FileHash = %q, want ISO hash %q", record.FileHash, expectedHash)
			}
			seenFileHash = true
		}
		if strings.HasSuffix(record.Path, "/filelists") {
			if record.FileList.FileHash != expectedHash {
				t.Errorf("FileList FileHash = %q, want ISO hash %q", record.FileList.FileHash, expectedHash)
			}
			seenListHash = true
		}
	}
	if !seenFileHash || !seenListHash {
		t.Error("missing upload records for hash assertions")
	}
}

func TestRejectedSubmissionsAreCountedSeparately(t *testing.T) {
	api := newTestAPI(t)
	api.respond = func(record uploadRecord) (int, string) {
		if strings.HasSuffix(record.Path, "/filelists") {
			return http.StatusCreated, `{"isNewFileList":true,"status":"Rejected"}`
		}
		return http.StatusCreated, `{"isNewFile":true,"status":"Rejected"}`
	}
	root := t.TempDir()
	createRelease(t, root, "Rejected.Release-GRP", true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Rejected != 3 || summary.Uploaded != 0 || summary.Failed != 0 || summary.HasFailures() {
		t.Fatalf("summary = %+v", summary)
	}
	if artifactMap(t, summary)["NFO"].Status != StatusRejected {
		t.Errorf("NFO = %+v", artifactMap(t, summary)["NFO"])
	}

	store, _, err := state.Open(cfg.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	entries := store.Entries()
	for _, entry := range entries {
		for name, artifact := range entry.Artifacts {
			if artifact.Result != "rejected" {
				t.Errorf("artifact %s result = %q, want rejected", name, artifact.Result)
			}
		}
	}
}

func TestScanWritesStatusFile(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	createRelease(t, root, "Status.Release-GRP", true)
	statusPath := filepath.Join(t.TempDir(), "status.json")
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.StatusFile = statusPath

	if _, err := newRunner(t, cfg, false).Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(statusPath)
	if err != nil {
		t.Fatal(err)
	}
	var report Report
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if report.Result != "ok" || report.Mode != "scan" || report.Uploaded != 3 || report.Failed != 0 {
		t.Errorf("report = %+v", report)
	}
}

func TestScanSendsWebhook(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	createRelease(t, root, "Webhook.Release-GRP", true)

	var received Report
	webhookServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if err := json.NewDecoder(request.Body).Decode(&received); err != nil {
			t.Errorf("cannot decode webhook payload: %v", err)
		}
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer webhookServer.Close()

	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.WebhookURL = webhookServer.URL
	if _, err := newRunner(t, cfg, false).Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if received.Result != "ok" || received.Uploaded != 3 || received.Mode != "scan" {
		t.Errorf("webhook payload = %+v", received)
	}
}

func TestScanJSONOutput(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	createRelease(t, root, "JSON.Release-GRP", true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))

	var output bytes.Buffer
	runner := newRunnerWith(t, cfg, Options{Out: &output, JSON: true})
	if _, err := runner.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	var report Report
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatalf("output is not JSON: %v (%q)", err, output.String())
	}
	if report.Mode != "scan" || report.Result != "ok" || report.Uploaded != 3 {
		t.Errorf("report = %+v", report)
	}
}

func TestFailDoesNotPersistCancellation(t *testing.T) {
	cfg := config.Defaults()
	cfg.ScanFolders = []string{t.TempDir()}
	cfg.StateFile = filepath.Join(t.TempDir(), "state.json")
	cfg.LogFile = ""
	cfg.APIKey = "test-key"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	runner := newRunner(t, cfg, false)
	candidate := release.Candidate{ReleaseDir: "/canceled", ReleaseName: "Canceled.Release"}

	result := runner.fail(candidate, "NFO", artifactNFO, "fp", context.Canceled)
	if result.Status != StatusFailed {
		t.Errorf("result = %+v", result)
	}
	if _, ok := runner.store.Failure(candidate.ReleaseDir, artifactNFO); ok {
		t.Error("cancellation was persisted as a failure")
	}
}

func TestToolPathWarnings(t *testing.T) {
	root := t.TempDir()
	cfg := config.Defaults()
	cfg.ScanFolders = []string{root}
	cfg.StateFile = filepath.Join(root, "state.json")
	cfg.LogFile = filepath.Join(root, "cli.log")
	cfg.APIKeyFile = filepath.Join(root, "api-key.txt")
	cfg.StatusFile = filepath.Join(t.TempDir(), "status.json")

	warnings := toolPathWarnings(cfg)
	if len(warnings) != 3 {
		t.Fatalf("warnings = %v, want 3", warnings)
	}
}

func TestScanNeverIncludesToolStateInFileList(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	const name = "Tool.State-GRP"
	dir := createRelease(t, root, name, true)
	statePath := filepath.Join(dir, "state.json")
	if err := os.WriteFile(statePath, []byte(`{"version":1,"entries":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	statusPath := filepath.Join(dir, "status.json")
	if err := os.WriteFile(statusPath, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t, api, root, statePath, mediaInfoFixture(t))
	cfg.StatusFile = statusPath

	summary, err := newRunner(t, cfg, false).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Uploaded != 3 {
		t.Fatalf("summary = %+v", summary)
	}

	var entries []filelist.Entry
	for _, record := range api.snapshot() {
		if strings.HasSuffix(record.Path, "/filelists") {
			entries = record.FileList.Entries
		}
	}
	for _, entry := range entries {
		if entry.FilePath == "state.json" {
			t.Fatal("state file leaked into the file list")
		}
		if entry.FilePath == "status.json" {
			t.Fatal("status file leaked into the file list")
		}
	}
	notes := strings.Join(summary.Releases[0].Notes, " ")
	if !strings.Contains(notes, "ausgeschlossene Einträge") {
		t.Errorf("notes = %q, want an exclusion hint", notes)
	}
}

func TestWatchCycleHonoursBackoff(t *testing.T) {
	api := newTestAPI(t)
	api.respond = func(record uploadRecord) (int, string) {
		if strings.HasSuffix(record.Path, "/filelists") {
			return http.StatusCreated, `{"isNewFileList":true}`
		}
		if record.FileType == "NFO" {
			return http.StatusBadRequest, `{"message":"invalid nfo"}`
		}
		return http.StatusCreated, `{"isNewFile":true}`
	}
	root := t.TempDir()
	createRelease(t, root, "Watch.Backoff-GRP", true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.FailureBackoffInitialMinutes = 1
	cfg.FailureBackoffMaxMinutes = 60

	current := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	runner := newRunnerWith(t, cfg, Options{Now: func() time.Time { return current }})
	tracker := stability.New(0)
	processed := map[string]stability.Snapshot{}
	warned := map[string]bool{}
	ctx := context.Background()

	if _, processedAny := runner.watchCycle(ctx, tracker, processed, warned); processedAny {
		t.Fatal("release processed before it was stable")
	}
	first, processedAny := runner.watchCycle(ctx, tracker, processed, warned)
	if !processedAny || first.Failed != 1 {
		t.Fatalf("first cycle = %+v, processedAny = %v", first, processedAny)
	}
	requests := api.count()
	if len(processed) != 0 {
		t.Error("failed release was marked as processed")
	}

	current = current.Add(30 * time.Second)
	second, processedAny := runner.watchCycle(ctx, tracker, processed, warned)
	if processedAny {
		t.Error("backoff-only cycle was reported as activity")
	}
	if api.count() != requests {
		t.Errorf("backoff cycle made %d new requests", api.count()-requests)
	}
	if !second.Releases[0].PendingRetry {
		t.Error("PendingRetry = false")
	}
	if second.PendingRetries != 1 {
		t.Errorf("PendingRetries = %d, want 1", second.PendingRetries)
	}
	if len(processed) != 0 {
		t.Error("release with pending retry was marked as processed")
	}

	current = current.Add(2 * time.Minute)
	third, processedAny := runner.watchCycle(ctx, tracker, processed, warned)
	if !processedAny || third.Failed != 1 {
		t.Fatalf("post-backoff cycle = %+v, processedAny = %v", third, processedAny)
	}
	if api.count() == requests {
		t.Error("backoff did not expire in watch mode")
	}
}

func TestWatchWaitsForStableFiles(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	createRelease(t, root, "Watch.Stable-GRP", true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))
	cfg.FileStableSeconds = 5

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	summary, err := newRunner(t, cfg, false).Watch(ctx, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Uploaded != 0 || api.count() != 0 {
		t.Fatalf("uploads before files were stable: %+v, requests %d", summary, api.count())
	}
}

func TestWatchProcessesReleaseOnlyOnce(t *testing.T) {
	api := newTestAPI(t)
	root := t.TempDir()
	createRelease(t, root, "Watch.Once-GRP", true)
	cfg := testConfig(t, api, root, filepath.Join(t.TempDir(), "state.json"), mediaInfoFixture(t))

	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	summary, err := newRunner(t, cfg, false).Watch(ctx, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Uploaded != 3 {
		t.Fatalf("summary = %+v", summary)
	}
	if api.count() != 3 {
		t.Errorf("requests = %d, want 3 (release must be processed once)", api.count())
	}
}
