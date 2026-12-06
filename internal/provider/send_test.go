package provider

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestSendLostResponseDoesNotRepeat(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close()
	}))
	defer server.Close()
	err := Retry(context.Background(), RetryConfig{Attempts: 3}, func() error {
		req, _ := http.NewRequest(http.MethodPost, server.URL, http.NoBody)
		_, err := Send(server.Client(), req, "test")
		return err
	})
	var requestErr *RequestError
	if calls.Load() != 1 || !errors.As(err, &requestErr) || !requestErr.OutcomeUnknown {
		t.Fatalf("calls=%d err=%v", calls.Load(), err)
	}
}

func TestSendConnectFailureCanRepeat(t *testing.T) {
	var calls atomic.Int32
	client := &http.Client{Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		calls.Add(1)
		return nil, errors.New("connection refused")
	}}}
	err := Retry(context.Background(), RetryConfig{Attempts: 3, BaseDelay: time.Nanosecond, MaxDelay: time.Nanosecond}, func() error {
		req, _ := http.NewRequest(http.MethodPost, "http://local.invalid", http.NoBody)
		_, err := Send(client, req, "test")
		return err
	})
	if err == nil || calls.Load() != 3 {
		t.Fatalf("calls=%d err=%v", calls.Load(), err)
	}
}

func TestSendDoesNotFollowRedirect(t *testing.T) {
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 307) }))
	defer server.Close()
	req, _ := http.NewRequest(http.MethodPost, server.URL, http.NoBody)
	resp, err := Send(server.Client(), req, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 307 || calls.Load() != 0 {
		t.Fatal("redirect followed")
	}
}

func TestClassifyIncompleteResponse(t *testing.T) {
	err := ClassifyResponse("test", io.ErrUnexpectedEOF)
	var requestErr *RequestError
	if !errors.As(err, &requestErr) || !requestErr.OutcomeUnknown || requestErr.SafeRetry {
		t.Fatal(err)
	}
}
