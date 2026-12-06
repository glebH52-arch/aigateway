package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	GRPCAddress     string
	RequestTimeout  time.Duration
	ShutdownTimeout time.Duration
	RetryAttempts   int
	RetryBaseDelay  time.Duration
	RetryMaxDelay   time.Duration
	Providers       []ProviderConfig
}

type ProviderConfig struct {
	Name    string
	APIKey  string
	BaseURL string
}

func Load() (Config, error) {
	cfg := Config{
		GRPCAddress: envOrDefault("GRPC_ADDRESS", "127.0.0.1:50051"),
	}

	address, err := netip.ParseAddrPort(cfg.GRPCAddress)
	if err != nil || address.Port() == 0 {
		return Config{}, fmt.Errorf("GRPC_ADDRESS must contain an IP address and a port from 1 to 65535")
	}
	ip := address.Addr().Unmap()
	if !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsUnspecified() {
		return Config{}, fmt.Errorf("GRPC_ADDRESS must use a loopback, private or unspecified IP address")
	}

	cfg.RequestTimeout, err = durationFromEnv("REQUEST_TIMEOUT", 60*time.Second)
	if err != nil {
		return Config{}, err
	}
	cfg.ShutdownTimeout, err = durationFromEnv("SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}

	cfg.RetryAttempts = 3
	if raw := os.Getenv("RETRY_ATTEMPTS"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 3 {
			return Config{}, fmt.Errorf("RETRY_ATTEMPTS must be from 1 to 3")
		}
		cfg.RetryAttempts = value
	}
	cfg.RetryBaseDelay, err = durationFromEnv("RETRY_BASE_DELAY", 200*time.Millisecond)
	if err != nil {
		return Config{}, err
	}
	cfg.RetryMaxDelay, err = durationFromEnv("RETRY_MAX_DELAY", 2*time.Second)
	if err != nil {
		return Config{}, err
	}
	if cfg.RetryMaxDelay < cfg.RetryBaseDelay {
		return Config{}, fmt.Errorf("RETRY_MAX_DELAY must be at least RETRY_BASE_DELAY")
	}

	providers := []struct {
		name    string
		prefix  string
		baseURL string
	}{
		{name: "openrouter", prefix: "OPENROUTER", baseURL: "https://openrouter.ai/api/v1"},
		{name: "routerai", prefix: "ROUTERAI", baseURL: "https://routerai.ru/api/v1"},
		{name: "polza", prefix: "POLZA", baseURL: "https://polza.ai/api/v1"},
	}

	for _, provider := range providers {
		keyName := provider.prefix + "_API_KEY"
		apiKey := strings.TrimSpace(os.Getenv(keyName))
		if apiKey == "" {
			continue
		}
		if strings.ContainsAny(apiKey, " \t\r\n") {
			return Config{}, fmt.Errorf("%s must not contain whitespace", keyName)
		}

		urlName := provider.prefix + "_BASE_URL"
		baseURL := envOrDefault(urlName, provider.baseURL)
		if err := validateBaseURL(baseURL); err != nil {
			return Config{}, fmt.Errorf("%s: %w", urlName, err)
		}

		cfg.Providers = append(cfg.Providers, ProviderConfig{
			Name:    provider.name,
			APIKey:  apiKey,
			BaseURL: strings.TrimRight(baseURL, "/"),
		})
	}
	if len(cfg.Providers) == 0 {
		return Config{}, fmt.Errorf("set at least one provider key: OPENROUTER_API_KEY, ROUTERAI_API_KEY or POLZA_API_KEY")
	}

	return cfg, nil
}

func envOrDefault(name, fallback string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	return value
}

func durationFromEnv(name string, fallback time.Duration) (time.Duration, error) {
	raw := envOrDefault(name, fallback.String())
	duration, err := time.ParseDuration(raw)
	if err != nil || duration <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration, for example 30s or 2m", name)
	}
	return duration, nil
}

func validateBaseURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.Opaque != "" {
		return fmt.Errorf("must be an absolute HTTPS URL")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return fmt.Errorf("must not contain credentials, a query or a fragment")
	}
	if strings.HasSuffix(parsed.Host, ":") {
		return fmt.Errorf("URL port must not be empty")
	}
	if port := parsed.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return fmt.Errorf("URL port must be from 1 to 65535")
		}
	}
	return nil
}
