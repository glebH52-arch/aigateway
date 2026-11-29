package openrouter

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchModels(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		wantCount int
		wantError string
	}{
		{
			name:      "catalog",
			status:    http.StatusOK,
			body:      `{"data":[{"id":"test/model","name":"Test model","context_length":8192,"pricing":{"prompt":"0","completion":"0.000002"},"top_provider":{"max_completion_tokens":1024}}]}`,
			wantCount: 1,
		},
		{
			name:   "empty catalog",
			status: http.StatusOK,
			body:   `{"data":[]}`,
		},
		{
			name:      "rate limited",
			status:    http.StatusTooManyRequests,
			body:      `{"error":{"message":"Too many requests"}}`,
			wantError: "HTTP status 429",
		},
		{
			name:      "invalid json",
			status:    http.StatusOK,
			body:      `{"data":`,
			wantError: "decode OpenRouter models",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/v1/models" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer test-key" {
					t.Error("missing or incorrect authorization")
				}
				if r.Header.Get("Accept") != "application/json" {
					t.Error("missing or incorrect Accept header")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer server.Close()

			adapter := New(server.Client(), "test-key", server.URL+"/api/v1/")
			result, err := adapter.fetchModels(context.Background())
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("expected error containing %q, got %v", tt.wantError, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(result) != tt.wantCount {
				t.Fatalf("expected %d models, got %d", tt.wantCount, len(result))
			}
			if len(result) > 0 {
				if result[0].ID != "test/model" || result[0].Name != "Test model" {
					t.Fatalf("unexpected model: %+v", result[0])
				}
				if result[0].Pricing == nil || result[0].Pricing.Prompt == nil || *result[0].Pricing.Prompt != "0" {
					t.Fatal("zero price must be preserved")
				}
				if result[0].TopProvider == nil || result[0].TopProvider.MaxCompletionTokens == nil || *result[0].TopProvider.MaxCompletionTokens != 1024 {
					t.Fatal("output token limit was not decoded")
				}
			}
		})
	}
}

func TestFetchModelsCanceled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("canceled request must not reach the server")
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	adapter := New(server.Client(), "test-key", server.URL)
	_, err := adapter.fetchModels(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestListModels(t *testing.T) {

}
