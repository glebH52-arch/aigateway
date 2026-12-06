package grpcserver

import (
	aiv1 "aigateway/api/gen/ai/v1"
	"aigateway/internal/service"
	"context"
	"google.golang.org/grpc/status"
	"log"
)

type Server struct {
	aiv1.UnimplementedAIGatewayServiceServer
	gateway *service.Service
}

func New(gateway *service.Service) *Server {
	return &Server{
		gateway: gateway,
	}
}

func (s *Server) ListModels(ctx context.Context, _ *aiv1.ListModelRequest) (*aiv1.ListModelResponse, error) {
	result, err := s.gateway.ListModels(ctx)
	if err != nil {
		log.Printf("ListModels failed: %v", err)
		return nil, toGRPCError(err)
	}
	response := aiv1.ListModelResponse{}
	response.Models = make([]*aiv1.ModelInfo, 0, len(result.Models))

	for _, m := range result.Models {
		toProro := toProtoModelInfo(m)
		response.Models = append(response.Models, toProro)
	}
	return &response, nil
}

func (s *Server) Generate(ctx context.Context, source *aiv1.GenerateRequest) (*aiv1.GenerateResponse, error) {
	request, err := fromProtoGenerateRequest(source)
	if err != nil {
		return nil, toGRPCError(err)
	}
	result, err := s.gateway.Generate(ctx, *request)
	if err != nil {
		st := status.Convert(toGRPCError(err))
		if result.Usage != nil || result.Cost != nil || result.RawText != "" {
			if detailed, detailErr := st.WithDetails(toProtoGenerateResponse(result)); detailErr == nil {
				st = detailed
			}
		}
		return nil, st.Err()
	}
	return toProtoGenerateResponse(result), nil
}
