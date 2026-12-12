package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"crowdnfo-cli/internal/filelist"
)

type capturedRequest struct {
	Path     string
	Escaped  string
	APIKey   string
	FileType string
	FileName string
	Fields   map[string]string
	Content  []byte
	JSON     map[string]json.RawMessage
	Raw      []byte
}

func newCapturingServer(t *testing.T, respond func(attempt int) (int, string, map[string]string)) (*httptest.Server, *int, *capturedRequest) {
	t.Helper()
	attempts := 0
	captured := &capturedRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("cannot read request body: %v", err)
		}
		captured.Path = r.URL.Path
		captured.Escaped = r.URL.EscapedPath()
		captured.APIKey = r.Header.Get("X-Api-Key")
		captured.Raw = body

		contentType := r.Header.Get("Content-Type")
		if strings.HasPrefix(contentType, "multipart/form-data") {
			reader := multipart.NewReader(bytes.NewReader(body), boundaryOf(contentType))
			form, err := reader.ReadForm(1 << 20)
			if err != nil {
				t.Errorf("cannot parse multipart form: %v", err)
			} else {
				captured.Fields = map[string]string{}
				for name, values := range form.Value {
					if len(values) > 0 {
						captured.Fields[name] = values[0]
					}
				}
				if files := form.File["File"]; len(files) > 0 {
					captured.FileName = files[0].Filename
					file, err := files[0].Open()
					if err != nil {
						t.Errorf("cannot open uploaded file: %v", err)
					} else {
						captured.Content, _ = io.ReadAll(file)
						file.Close()
					}
				}
			}
		} else {
			if err := json.Unmarshal(body, &captured.JSON); err != nil {
				t.Errorf("cannot parse JSON body: %v", err)
			}
		}

		status, responseBody, headers := respond(attempts)
		for name, value := range headers {
			w.Header().Set(name, value)
		}
		w.WriteHeader(status)
		io.WriteString(w, responseBody)
	}))
	t.Cleanup(server.Close)
	return server, &attempts, captured
}

func boundaryOf(contentType string) string {
	const marker = "boundary="
	index := strings.Index(contentType, marker)
	if index < 0 {
		return ""
	}
	return contentType[index+len(marker):]
}

