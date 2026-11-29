package grpcserver

import (
	"context"
	"errors"
	"strings"

	"aigateway/internal/gatewayerr"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func toGRPCError(err error) error {
	if err == nil {
		return nil
	}

	var gatewayError *gatewayerr.Error

	if errors.As(err, &gatewayError) {
		switch gatewayError.Code {
		case gatewayerr.InvalidArgument:
			return withErrorDetails(codes.InvalidArgument, gatewayError.Message, gatewayError)

		case gatewayerr.NotFound:
			return withErrorDetails(codes.NotFound, gatewayError.Message, gatewayError)

		case gatewayerr.Unsupported:
			return withErrorDetails(codes.Unimplemented, gatewayError.Message, gatewayError)

		case gatewayerr.Internal:
			return withErrorDetails(codes.Internal, "internal gateway error", gatewayError)
		}
	}
	if errors.Is(err, context.Canceled) {
		return status.Error(codes.Canceled, "request canceled")
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, "request deadline exceeded")
	}
	return status.Error(codes.Unknown, "gateway request failed")
}

func withErrorDetails(code codes.Code, message string, source *gatewayerr.Error) error {
	st := status.New(code, message)

	info := &errdetails.ErrorInfo{
		Reason: strings.ToUpper(string(source.Code)),
		Domain: "aigateway",
	}
	if source.Field != "" && code != codes.Internal {
		info.Metadata = map[string]string{
			"field": source.Field,
		}
	}
	withInfo, err := st.WithDetails(info)
	if err != nil {
		return st.Err()
	}
	if code == codes.InvalidArgument && source.Field != "" {
		badRequest := &errdetails.BadRequest{
			FieldViolations: []*errdetails.BadRequest_FieldViolation{
				{
					Field:       source.Field,
					Description: message,
				},
			},
		}

		withFields, err := withInfo.WithDetails(badRequest)
		if err != nil {
			return withInfo.Err()
		}

		return withFields.Err()
	}

	return withInfo.Err()
}
