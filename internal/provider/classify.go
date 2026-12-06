package provider

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
)

type HTTPError interface {
	error
	HTTPStatusCode() int
	RetryAfterValue() string
}

func ClassifyResponse(name string, err error) error {
	if err == nil {
		return nil
	}
	var finishErr *FinishReasonError
	if errors.As(err, &finishErr) {
		return err
	}
	var requestErr *RequestError
	if errors.As(err, &requestErr) {
		return err
	}
	result := &RequestError{Provider: name, Cause: err}
	var httpErr HTTPError
	if errors.As(err, &httpErr) {
		result.Status = httpErr.HTTPStatusCode()
		result.RetryAfter = httpErr.RetryAfterValue()
		result.OutcomeUnknown = result.Status >= 500 || result.Status == http.StatusRequestTimeout
	}
	var netErr net.Error
	if (result.Status == 0 || result.Status < 300) && (errors.As(err, &netErr) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		result.OutcomeUnknown = true
	}
	return result
}

func ClassifyCatalog(name string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var requestErr *RequestError
	if errors.As(err, &requestErr) {
		return err
	}
	result := &RequestError{Provider: name, Cause: err}
	var httpErr HTTPError
	if errors.As(err, &httpErr) {
		result.Status = httpErr.HTTPStatusCode()
		result.RetryAfter = httpErr.RetryAfterValue()
		result.SafeRetry = result.Status == 429 || result.Status == 408 || result.Status >= 500
	}
	var netErr net.Error
	if (result.Status == 0 || result.Status < 300) && (errors.As(err, &netErr) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF)) {
		result.SafeRetry = true
	}
	return result
}
