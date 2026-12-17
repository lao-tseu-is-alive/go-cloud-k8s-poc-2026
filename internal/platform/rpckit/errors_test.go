package rpckit

import (
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
)

func TestMapError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want connect.Code
	}{
		{"invalid", apperr.ErrInvalidInput, connect.CodeInvalidArgument},
		{"not found", apperr.ErrNotFound, connect.CodeNotFound},
		{"unauthenticated", apperr.ErrUnauthenticated, connect.CodeUnauthenticated},
		{"conflict", apperr.ErrConflict, connect.CodeAlreadyExists},
		{"kind mismatch", apperr.ErrKindMismatch, connect.CodeFailedPrecondition},
		{"locked", apperr.ErrLocked, connect.CodeFailedPrecondition},
		{"deleted", apperr.ErrDeleted, connect.CodeFailedPrecondition},
		{"invalid state", apperr.ErrInvalidState, connect.CodeFailedPrecondition},
		{"permission denied", apperr.ErrPermissionDenied, connect.CodePermissionDenied},
		{"resource exhausted", apperr.ErrResourceExhausted, connect.CodeResourceExhausted},
		{"stale version", apperr.ErrStaleVersion, connect.CodeAborted},
		{"wrapped", fmt.Errorf("case %s: %w", "x", apperr.ErrNotFound), connect.CodeNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mapped := MapError(tt.err)
			if mapped == nil {
				t.Fatalf("MapError(%v) = nil, want code %v", tt.err, tt.want)
			}
			if connect.CodeOf(mapped) != tt.want {
				t.Fatalf("MapError(%v) code = %v, want %v", tt.err, connect.CodeOf(mapped), tt.want)
			}
		})
	}
	// An unknown error maps to nil, so the caller logs it and answers Internal.
	if MapError(errors.New("boom")) != nil {
		t.Fatalf("MapError(unknown) should return nil so the caller logs + returns internal")
	}
}
