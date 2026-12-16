package actor

import (
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core/coretest"
)

// TestActorStateCoversUpdate checks that ACTOR_UPDATED can record every field
// an update changes (GLD-105); contacts and addresses are recorded as counts.
func TestActorStateCoversUpdate(t *testing.T) {
	coretest.AssertStateCovers(t, UpdateInput{}, actorState(&Actor{}),
		map[string]string{"CategoryCode": "organization_category_id", "CHRegisterRef": "ch_register_ref", "IsCHRegister": "is_ch_register"},
		"ReplaceContacts", "Contacts", "ReplaceAddresses", "Addresses", "OperatorID", "Reason")
}
