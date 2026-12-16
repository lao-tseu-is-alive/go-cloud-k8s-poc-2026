package task

import (
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/coretest"
)

// TestTaskStateCoversUpdate checks that TASK_UPDATED can record every field an
// update changes (GLD-105).
func TestTaskStateCoversUpdate(t *testing.T) {
	coretest.AssertStateCovers(t, UpdateInput{}, taskEditState(&Task{}, ""),
		map[string]string{"TypeCode": "type"}, "OperatorID", "Reason")
}
