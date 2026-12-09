package core

import (
	"reflect"
	"testing"
	"time"
)

func TestChangedStates(t *testing.T) {
	day := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	before := map[string]any{"title": "A", "description": "same", "metadata": map[string]any{"k": 1}, "due_at": day, "gone": "x"}
	after := map[string]any{"title": "B", "description": "same", "metadata": map[string]any{"k": 1.0}, "due_at": day, "added": true}
	gotBefore, gotAfter := ChangedStates(before, after)
	wantBefore := map[string]any{"title": "A", "gone": "x"}
	wantAfter := map[string]any{"title": "B", "added": true}
	if !reflect.DeepEqual(gotBefore, wantBefore) || !reflect.DeepEqual(gotAfter, wantAfter) {
		t.Fatalf("ChangedStates = %v / %v, want %v / %v", gotBefore, gotAfter, wantBefore, wantAfter)
	}
	if b, a := ChangedStates(before, before); len(b) != 0 || len(a) != 0 {
		t.Fatalf("nothing changed: %v / %v", b, a)
	}
}
