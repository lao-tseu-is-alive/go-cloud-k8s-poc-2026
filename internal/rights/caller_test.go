package rights

import (
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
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
