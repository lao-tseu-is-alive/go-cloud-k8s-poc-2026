package core

import (
	"bytes"
	"encoding/json"
)

// ChangedStates reduces the full states of a record before and after an
// update to the fields whose value changed, so a *_UPDATED audit event says
// what changed and from what (GLD-105). Values are compared by their JSON form,
// the form the audit stores. A field absent on one side and present on the
// other changed; it appears only on the side holding it. An update that
// changed nothing gives two empty maps.
func ChangedStates(before, after map[string]any) (map[string]any, map[string]any) {
	changedBefore, changedAfter := map[string]any{}, map[string]any{}
	for key, was := range before {
		now, kept := after[key]
		if !kept || !sameJSON(was, now) {
			changedBefore[key] = was
		}
	}
	for key, now := range after {
		was, existed := before[key]
		if !existed || !sameJSON(was, now) {
			changedAfter[key] = now
		}
	}
	return changedBefore, changedAfter
}

// sameJSON reports whether a and b encode to the same JSON; values that cannot
// be encoded are never the same, so they are recorded.
func sameJSON(a, b any) bool {
	encodedA, errA := json.Marshal(a)
	encodedB, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(encodedA, encodedB)
}
