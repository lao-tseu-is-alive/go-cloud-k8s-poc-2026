package core

import (
	"testing"

	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// TestAccessSourceToProtoCoversEverySource keeps every rule behind a level,
// the portal requester included, visible in the access log instead of
// UNSPECIFIED.
func TestAccessSourceToProtoCoversEverySource(t *testing.T) {
	sources := []rights.AccessSource{
		rights.SourcePersonal, rights.SourceGroup, rights.SourceOrgUnit,
		rights.SourceRole, rights.SourceBaseline, rights.SourceRequester,
	}
	seen := map[goelandv1.AccessSource]bool{}
	for _, s := range sources {
		got := AccessSourceToProto(s)
		if got == goelandv1.AccessSource_ACCESS_SOURCE_UNSPECIFIED || seen[got] {
			t.Fatalf("AccessSourceToProto(%q) = %v, want a distinct value", s, got)
		}
		seen[got] = true
	}
	if len(seen) != len(goelandv1.AccessSource_name)-1 {
		t.Fatalf("%d sources mapped, the proto has %d besides UNSPECIFIED", len(seen), len(goelandv1.AccessSource_name)-1)
	}
	if got := AccessSourceToProto("UNKNOWN"); got != goelandv1.AccessSource_ACCESS_SOURCE_UNSPECIFIED {
		t.Fatalf("an unknown source maps to %v, want UNSPECIFIED", got)
	}
}
