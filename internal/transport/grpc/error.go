package grpcserver

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"aigateway/internal/gatewayerr"
	"aigateway/internal/provider"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
)

func toGRPCError(err error) error {
	if err == nil {
		return nil
	}
	var requestErr *provider.RequestError
	if errors.As(err, &requestErr) && requestErr.OutcomeUnknown {
		return providerStatus(codes.Unknown, "generation outcome is unknown; repeating the request may cause another charge", "outcome_unknown", requestErr)
	}
	if errors.Is(err, context.Canceled) {
		return withErrorDetails(codes.Canceled, "request canceled", &gatewayerr.Error{Code: "canceled"})
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return withErrorDetails(codes.DeadlineExceeded, "request deadline exceeded", &gatewayerr.Error{Code: "deadline_exceeded"})
	}
	if requestErr != nil {
		code, reason, message := codes.DataLoss, "invalid_provider_response", "invalid provider response"
		switch {
		case requestErr.Status == 429:
			code, reason, message = codes.ResourceExhausted, "rate_limited", "provider rate limit"
		case requestErr.Status == 401 || requestErr.Status == 403:
			code, reason, message = codes.FailedPrecondition, "provider_access_denied", "provider access denied"
		case requestErr.Status == 402:
			code, reason, message = codes.ResourceExhausted, "provider_quota_exceeded", "provider quota exceeded"
		case requestErr.Status == 404:
			code, reason, message = codes.NotFound, "provider_model_not_found", "provider model or endpoint not found"
		case requestErr.Status == 400 || requestErr.Status == 422:
			code, reason, message = codes.InvalidArgument, "provider_rejected_request", "provider rejected request"
		case requestErr.Status >= 500 || requestErr.Status == 408 || requestErr.SafeRetry:
			code, reason, message = codes.Unavailable, "unavailable", "provider unavailable"
		case requestErr.Status >= 300 && requestErr.Status < 400:
			code, reason, message = codes.FailedPrecondition, "provider_redirect", "provider redirect is not allowed"
		case requestErr.Status >= 400:
			code, reason, message = codes.FailedPrecondition, "provider_rejected_request", "provider rejected request"
		}
		return providerStatus(code, message, reason, requestErr)
	}
	var finishErr *provider.FinishReasonError
	if errors.As(err, &finishErr) {
		reason := "invalid_provider_response"
		switch finishErr.Reason {
		case "length":
			reason = "generation_truncated"
		case "refusal", "content_filter":
			reason = "model_refusal"
		case "tool_calls", "function_call":
			reason = "unsupported_model_output"
		}
		return withErrorDetails(codes.FailedPrecondition, "generation did not finish normally", &gatewayerr.Error{Code: gatewayerr.Code(reason)})
	}
	var gatewayErr *gatewayerr.Error
	if errors.As(err, &gatewayErr) {
		switch gatewayErr.Code {
		case gatewayerr.InvalidArgument:
			return withErrorDetails(codes.InvalidArgument, gatewayErr.Message, gatewayErr)
		case gatewayerr.NotFound:
			return withErrorDetails(codes.NotFound, gatewayErr.Message, gatewayErr)
		case gatewayerr.Unsupported:
			return withErrorDetails(codes.Unimplemented, gatewayErr.Message, gatewayErr)
		}
	}
	return withErrorDetails(codes.Internal, "internal gateway error", &gatewayerr.Error{Code: gatewayerr.Internal})
}

func providerStatus(code codes.Code, message, reason string, source *provider.RequestError) error {
	info := &errdetails.ErrorInfo{Reason: strings.ToUpper(reason), Domain: "aigateway", Metadata: map[string]string{"provider": source.Provider, "safe_retry": strconv.FormatBool(source.SafeRetry && !source.OutcomeUnknown)}}
	if source.Status != 0 {
		info.Metadata["http_status"] = strconv.Itoa(source.Status)
	}
	st := status.New(code, message)
	if detailed, err := st.WithDetails(info); err == nil {
		st = detailed
	}
	if delay := provider.RetryAfter(source.RetryAfter, time.Now()); delay > 0 {
		if detailed, err := st.WithDetails(&errdetails.RetryInfo{RetryDelay: durationpb.New(delay)}); err == nil {
			st = detailed
		}
	}
	return st.Err()
}

func withErrorDetails(code codes.Code, message string, source *gatewayerr.Error) error {
	st := status.New(code, message)
	info := &errdetails.ErrorInfo{Reason: strings.ToUpper(string(source.Code)), Domain: "aigateway"}
	if source.Field != "" && code != codes.Internal {
		info.Metadata = map[string]string{"field": source.Field}
	}
	if detailed, err := st.WithDetails(info); err == nil {
		st = detailed
	}
	if code == codes.InvalidArgument && source.Field != "" {
		detail := &errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: source.Field, Description: message}}}
		if detailed, err := st.WithDetails(detail); err == nil {
			st = detailed
		}
	}
	return st.Err()
}
