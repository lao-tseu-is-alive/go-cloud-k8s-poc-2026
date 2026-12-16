// Package requestid carries the per-request correlation id (X-Request-ID) from
// the HTTP edge down into the service and repository layers, so that it is
// stamped onto every audit_event without threading it through every function
// signature. The HTTP middleware that sets it is httpserver.RequestID.
package requestid

import "context"

// ctxKey is the context key of the request id.
type ctxKey struct{}

// NewContext returns a context carrying the given request id (ctx itself when
// id is empty).
func NewContext(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext returns the request id stored in ctx, or "" if none.
func FromContext(ctx context.Context) string {
	if id, ok := ctx.Value(ctxKey{}).(string); ok {
		return id
	}
	return ""
}
