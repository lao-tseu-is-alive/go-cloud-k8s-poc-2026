package rpckit

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"
)

// TestTimeoutInterceptor covers the common deadline and the one of a named procedure.
func TestTimeoutInterceptor(t *testing.T) {
	left := func(interceptor connect.Interceptor) time.Duration {
		var got time.Duration
		_, err := interceptor.WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
			deadline, ok := ctx.Deadline()
			if !ok {
				t.Error("no deadline")
			}
			got = time.Until(deadline)
			return nil, nil
		})(context.Background(), connect.NewRequest(&struct{}{}))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := left(NewTimeoutInterceptor(time.Minute)); got > time.Minute || got < 50*time.Second {
		t.Errorf("common deadline: %v", got)
	}
	// A request built by hand has an empty procedure.
	if got := left(NewProcedureTimeoutInterceptor(time.Minute, map[string]time.Duration{"": time.Hour})); got < 50*time.Minute {
		t.Errorf("deadline of a named procedure: %v", got)
	}
	if got := left(NewProcedureTimeoutInterceptor(time.Minute, map[string]time.Duration{"/other": time.Hour})); got > time.Minute {
		t.Errorf("another procedure keeps the common deadline: %v", got)
	}
}
