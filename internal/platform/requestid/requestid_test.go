package requestid

import "testing"

func TestRequestIDContextRoundTrip(t *testing.T) {
	ctx := NewContext(t.Context(), "req-123")
	if got := FromContext(ctx); got != "req-123" {
		t.Fatalf("FromContext = %q, want req-123", got)
	}
	// Empty id must not be stored.
	if got := FromContext(NewContext(t.Context(), "")); got != "" {
		t.Fatalf("empty request id should not round-trip, got %q", got)
	}
}
