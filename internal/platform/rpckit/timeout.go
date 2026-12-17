package rpckit

import (
	"context"
	"time"

	"connectrpc.com/connect"
)

// NewTimeoutInterceptor returns a Connect interceptor enforcing a hard per-RPC deadline.
func NewTimeoutInterceptor(d time.Duration) connect.Interceptor {
	return connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			ctx, cancel := context.WithTimeout(ctx, d)
			defer cancel()
			return next(ctx, req)
		}
	})
}