func TestUploadFileSendsExpectedMultipartRequest(t *testing.T) {
	server, _, captured := newCapturingServer(t, func(int) (int, string, map[string]string) {
		return http.StatusCreated, `{"isNewFile":true,"status":"Pending","fileId":"f-1","releaseId":42}`, nil
	})
	client := New(Options{BaseURL: server.URL + "/releases", APIKey: "secret-key", MaxAttempts: 1})

	result, err := client.UploadFile(context.Background(), FileUpload{
		ReleaseName:      "Movie.Name.2024-GRP",
		FileType:         TypeNFO,
		OriginalFileName: "Movie.Name.2024-GRP.nfo",
		Category:         "Movies",
		FileHash:         strings.Repeat("a", 64),
		Content:          []byte("<nfo>content</nfo>"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != OutcomeUploaded || result.Status != "Pending" || result.FileID != "f-1" || result.ReleaseID != 42 {
		t.Errorf("result = %+v", result)
	}
	if captured.Path != "/releases/Movie.Name.2024-GRP/files" {
		t.Errorf("path = %q", captured.Path)
	}
	if captured.APIKey != "secret-key" {
		t.Errorf("X-Api-Key = %q", captured.APIKey)
	}
	wantFields := map[string]string{
		"ReleaseName":      "Movie.Name.2024-GRP",
		"FileType":         "NFO",
		"OriginalFileName": "Movie.Name.2024-GRP.nfo",
		"Category":         "Movies",
		"FileHash":         strings.Repeat("a", 64),
	}
	for name, value := range wantFields {
		if captured.Fields[name] != value {
			t.Errorf("field %s = %q, want %q", name, captured.Fields[name], value)
		}
	}
	if captured.FileName != "Movie.Name.2024-GRP.nfo" {
		t.Errorf("file part name = %q", captured.FileName)
	}
	if string(captured.Content) != "<nfo>content</nfo>" {
		t.Errorf("file content = %q", captured.Content)
	}
	if bytes.Contains(captured.Raw, []byte("secret-key")) {
		t.Error("request body contains the API key")
	}
}

func TestUploadFileOmitsEmptyFields(t *testing.T) {
	server, _, captured := newCapturingServer(t, func(int) (int, string, map[string]string) {
		return http.StatusCreated, `{"isNewFile":true}`, nil
	})
	client := New(Options{BaseURL: server.URL + "/releases", APIKey: "key", MaxAttempts: 1})

	if _, err := client.UploadFile(context.Background(), FileUpload{
		ReleaseName: "Release.2024",
		FileType:    TypeMediaInfo,
		Content:     []byte(`{"media":{}}`),
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := captured.Fields["OriginalFileName"]; ok {
		t.Error("OriginalFileName must be omitted for MediaInfo")
	}
	if _, ok := captured.Fields["Category"]; ok {
		t.Error("Category must be omitted when empty")
	}
	if captured.FileName != "Release.2024.json" {
		t.Errorf("file part name = %q, want Release.2024.json", captured.FileName)
	}
}

func TestUploadFileEscapesReleaseName(t *testing.T) {
	server, _, captured := newCapturingServer(t, func(int) (int, string, map[string]string) {
		return http.StatusCreated, `{"isNewFile":true}`, nil
	})
	client := New(Options{BaseURL: server.URL + "/releases", APIKey: "key", MaxAttempts: 1})

	if _, err := client.UploadFile(context.Background(), FileUpload{
		ReleaseName: "Release Name#1",
		FileType:    TypeNFO,
		Content:     []byte("x"),
	}); err != nil {
		t.Fatal(err)
	}
	if captured.Escaped != "/releases/Release%20Name%231/files" {
		t.Errorf("escaped path = %q", captured.Escaped)
	}
}

func TestUploadFileListSendsOnlySchemaFields(t *testing.T) {
	server, _, captured := newCapturingServer(t, func(int) (int, string, map[string]string) {
		return http.StatusCreated, `{"isNewFileList":true,"status":"Accepted","entryCount":2}`, nil
	})
	client := New(Options{BaseURL: server.URL + "/releases", APIKey: "key", MaxAttempts: 1})

	entries := []filelist.Entry{
		{FilePath: "Release.nfo", FileSizeBytes: 12},
		{FilePath: "Sub/movie.mkv", FileSizeBytes: 2048},
	}
	result, err := client.UploadFileList(context.Background(), FileListRequest{
		ReleaseName: "Release.2024-GRP",
		Category:    "TV",
		FileHash:    strings.Repeat("b", 64),
		Entries:     entries,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != OutcomeUploaded || result.Status != "Accepted" {
		t.Errorf("result = %+v", result)
	}
	if captured.Path != "/releases/Release.2024-GRP/filelists" {
		t.Errorf("path = %q", captured.Path)
	}

	wantKeys := map[string]bool{"releaseName": true, "category": true, "fileHash": true, "entries": true}
	if len(captured.JSON) != len(wantKeys) {
		t.Errorf("JSON keys = %v, want exactly 4 schema fields", rawKeysOf(captured.JSON))
	}
	for key := range wantKeys {
		if _, ok := captured.JSON[key]; !ok {
			t.Errorf("JSON is missing %q", key)
		}
	}

	var parsed struct {
		ReleaseName string           `json:"releaseName"`
		Category    string           `json:"category"`
		FileHash    string           `json:"fileHash"`
		Entries     []filelist.Entry `json:"entries"`
	}
	if err := json.Unmarshal(captured.Raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.ReleaseName != "Release.2024-GRP" || parsed.Category != "TV" || len(parsed.Entries) != 2 {
		t.Errorf("body = %+v", parsed)
	}
	if parsed.Entries[1].FilePath != "Sub/movie.mkv" || parsed.Entries[1].FileSizeBytes != 2048 {
		t.Errorf("entries = %+v", parsed.Entries)
	}
}

func TestUploadFileListAccepts202(t *testing.T) {
	server, _, _ := newCapturingServer(t, func(int) (int, string, map[string]string) {
		return http.StatusAccepted, `{"isNewFileList":true}`, nil
	})
	client := New(Options{BaseURL: server.URL, APIKey: "key", MaxAttempts: 1})
	result, err := client.UploadFileList(context.Background(), FileListRequest{
		ReleaseName: "Release",
		Entries:     []filelist.Entry{{FilePath: "a", FileSizeBytes: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != OutcomeUploaded {
		t.Errorf("outcome = %q", result.Outcome)
	}
}

func TestDuplicateResponseIsDetectedByMessage(t *testing.T) {
	server, attempts, _ := newCapturingServer(t, func(int) (int, string, map[string]string) {
		return http.StatusBadRequest, `{"message":"You have already submitted a file of this type to this release for this alias.","errorCode":"","details":null}`, nil
	})
	client := New(Options{BaseURL: server.URL, APIKey: "key", MaxAttempts: 3})

	result, err := client.UploadFile(context.Background(), FileUpload{ReleaseName: "Release", FileType: TypeNFO, Content: []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != OutcomeDuplicate {
		t.Errorf("outcome = %q, want duplicate", result.Outcome)
	}
	if *attempts != 1 {
		t.Errorf("attempts = %d, want 1", *attempts)
	}
}

func TestDuplicateResponseIsDetectedByFlag(t *testing.T) {
	server, _, _ := newCapturingServer(t, func(int) (int, string, map[string]string) {
		return http.StatusCreated, `{"isNewFile":false,"isNewFileList":false}`, nil
	})
	client := New(Options{BaseURL: server.URL, APIKey: "key", MaxAttempts: 1})

	fileResult, err := client.UploadFile(context.Background(), FileUpload{ReleaseName: "Release", FileType: TypeNFO, Content: []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	if fileResult.Outcome != OutcomeDuplicate {
		t.Errorf("file outcome = %q", fileResult.Outcome)
	}
	listResult, err := client.UploadFileList(context.Background(), FileListRequest{ReleaseName: "Release", Entries: []filelist.Entry{}})
	if err != nil {
		t.Fatal(err)
	}
	if listResult.Outcome != OutcomeDuplicate {
		t.Errorf("file list outcome = %q", listResult.Outcome)
	}
}

func TestAuthErrorIsNotRetriedAndKeyIsRedacted(t *testing.T) {
	server, attempts, _ := newCapturingServer(t, func(int) (int, string, map[string]string) {
		return http.StatusUnauthorized, `{"message":"invalid key super-secret"}`, nil
	})
	client := New(Options{BaseURL: server.URL, APIKey: "super-secret", MaxAttempts: 3})

	_, err := client.UploadFile(context.Background(), FileUpload{ReleaseName: "Release", FileType: TypeNFO, Content: []byte("x")})
	if err == nil {
		t.Fatal("expected an error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Kind != KindAuth {
		t.Fatalf("error = %v, want auth APIError", err)
	}
	if *attempts != 1 {
		t.Errorf("attempts = %d, want 1", *attempts)
	}
	if strings.Contains(err.Error(), "super-secret") {
		t.Error("error message contains the API key")
	}
}

func TestServerMessageIsRedacted(t *testing.T) {
	server, _, _ := newCapturingServer(t, func(int) (int, string, map[string]string) {
		return http.StatusBadRequest, `{"message":"token super-secret is invalid"}`, nil
	})
	client := New(Options{BaseURL: server.URL, APIKey: "super-secret", MaxAttempts: 1})

	_, err := client.UploadFile(context.Background(), FileUpload{ReleaseName: "Release", FileType: TypeNFO, Content: []byte("x")})
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "super-secret") {
		t.Error("error message contains the API key")
	}
	if !strings.Contains(err.Error(), "[redacted]") {
		t.Errorf("error message was not redacted: %v", err)
	}
}

func TestValidationErrorIsNotRetried(t *testing.T) {
	server, attempts, _ := newCapturingServer(t, func(int) (int, string, map[string]string) {
		return http.StatusBadRequest, `{"title":"Bad Request","detail":"The Category field is invalid."}`, nil
	})
	client := New(Options{BaseURL: server.URL, APIKey: "key", MaxAttempts: 3})

	_, err := client.UploadFileList(context.Background(), FileListRequest{ReleaseName: "Release", Entries: []filelist.Entry{}})
	if err == nil {
		t.Fatal("expected an error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Kind != KindValidation {
		t.Fatalf("error = %v, want validation APIError", err)
	}
	if *attempts != 1 {
		t.Errorf("attempts = %d, want 1", *attempts)
	}
	if !strings.Contains(err.Error(), "Category") {
		t.Errorf("error does not contain the server detail: %v", err)
	}
}

func TestNonJSONSuccessResponseIsRejected(t *testing.T) {
	server, attempts, _ := newCapturingServer(t, func(int) (int, string, map[string]string) {
		return http.StatusOK, "<html>maintenance</html>", nil
	})
	client := New(Options{BaseURL: server.URL, APIKey: "key", MaxAttempts: 3})

	_, err := client.UploadFile(context.Background(), FileUpload{ReleaseName: "Release", FileType: TypeNFO, Content: []byte("x")})
	if err == nil {
		t.Fatal("expected an error for a non-JSON success response")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Kind != KindUnexpected {
		t.Fatalf("error = %v, want unexpected APIError", err)
	}
	if *attempts != 1 {
		t.Errorf("attempts = %d, want 1", *attempts)
	}
}

func TestRetryHonoursRetryAfter(t *testing.T) {
	server, attempts, _ := newCapturingServer(t, func(attempt int) (int, string, map[string]string) {
		if attempt == 1 {
			return http.StatusTooManyRequests, `{"message":"slow down"}`, map[string]string{"Retry-After": "7"}
		}
		return http.StatusCreated, `{"isNewFile":true}`, nil
	})
	var sleeps []time.Duration
	client := New(Options{
		BaseURL:     server.URL,
		APIKey:      "key",
		MaxAttempts: 3,
		Sleep: func(context.Context, time.Duration) error {
			return nil
		},
	})
	client.sleep = func(ctx context.Context, duration time.Duration) error {
		sleeps = append(sleeps, duration)
		return nil
	}

	if _, err := client.UploadFile(context.Background(), FileUpload{ReleaseName: "Release", FileType: TypeNFO, Content: []byte("x")}); err != nil {
		t.Fatal(err)
	}
	if *attempts != 2 {
		t.Errorf("attempts = %d, want 2", *attempts)
	}
	if len(sleeps) != 1 || sleeps[0] != 7*time.Second {
		t.Errorf("sleeps = %v, want [7s]", sleeps)
	}
}

func TestServerErrorsAreRetriedUntilBudgetIsExhausted(t *testing.T) {
	server, attempts, _ := newCapturingServer(t, func(int) (int, string, map[string]string) {
		return http.StatusInternalServerError, `{"message":"boom"}`, nil
	})
	var sleeps []time.Duration
	client := New(Options{
		BaseURL:        server.URL,
		APIKey:         "key",
		MaxAttempts:    3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     20 * time.Millisecond,
	})
	client.sleep = func(ctx context.Context, duration time.Duration) error {
		sleeps = append(sleeps, duration)
		return nil
	}

	_, err := client.UploadFile(context.Background(), FileUpload{ReleaseName: "Release", FileType: TypeNFO, Content: []byte("x")})
	if err == nil {
		t.Fatal("expected an error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Kind != KindServer {
		t.Fatalf("error = %v, want server APIError", err)
	}
	if *attempts != 3 {
		t.Errorf("attempts = %d, want 3", *attempts)
	}
	if len(sleeps) != 2 {
		t.Fatalf("sleeps = %v, want 2 backoffs", sleeps)
	}
	for _, duration := range sleeps {
		if duration <= 0 || duration > 30*time.Millisecond {
			t.Errorf("backoff = %v, want jittered value around 10-20ms", duration)
		}
	}
	if !strings.Contains(err.Error(), "nach 3 Versuchen") {
		t.Errorf("error = %v, want attempt count", err)
	}
}

func TestNetworkErrorsAreRetried(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := server.URL
	server.Close()

	client := New(Options{BaseURL: url, APIKey: "key", MaxAttempts: 2})
	client.sleep = func(context.Context, time.Duration) error { return nil }

	_, err := client.UploadFile(context.Background(), FileUpload{ReleaseName: "Release", FileType: TypeNFO, Content: []byte("x")})
	if err == nil {
		t.Fatal("expected an error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Kind != KindNetwork {
		t.Fatalf("error = %v, want network APIError", err)
	}
}

func rawKeysOf(values map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
