package routerai

import (
	"encoding/json"
	"fmt"
)

type chatResponseError struct {
	HTTPStatus int
	RetryAfter string
	APIError   json.RawMessage
	Cause      error
}

func (e *chatResponseError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("RouterAI response: HTTP %d: %v", e.HTTPStatus, e.Cause)
	}
	if len(e.APIError) > 0 {
		return fmt.Sprintf("RouterAI response: HTTP %d, provider reported an error", e.HTTPStatus)
	}
	return fmt.Sprintf("RouterAI response: unexpected HTTP status %d", e.HTTPStatus)
}

func (e *chatResponseError) Unwrap() error {
	return e.Cause
}

func (e *chatResponseError) HTTPStatusCode() int     { return e.HTTPStatus }
func (e *chatResponseError) RetryAfterValue() string { return e.RetryAfter }
