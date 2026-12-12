package setup

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTestConnectionUsesAnonymousGet(t *testing.T) {
	var method, pageSize, apiKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		pageSize = r.URL.Query().Get("pageSize")
		apiKey = r.Header.Get("X-Api-Key")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"items":[],"totalCount":0}`))
	}))
	defer server.Close()

	if err := TestConnection(context.Background(), server.URL); err != nil {
		t.Fatalf("TestConnection() error = %v", err)
	}
	if method != http.MethodGet {
		t.Errorf("method = %q, want GET", method)
	}
	if pageSize != "1" {
		t.Errorf("pageSize = %q, want 1", pageSize)
	}
	if apiKey != "" {
		t.Error("connection test sent the API key")
	}
}

func TestTestConnectionReportsHTTPErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()

	if err := TestConnection(context.Background(), server.URL); err == nil {
		t.Fatal("TestConnection() accepted a 500 response")
	}
}

func TestTestConnectionReportsNetworkErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := server.URL
	server.Close()

	if err := TestConnection(context.Background(), url); err == nil {
		t.Fatal("TestConnection() accepted a closed server")
	}
}

func TestTestConnectionRejectsInvalidURL(t *testing.T) {
	if err := TestConnection(context.Background(), "://nope"); err == nil {
		t.Fatal("TestConnection() accepted an invalid URL")
	}
}
