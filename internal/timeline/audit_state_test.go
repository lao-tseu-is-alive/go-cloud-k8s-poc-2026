package timeline

import (
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/coretest"
)

// TestEntryStateCoversUpdate checks that TIMELINE_ENTRY_UPDATED can record every field an
// update changes (GLD-105).
func TestEntryStateCoversUpdate(t *testing.T) {
	coretest.AssertStateCovers(t, UpdateInput{}, entryEditState(&Entry{}),
		map[string]string{"Type": "entry_type"}, "OperatorID", "Reason")
}
