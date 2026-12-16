package access

import (
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/coretest"
)

// TestGroupStateCoversUpdate checks that GROUP_UPDATED can record every field an
// update changes (GLD-105).
func TestGroupStateCoversUpdate(t *testing.T) {
	coretest.AssertStateCovers(t, GroupInput{}, groupState(&Group{}), nil, "OperatorID", "Reason")
}
