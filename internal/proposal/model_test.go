package proposal

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/circulation"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
)

func TestContentRoundTrip(t *testing.T) {
	due := time.Date(2026, 12, 17, 16, 0, 0, 0, time.UTC)
	user, unit := "bruno", uuid.New()
	for name, c := range map[string]Content{
		"task":   {Task: &TaskPayload{TypeCode: "OTHER", Title: "Relancer", DueAt: &due, AssigneeUserID: &user}},
		"unit":   {Task: &TaskPayload{TypeCode: "OTHER", Title: "Relancer", AssigneeOrgUnitID: &unit}},
		"link":   {Relationship: &RelationshipPayload{TypeCode: "CASE_HAS_DOCUMENT", SourceID: uuid.New(), TargetID: uuid.New()}},
		"answer": {Answer: &AnswerPayload{RecipientID: uuid.New(), Response: circulation.ResponseFavorable, Text: "Favorable."}},
		"trace":  {Timeline: &TimelineTrace{EntryID: uuid.NewString(), EntryType: "COMMENT"}},
	} {
		stored, err := c.ToMap()
		if err != nil {
			t.Fatalf("%s: encode: %v", name, err)
		}
		back, err := ContentFromMap(c.Kind(), stored)
		if err != nil {
			t.Fatalf("%s: decode: %v", name, err)
		}
		again, _ := back.ToMap()
		if len(again) != len(stored) || back.Kind() != c.Kind() {
			t.Errorf("%s: round trip %v -> %v", name, stored, again)
		}
		if wire, err := ContentFromProto(ContentToProto(back)); c.Timeline == nil && (err != nil || wire.Kind() != c.Kind()) {
			t.Errorf("%s: wire round trip: %v", name, err)
		}
	}
	if _, err := (Content{}).ToMap(); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Errorf("an empty content: want ErrInvalidInput, got %v", err)
	}
	two := Content{Task: &TaskPayload{}, Answer: &AnswerPayload{}}
	if two.Kind() != 0 {
		t.Error("a content holding two payloads has no kind")
	}
}

func TestLinkOtherEnd(t *testing.T) {
	caseID, other := uuid.New(), uuid.New()
	for _, c := range []struct {
		link RelationshipPayload
		ok   bool
	}{
		{RelationshipPayload{SourceID: caseID, TargetID: other}, true},
		{RelationshipPayload{SourceID: other, TargetID: caseID}, true},
		{RelationshipPayload{SourceID: other, TargetID: other}, false},
		{RelationshipPayload{SourceID: caseID, TargetID: caseID}, false},
	} {
		got, err := c.link.other(caseID)
		if (err == nil) != c.ok || (c.ok && got != other) {
			t.Errorf("other(%+v) = %s, %v", c.link, got, err)
		}
	}
}

func TestOnlyAnAgentProposes(t *testing.T) {
	svc, err := NewService(stubRepo{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Propose(context.Background(), ProposeInput{}); !errors.Is(err, apperr.ErrPermissionDenied) {
		t.Fatalf("a person proposing: want ErrPermissionDenied, got %v", err)
	}
	if _, _, err := svc.Reject(context.Background(), uuid.New(), "bruno", "  "); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("a rejection without a reason: want ErrInvalidInput, got %v", err)
	}
}

// stubRepo is a Repository the rules above never reach.
type stubRepo struct{ Repository }
