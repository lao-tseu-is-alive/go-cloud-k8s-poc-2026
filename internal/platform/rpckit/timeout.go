package rpckit

import (
	"context"
	"time"

	"connectrpc.com/connect"
)

// NewTimeoutInterceptor returns a Connect interceptor enforcing a hard per-RPC deadline.
func NewTimeoutInterceptor(d time.Duration) connect.Interceptor {
	return NewProcedureTimeoutInterceptor(d, nil)
}

// NewProcedureTimeoutInterceptor is NewTimeoutInterceptor with another deadline
// for the procedures named in others (e.g. "/goeland.v1.CoreService/GetSubjectRef").
func NewProcedureTimeoutInterceptor(d time.Duration, others map[string]time.Duration) connect.Interceptor {
	return connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			limit, ok := others[req.Spec().Procedure]
			if !ok {
				limit = d
			}
			ctx, cancel := context.WithTimeout(ctx, limit)
			defer cancel()
			return next(ctx, req)
		}
	})
}
