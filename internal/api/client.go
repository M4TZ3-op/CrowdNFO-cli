package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"crowdnfo-cli/internal/filelist"
)

type FileType string

const (
	TypeNFO       FileType = "NFO"
	TypeMediaInfo FileType = "MediaInfo"
)

type Outcome string

const (
	OutcomeUploaded  Outcome = "uploaded"
	OutcomeDuplicate Outcome = "duplicate"
)

const (
	maxResponseBytes = 1 << 20
	maxRetryAfter    = 5 * time.Minute
	defaultUserAgent = "crowdnfo-cli"
)

type FileUpload struct {
	ReleaseName      string
	FileType         FileType
	OriginalFileName string
	Category         string
	FileHash         string
	Content          []byte
}

type FileListRequest struct {
	ReleaseName string           `json:"releaseName,omitempty"`
	Category    string           `json:"category,omitempty"`
	FileHash    string           `json:"fileHash,omitempty"`
	Entries     []filelist.Entry `json:"entries"`
}

type Result struct {
	Outcome    Outcome
	Status     string
	ReleaseID  int
	FileID     string
	FileListID string
	Detail     string
}

type Options struct {
	BaseURL        string
	APIKey         string
	UserAgent      string
	HTTPClient     *http.Client
	MaxAttempts    int
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
	Sleep          func(context.Context, time.Duration) error
}

type Client struct {
	baseURL        string
	apiKey         string
	userAgent      string
	httpClient     *http.Client
	maxAttempts    int
	initialBackoff time.Duration
	maxBackoff     time.Duration
	sleep          func(context.Context, time.Duration) error
}

func New(opts Options) *Client {
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 120 * time.Second}
	}
	userAgent := opts.UserAgent
	if userAgent == "" {
		userAgent = defaultUserAgent
	}
	maxAttempts := opts.MaxAttempts
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	sleep := opts.Sleep
	if sleep == nil {
		sleep = sleepContext
	}
	return &Client{
		baseURL:        strings.TrimRight(opts.BaseURL, "/"),
		apiKey:         opts.APIKey,
		userAgent:      userAgent,
		httpClient:     client,
		maxAttempts:    maxAttempts,
		initialBackoff: opts.InitialBackoff,
		maxBackoff:     opts.MaxBackoff,
		sleep:          sleep,
	}
}

func (c *Client) UploadFile(ctx context.Context, upload FileUpload) (Result, error) {
	body, contentType, err := buildMultipart(upload)
	if err != nil {
		return Result{}, err
	}
	endpoint := c.baseURL + "/" + url.PathEscape(upload.ReleaseName) + "/files"
	return c.doWithRetry(ctx, endpoint, contentType, body)
}

func (c *Client) UploadFileList(ctx context.Context, request FileListRequest) (Result, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return Result{}, fmt.Errorf("cannot encode file list: %w", err)
	}
	endpoint := c.baseURL + "/" + url.PathEscape(request.ReleaseName) + "/filelists"
	return c.doWithRetry(ctx, endpoint, "application/json", body)
}

func buildMultipart(upload FileUpload) ([]byte, string, error) {
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)

	fields := []struct{ name, value string }{
		{"ReleaseName", upload.ReleaseName},
		{"FileType", string(upload.FileType)},
		{"OriginalFileName", upload.OriginalFileName},
		{"FileHash", upload.FileHash},
		{"Category", upload.Category},
	}
	for _, field := range fields {
		if field.value == "" {
			continue
		}
		if err := writer.WriteField(field.name, field.value); err != nil {
			return nil, "", fmt.Errorf("cannot build multipart field %s: %w", field.name, err)
		}
	}

	part, err := writer.CreateFormFile("File", partFileName(upload))
	if err != nil {
		return nil, "", fmt.Errorf("cannot build multipart file part: %w", err)
	}
	if _, err := part.Write(upload.Content); err != nil {
		return nil, "", fmt.Errorf("cannot write multipart file part: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("cannot finish multipart body: %w", err)
	}
	return buffer.Bytes(), writer.FormDataContentType(), nil
}

func partFileName(upload FileUpload) string {
	if upload.FileType == TypeNFO && upload.OriginalFileName != "" {
		return filepath.Base(upload.OriginalFileName)
	}
	return upload.ReleaseName + ".json"
}

func (c *Client) doWithRetry(ctx context.Context, endpoint, contentType string, body []byte) (Result, error) {
	var lastErr error
	for attempt := 1; attempt <= c.maxAttempts; attempt++ {
		result, retry, retryAfter, err := c.doOnce(ctx, endpoint, contentType, body)
		if err == nil {
			return result, nil
		}
		lastErr = err
		if !retry || attempt == c.maxAttempts {
			if retry {
				return Result{}, fmt.Errorf("%w (nach %d Versuchen)", lastErr, c.maxAttempts)
			}
			return Result{}, lastErr
		}
		if sleepErr := c.sleep(ctx, c.backoff(attempt, retryAfter)); sleepErr != nil {
			return Result{}, sleepErr
		}
	}
	return Result{}, lastErr
}

