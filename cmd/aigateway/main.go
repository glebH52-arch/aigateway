package main

import (
	aiv1 "aigateway/api/gen/ai/v1"
	"aigateway/internal/config"
	"aigateway/internal/provider"
	"aigateway/internal/provider/openrouter"
	"aigateway/internal/provider/polza"
	routerai "aigateway/internal/provider/routerAI"
	"aigateway/internal/service"
	grpcserver "aigateway/internal/transport/grpc"
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	client := &http.Client{
		Timeout: cfg.RequestTimeout,
	}
	defer client.CloseIdleConnections()

	adapters := make([]provider.Provider, 0, len(cfg.Providers))

	for _, p := range cfg.Providers {
		switch p.Name {
		case "openrouter":
			adapter := openrouter.New(client, p.APIKey, p.BaseURL)
			adapters = append(adapters, adapter)
		case "polza":
			adapter := polza.New(client, p.APIKey, p.BaseURL)
			adapters = append(adapters, adapter)
		case "routerai":
			adapter := routerai.New(client, p.APIKey, p.BaseURL)
			adapters = append(adapters, adapter)
		}
	}
	gateway, err := service.New(adapters...)
	if err != nil {
		return err
	}

	gateway.SetRetry(provider.RetryConfig{Attempts: cfg.RetryAttempts, BaseDelay: cfg.RetryBaseDelay, MaxDelay: cfg.RetryMaxDelay})
	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(grpcserver.Timeout(cfg.RequestTimeout)))
	defer grpcServer.Stop()
	handler := grpcserver.New(gateway)

	aiv1.RegisterAIGatewayServiceServer(grpcServer, handler)
	healthServer := health.NewServer()
	grpc_health_v1.RegisterHealthServer(grpcServer, healthServer)
	listener, err := net.Listen("tcp", cfg.GRPCAddress)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.GRPCAddress, err)
	}
	defer listener.Close()

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	serveErr := make(chan error, 1)

	go func() {
		serveErr <- grpcServer.Serve(listener)
	}()

	log.Printf("gRPC server listening on %s", listener.Addr())

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		log.Print("shutting down gRPC server")
	}
	healthServer.Shutdown()
	if grpcserver.Shutdown(grpcServer, cfg.ShutdownTimeout) {
		log.Print("gRPC server stopped gracefully")
	} else {
		log.Print("shutdown timeout reached, forced stop")
	}

	return nil
}
