package webhook

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSendPostsJSONPayload(t *testing.T) {
	var received map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			t.Errorf("method = %s", request.Method)
		}
		if request.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content type = %q", request.Header.Get("Content-Type"))
		}
		body, _ := io.ReadAll(request.Body)
		if err := json.Unmarshal(body, &received); err != nil {
			t.Errorf("payload is not JSON: %v", err)
		}
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	notifier := New(server.URL, time.Second)
	if err := notifier.Send(map[string]string{"result": "ok"}); err != nil {
		t.Fatal(err)
	}
	if received["result"] != "ok" {
		t.Errorf("payload = %v", received)
	}
}

func TestSendReportsHTTPErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
		writer.Write([]byte("boom"))
	}))
	defer server.Close()

	notifier := New(server.URL, time.Second)
	err := notifier.Send(map[string]string{"result": "ok"})
	if err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("Send() error = %v", err)
	}
}

func TestSendRedactsWebhookURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := server.URL
	server.Close()

	notifier := New(url, time.Second)
	err := notifier.Send(map[string]string{"result": "ok"})
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), url) {
		t.Errorf("error contains the webhook URL: %v", err)
	}
	if !strings.Contains(err.Error(), "[webhook]") {
		t.Errorf("error was not redacted: %v", err)
	}
}

func TestNilNotifierIsNoOp(t *testing.T) {
	var notifier *Notifier
	if err := notifier.Send(map[string]string{"result": "ok"}); err != nil {
		t.Fatalf("Send() = %v", err)
	}
}