func (c *Client) doOnce(ctx context.Context, endpoint, contentType string, body []byte) (Result, bool, time.Duration, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return Result{}, false, 0, fmt.Errorf("cannot create request: %w", err)
	}
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Api-Key", c.apiKey)
	request.Header.Set("User-Agent", c.userAgent)

	response, err := c.httpClient.Do(request)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Result{}, false, 0, ctxErr
		}
		return Result{}, true, 0, &APIError{Kind: KindNetwork, Message: "network error: " + c.redact(err.Error())}
	}
	defer response.Body.Close()

	data, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if readErr != nil {
		return Result{}, true, 0, &APIError{Kind: KindNetwork, StatusCode: response.StatusCode, Message: "cannot read response: " + c.redact(readErr.Error())}
	}

	status := response.StatusCode
	if status >= 200 && status <= 299 {
		result, parseErr := c.parseSuccess(data)
		return result, false, 0, parseErr
	}

	message := c.extractMessage(data)
	retryAfter := parseRetryAfter(response.Header.Get("Retry-After"))

	if isDuplicateResponse(status, data) {
		if message == "" {
			message = "already submitted"
		}
		return Result{Outcome: OutcomeDuplicate, Detail: message}, false, 0, nil
	}

	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return Result{}, false, 0, &APIError{Kind: KindAuth, StatusCode: status, Message: "authentication failed, check the API key"}
	case status == http.StatusNotFound:
		return Result{}, false, 0, &APIError{Kind: KindNotFound, StatusCode: status, Message: withMessage("endpoint or release not found", message)}
	case status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500:
		kind := KindServer
		if status == http.StatusTooManyRequests {
			kind = KindRateLimited
		}
		return Result{}, true, retryAfter, &APIError{Kind: kind, StatusCode: status, Message: withMessage("server rejected the request", message)}
	case status >= 400 && status < 500:
		return Result{}, false, 0, &APIError{Kind: KindValidation, StatusCode: status, Message: withMessage("request rejected", message)}
	default:
		return Result{}, false, 0, &APIError{Kind: KindUnexpected, StatusCode: status, Message: withMessage("unexpected response", message)}
	}
}

func (c *Client) parseSuccess(data []byte) (Result, error) {
	result := Result{Outcome: OutcomeUploaded}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return result, nil
	}
	var parsed submissionResponse
	if err := json.Unmarshal(trimmed, &parsed); err != nil {
		return Result{}, &APIError{
			Kind:    KindUnexpected,
			Message: "unexpected non-JSON response: " + c.redact(truncate(string(trimmed), 200)),
		}
	}
	if parsed.IsNewFile != nil && !*parsed.IsNewFile {
		result.Outcome = OutcomeDuplicate
	}
	if parsed.IsNewFileList != nil && !*parsed.IsNewFileList {
		result.Outcome = OutcomeDuplicate
	}
	result.Status = parsed.Status
	result.ReleaseID = parsed.ReleaseID
	result.FileID = parsed.FileID
	result.FileListID = parsed.FileListID
	result.Detail = parsed.describe()
	return result, nil
}

func (c *Client) extractMessage(data []byte) string {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return ""
	}
	var parsed submissionResponse
	if err := json.Unmarshal(trimmed, &parsed); err == nil {
		if msg := parsed.serverMessage(); msg != "" {
			return c.redact(msg)
		}
	}
	return c.redact(truncate(string(trimmed), 500))
}

func (c *Client) redact(value string) string {
	if c.apiKey == "" {
		return value
	}
	return strings.ReplaceAll(value, c.apiKey, "[redacted]")
}

func (c *Client) backoff(attempt int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		if retryAfter > maxRetryAfter {
			return maxRetryAfter
		}
		return retryAfter
	}
	if c.initialBackoff <= 0 {
		return 0
	}
	delay := c.initialBackoff
	for i := 1; i < attempt; i++ {
		delay *= 2
		if c.maxBackoff > 0 && delay >= c.maxBackoff {
			delay = c.maxBackoff
			break
		}
	}
	if c.maxBackoff > 0 && delay > c.maxBackoff {
		delay = c.maxBackoff
	}
	factor := 0.8 + rand.Float64()*0.4
	return time.Duration(float64(delay) * factor)
}

func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds <= 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		delay := time.Until(when)
		if delay > 0 {
			return delay
		}
	}
	return 0
}

func isDuplicateResponse(status int, data []byte) bool {
	if status != http.StatusBadRequest && status != http.StatusConflict {
		return false
	}
	return strings.Contains(strings.ToLower(string(data)), "already submitted")
}

func sleepContext(ctx context.Context, duration time.Duration) error {
	if duration <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func withMessage(prefix, message string) string {
	if message == "" {
		return prefix
	}
	return prefix + ": " + message
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "…"
}
