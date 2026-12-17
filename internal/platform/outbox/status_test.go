package outbox

import (
	"slices"
	"testing"
)

func TestMergeConsumers(t *testing.T) {
	got := mergeConsumers([]string{"notification", "log"}, []ConsumerStatus{{Name: "gone", Failed: 2}, {Name: "log", Failed: 3}})
	want := []ConsumerStatus{{Name: "notification"}, {Name: "log", Failed: 3}, {Name: "gone", Failed: 2}}
	if !slices.Equal(got, want) {
		t.Fatalf("mergeConsumers = %v, want %v", got, want)
	}
}
