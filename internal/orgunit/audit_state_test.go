package orgunit

import (
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/coretest"
)

// TestUnitStateCoversUpdate checks that ORG_UNIT_UPDATED can record every field an
// update changes (GLD-105).
func TestUnitStateCoversUpdate(t *testing.T) {
	coretest.AssertStateCovers(t, Input{}, unitState(&OrgUnit{}, ""),
		map[string]string{"TypeCode": "type"}, "OperatorID", "Reason")
}
