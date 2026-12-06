package config

import (
	"testing"
	"time"
)

func TestRetryConfig(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "local")
	t.Setenv("GRPC_ADDRESS", "127.0.0.1:50051")
	t.Setenv("REQUEST_TIMEOUT", "60s")
	t.Setenv("SHUTDOWN_TIMEOUT", "10s")
	t.Setenv("RETRY_ATTEMPTS", "3")
	t.Setenv("RETRY_BASE_DELAY", "200ms")
	t.Setenv("RETRY_MAX_DELAY", "2s")
	cfg, err := Load()
	if err != nil || cfg.RetryAttempts != 3 || cfg.RetryBaseDelay != 200*time.Millisecond {
		t.Fatalf("invalid retry settings: %v", err)
	}
	for _, value := range []string{"0", "4", "bad"} {
		t.Setenv("RETRY_ATTEMPTS", value)
		if _, err := Load(); err == nil {
			t.Fatalf("accepted %s", value)
		}
	}
	t.Setenv("RETRY_ATTEMPTS", "3")
	t.Setenv("RETRY_MAX_DELAY", "1ms")
	if _, err := Load(); err == nil {
		t.Fatal("accepted max delay below base")
	}
}
