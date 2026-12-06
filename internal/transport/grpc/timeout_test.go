package grpcserver

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestTimeout(t *testing.T) {
	for _, earlier := range []bool{false, true} {
		ctx := context.Background()
		if earlier {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, time.Millisecond)
			defer cancel()
		}
		start := time.Now()
		parentDeadline, _ := ctx.Deadline()
		_, err := Timeout(20*time.Millisecond)(ctx, nil, nil, func(ctx context.Context, req any) (any, error) {
			if earlier {
				if deadline, _ := ctx.Deadline(); !deadline.Equal(parentDeadline) {
					t.Error("client deadline extended")
				}
			}
			<-ctx.Done()
			return nil, ctx.Err()
		})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
		if time.Since(start) > time.Second {
			t.Fatal("timeout not applied")
		}
	}
}
