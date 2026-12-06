package openrouter

import "fmt"

type chatResponseError struct {
	HTTPStatus int
	RetryAfter string
	APIError   *chatError
	Cause      error
}

func (e *chatResponseError) Error() string {
	if e.APIError != nil {
		return fmt.Sprintf("OpenRouter response: HTTP %d, API code %d: %s", e.HTTPStatus, e.APIError.Code, e.APIError.Message)
	}
	if e.Cause != nil {
		return fmt.Sprintf("OpenRouter response: HTTP %d: %v", e.HTTPStatus, e.Cause)
	}
	return fmt.Sprintf("OpenRouter response: unexpected HTTP status %d", e.HTTPStatus)
}

func (e *chatResponseError) Unwrap() error {
	return e.Cause
}

func (e *chatResponseError) HTTPStatusCode() int {
	if e.HTTPStatus == 200 && e.APIError != nil && e.APIError.Code >= 400 && e.APIError.Code <= 599 {
		return e.APIError.Code
	}
	return e.HTTPStatus
}
func (e *chatResponseError) RetryAfterValue() string { return e.RetryAfter }
