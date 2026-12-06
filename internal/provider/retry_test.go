package provider

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRetrySafeFailure(t *testing.T) {
	calls := 0
	err := Retry(context.Background(), RetryConfig{Attempts: 3, BaseDelay: time.Millisecond, MaxDelay: time.Millisecond}, func() error {
		calls++
		if calls < 3 {
			return &RequestError{SafeRetry: true}
		}
		return nil
	})
	if err != nil || calls != 3 {
		t.Fatalf("calls = %d, err = %v", calls, err)
	}
}

func TestRetryUnknownOutcome(t *testing.T) {
	calls := 0
	err := Retry(context.Background(), RetryConfig{Attempts: 3}, func() error {
		calls++
		return &RequestError{OutcomeUnknown: true}
	})
	var requestErr *RequestError
	if calls != 1 || !errors.As(err, &requestErr) || !requestErr.OutcomeUnknown {
		t.Fatalf("calls = %d, err = %v", calls, err)
	}
}

func TestRetryCanceledWait(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	calls := 0
	err := Retry(ctx, RetryConfig{Attempts: 3, BaseDelay: time.Second, MaxDelay: time.Second}, func() error {
		calls++
		return &RequestError{SafeRetry: true}
	})
	if calls != 1 || err == nil {
		t.Fatalf("calls = %d, err = %v", calls, err)
	}
}

func TestRetryAfterValues(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	for _, tc := range []struct {
		raw  string
		want time.Duration
	}{
		{"2", 2 * time.Second}, {"-1", 0}, {"bad", 0}, {now.Add(3 * time.Second).Format(time.RFC1123), 0}, {now.Add(3 * time.Second).Format("Mon, 02 Jan 2006 15:04:05 GMT"), 3 * time.Second}, {"9223372036854775807", time.Duration(1<<63 - 1)},
	} {
		if got := RetryAfter(tc.raw, now); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.raw, got, tc.want)
		}
	}
}

func TestRetryCancellationDuringWait(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- Retry(ctx, RetryConfig{Attempts: 3}, func() error { calls++; close(started); return &RequestError{SafeRetry: true, RetryAfter: "60"} })
	}()
	<-started
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || calls != 1 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	case <-time.After(time.Second):
		t.Fatal("wait was not canceled")
	}
}

func TestRetryHonorsDeadlineAndLimit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	calls := 0
	err := Retry(ctx, RetryConfig{Attempts: 99, BaseDelay: time.Nanosecond, MaxDelay: time.Nanosecond}, func() error { calls++; return &RequestError{SafeRetry: true} })
	if calls != 3 || err == nil {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	calls = 0
	start := time.Now()
	err = Retry(ctx, RetryConfig{Attempts: 3}, func() error { calls++; return &RequestError{SafeRetry: true, RetryAfter: "60"} })
	if calls != 1 || err == nil || time.Since(start) > 50*time.Millisecond {
		t.Fatal("wait exceeded deadline")
	}
}
