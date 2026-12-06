package grpcserver

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"
)

type waitingHealth struct {
	grpc_health_v1.UnimplementedHealthServer
	started chan struct{}
	release chan struct{}
}

func (h *waitingHealth) Check(ctx context.Context, _ *grpc_health_v1.HealthCheckRequest) (*grpc_health_v1.HealthCheckResponse, error) {
	close(h.started)
	select {
	case <-h.release:
		return &grpc_health_v1.HealthCheckResponse{}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestShutdownActiveRPC(t *testing.T) {
	for _, force := range []bool{false, true} {
		t.Run(map[bool]string{false: "graceful", true: "forced"}[force], func(t *testing.T) {
			listener := bufconn.Listen(1024 * 1024)
			server := grpc.NewServer()
			h := &waitingHealth{started: make(chan struct{}), release: make(chan struct{})}
			grpc_health_v1.RegisterHealthServer(server, h)
			go server.Serve(listener)
			conn, err := grpc.NewClient("passthrough:///local", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			defer server.Stop()
			defer listener.Close()
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			rpcDone := make(chan error, 1)
			go func() {
				_, err := grpc_health_v1.NewHealthClient(conn).Check(ctx, &grpc_health_v1.HealthCheckRequest{})
				rpcDone <- err
			}()
			select {
			case <-h.started:
			case <-ctx.Done():
				t.Fatal("RPC did not start")
			}
			if force {
				if Shutdown(server, 10*time.Millisecond) {
					t.Fatal("expected forced stop")
				}
				if err := <-rpcDone; err == nil {
					t.Fatal("expected canceled RPC")
				}
			} else {
				done := make(chan bool, 1)
				go func() { done <- Shutdown(server, time.Second) }()
				close(h.release)
				if err := <-rpcDone; err != nil {
					t.Fatal(err)
				}
				if !<-done {
					t.Fatal("expected graceful stop")
				}
			}
		})
	}
}
