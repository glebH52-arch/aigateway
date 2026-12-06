package provider

import (
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
)

func Send(client *http.Client, request *http.Request, name string) (*http.Response, error) {
	if err := request.Context().Err(); err != nil {
		return nil, err
	}
	var gotConn atomic.Bool
	trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { gotConn.Store(true) }}
	request = request.WithContext(httptrace.WithClientTrace(request.Context(), trace))
	request.GetBody = nil
	local := *client
	local.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := local.Do(request)
	if err != nil {
		return nil, &RequestError{Provider: name, SafeRetry: !gotConn.Load(), OutcomeUnknown: gotConn.Load(), Cause: err}
	}
	return response, nil
}
