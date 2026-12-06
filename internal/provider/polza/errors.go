package polza

import "fmt"

type responseError struct {
	HTTPStatus int
	RetryAfter string
	TraceID    string
	APIError   *apiError
	Cause      error
}

func (e *responseError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("Polza response: HTTP %d: %v", e.HTTPStatus, e.Cause)
	}
	if e.APIError != nil {
		return fmt.Sprintf("Polza response: HTTP %d, API code %s", e.HTTPStatus, e.APIError.Code)
	}
	return fmt.Sprintf("Polza response: unexpected HTTP status %d", e.HTTPStatus)
}

func (e *responseError) Unwrap() error {
	return e.Cause
}

func (e *responseError) HTTPStatusCode() int     { return e.HTTPStatus }
func (e *responseError) RetryAfterValue() string { return e.RetryAfter }
