package core

import (
	"context"
	"errors"
	"strconv"
	"time"

	"connectrpc.com/connect"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
)

const (
	// ScopeRead is the OAuth scope required for read-only Goéland operations.
	ScopeRead = "goeland:read"
	// ScopeWrite is the OAuth scope required for mutating Goéland operations.
	ScopeWrite = "goeland:write"
)

// RequireCaller extracts the authenticated user from context and verifies the required scope.
func RequireCaller(ctx context.Context, scope string) (*authadapter.AuthenticatedUser, error) {
	user, err := authadapter.RequireUser(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeUnauthenticated, err)
	}
	if !user.HasScope(scope) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("required scope is missing"))
	}
	return user, nil
}

// OperatorID returns the identity of the *operator* — the authenticated system
// user (employee) performing the mutation — to record for audit and ownership.
//
// It is ALWAYS derived from the authenticated principal and is never taken from
// the request, so a caller cannot forge who performed an operation. This is a
// distinct concept from a domain ACTOR (an external person/organization, e.g. a
// document's author): domain actors are never authenticated and are recorded as
// ACTOR subjects linked by typed relationships (DOCUMENT_AUTHORED_BY_ACTOR, ...),
// not through this operator identity.
func OperatorID(user *authadapter.AuthenticatedUser) string {
	if user != nil {
		return strconv.FormatInt(user.AppUserID, 10)
	}
	return ""
}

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

// MapError converts domain errors to Connect status codes. Unexpected errors are
// logged by the caller and surfaced as a generic internal error.
func MapError(err error) *connect.Error {
	switch {
	case errors.Is(err, apperr.ErrInvalidInput):
		return connect.NewError(connect.CodeInvalidArgument, err)
	case errors.Is(err, apperr.ErrNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, apperr.ErrUnauthenticated):
		return connect.NewError(connect.CodeUnauthenticated, err)
	case errors.Is(err, apperr.ErrConflict):
		return connect.NewError(connect.CodeAlreadyExists, err)
	case errors.Is(err, apperr.ErrKindMismatch):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	case errors.Is(err, apperr.ErrLocked):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	case errors.Is(err, apperr.ErrDeleted):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	case errors.Is(err, apperr.ErrInvalidState):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	case errors.Is(err, apperr.ErrPermissionDenied):
		return connect.NewError(connect.CodePermissionDenied, err)
	case errors.Is(err, apperr.ErrResourceExhausted):
		return connect.NewError(connect.CodeResourceExhausted, err)
	case errors.Is(err, apperr.ErrStaleVersion):
		return connect.NewError(connect.CodeAborted, err)
	default:
		return nil
	}
}
