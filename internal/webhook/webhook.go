package webhook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Notifier struct {
	url    string
	client *http.Client
}

// New returns nil when no URL is configured.
func New(url string, timeout time.Duration) *Notifier {
	if strings.TrimSpace(url) == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Notifier{url: strings.TrimSpace(url), client: &http.Client{Timeout: timeout}}
}

func (n *Notifier) Send(payload any) error {
	if n == nil {
		return nil
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("cannot encode webhook payload: %w", err)
	}
	request, err := http.NewRequest(http.MethodPost, n.url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("cannot create webhook request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "crowdnfo-cli")

	response, err := n.client.Do(request)
	if err != nil {
		return fmt.Errorf("webhook request failed: %s", n.redact(err.Error()))
	}
	defer response.Body.Close()

	data, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("webhook returned HTTP %d: %s", response.StatusCode, n.redact(truncate(string(data), 300)))
	}
	return nil
}

func (n *Notifier) redact(value string) string {
	return strings.ReplaceAll(value, n.url, "[webhook]")
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "…"
}
