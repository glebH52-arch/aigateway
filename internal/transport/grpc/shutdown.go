package grpcserver

import (
	"google.golang.org/grpc"
	"time"
)

func Shutdown(server *grpc.Server, timeout time.Duration) bool {
	done := make(chan struct{})
	go func() { server.GracefulStop(); close(done) }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		server.Stop()
		<-done
		return false
	}
}
