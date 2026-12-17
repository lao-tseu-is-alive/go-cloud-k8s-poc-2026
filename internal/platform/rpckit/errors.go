package rpckit

import (
	"errors"
	"log/slog"

	"connectrpc.com/connect"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
)

// MapError converts a sentinel error of apperr (wrapped or not) to its Connect
// status code. Any other error gives nil: the caller logs it and answers a
// generic internal error (ToConnectError).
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

// ToConnectError maps a domain error to its Connect status (see MapError). An
// unexpected error is logged with its domain and hidden behind a generic
// Internal error so no internal detail leaks to clients.
func ToConnectError(log *slog.Logger, domain string, err error) *connect.Error {
	if mapped := MapError(err); mapped != nil {
		return mapped
	}
	log.Error(domain+" request failed", "error", err)
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}
