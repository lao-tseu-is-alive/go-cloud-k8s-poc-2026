package core

import (
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/requestid"
)

func TestOperatorID(t *testing.T) {
	// The operator is ALWAYS the authenticated principal — never a client-supplied
	// value — so audit attribution cannot be forged.
	user := &authadapter.AuthenticatedUser{AppUserID: 42}
	if got := OperatorID(user); got != "42" {
		t.Fatalf("OperatorID(user 42) = %q, want \"42\"", got)
	}
	if got := OperatorID(nil); got != "" {
		t.Fatalf("OperatorID(nil) = %q, want \"\"", got)
	}
}

func TestRequestIDContextRoundTrip(t *testing.T) {
	ctx := requestid.NewContext(t.Context(), "req-123")
	if got := requestid.FromContext(ctx); got != "req-123" {
		t.Fatalf("requestid.FromContext = %q, want req-123", got)
	}
	// Empty id must not be stored.
	if got := requestid.FromContext(requestid.NewContext(t.Context(), "")); got != "" {
		t.Fatalf("empty request id should not round-trip, got %q", got)
	}
}
