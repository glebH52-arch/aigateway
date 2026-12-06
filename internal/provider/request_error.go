package provider

import "fmt"

type RequestError struct {
	Provider       string
	Status         int
	RetryAfter     string
	SafeRetry      bool
	OutcomeUnknown bool
	Cause          error
}

func (e *RequestError) Error() string {
	return fmt.Sprintf("%s request failed: HTTP %d, safe_retry=%t, outcome_unknown=%t", e.Provider, e.Status, e.SafeRetry, e.OutcomeUnknown)
}

func (e *RequestError) Unwrap() error {
	return e.Cause
}
