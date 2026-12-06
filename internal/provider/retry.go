package provider

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type RetryConfig struct {
	Attempts  int
	BaseDelay time.Duration
	MaxDelay  time.Duration
}

func Retry(ctx context.Context, cfg RetryConfig, operation func() error) error {
	if cfg.Attempts < 1 {
		cfg.Attempts = 3
	}
	if cfg.Attempts > 3 {
		cfg.Attempts = 3
	}
	if cfg.BaseDelay <= 0 {
		cfg.BaseDelay = 200 * time.Millisecond
	}
	if cfg.MaxDelay <= 0 {
		cfg.MaxDelay = 2 * time.Second
	}
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := operation()
		if err == nil {
			return nil
		}
		var requestErr *RequestError
		if errors.As(err, &requestErr) && requestErr.OutcomeUnknown {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if attempt >= cfg.Attempts || requestErr == nil || !requestErr.SafeRetry {
			return err
		}
		delay := cfg.BaseDelay
		if attempt > 1 && delay <= cfg.MaxDelay/2 {
			delay *= 2
		} else if attempt > 1 {
			delay = cfg.MaxDelay
		}
		if delay > cfg.MaxDelay {
			delay = cfg.MaxDelay
		}
		delay = time.Duration(float64(delay) * rand.Float64())
		if minimum := RetryAfter(requestErr.RetryAfter, time.Now()); minimum > delay {
			delay = minimum
		}
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= delay {
			return err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func RetryAfter(raw string, now time.Time) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if seconds, err := strconv.ParseUint(raw, 10, 64); err == nil {
		const max = time.Duration(1<<63 - 1)
		if seconds > uint64(max/time.Second) {
			return max
		}
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(raw); err == nil && when.After(now) {
		return when.Sub(now)
	}
	return 0
}
