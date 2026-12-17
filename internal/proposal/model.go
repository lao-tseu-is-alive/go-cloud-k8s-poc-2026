package proposal

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/aiaction"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/circulation"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/task"
)

// Limits of the lists (a case holds few proposals; a user's pending ones are few).
const (
	// MaxCaseProposals bounds ListCase, newest first.
	MaxCaseProposals = 200
	// MaxMyProposals bounds ListMine, newest first.
	MaxMyProposals = 100
)

// TaskPayload is a proposed task (the content and assignee of task.CreateInput).
type TaskPayload struct {
	// TypeCode is the code of an active task type.
	TypeCode string `json:"task_type_code"`
	// Title is the task title.
	Title string `json:"title"`
	// Description details the work.
	Description string `json:"description,omitempty"`
	// DueAt is the optional deadline.
	DueAt *time.Time `json:"due_at,omitempty"`
	// AssigneeUserID assigns an internal user.
	AssigneeUserID *string `json:"assignee_user_id,omitempty"`
	// AssigneeOrgUnitID assigns a live org unit.
	AssigneeOrgUnitID *uuid.UUID `json:"assignee_org_unit_id,omitempty"`
}

// content returns the task content and assignee, normalized like a task's.
func (p TaskPayload) content() (task.Content, task.Assignee, error) {
	c, err := task.NormalizeContent(task.Content{TypeCode: p.TypeCode, Title: p.Title, Description: p.Description, DueAt: p.DueAt})
	return c, task.NormalizeAssignee(task.Assignee{UserID: p.AssigneeUserID, OrgUnitID: p.AssigneeOrgUnitID}), err
}

// RelationshipPayload is a proposed typed link; one end is the case.
type RelationshipPayload struct {
	// TypeCode is the code of an active relationship type.
	TypeCode string `json:"relationship_type_code"`
	// SourceID is the source end.
	SourceID uuid.UUID `json:"source_subject_id"`
	// TargetID is the target end.
	TargetID uuid.UUID `json:"target_subject_id"`
}

// other returns the end that is not the case, or an error when neither (or
// both) is the case.
func (p RelationshipPayload) other(caseID uuid.UUID) (uuid.UUID, error) {
	switch {
	case p.SourceID == caseID && p.TargetID != caseID:
		return p.TargetID, nil
	case p.TargetID == caseID && p.SourceID != caseID:
		return p.SourceID, nil
	default:
		return uuid.Nil, fmt.Errorf("%w: one end of the proposed link must be the case, the other another subject", apperr.ErrInvalidInput)
	}
}

// link returns the link to make as operatorID.
func (p RelationshipPayload) link(operatorID string) core.LinkInput {
	return core.LinkInput{SourceSubjectID: p.SourceID, TargetSubjectID: p.TargetID, RelationshipTypeCode: p.TypeCode, OperatorID: operatorID}
}

// AnswerPayload is a proposed answer of a circulation step.
type AnswerPayload struct {
	// RecipientID is the circulation recipient.
	RecipientID uuid.UUID `json:"recipient_id"`
	// Response is the proposed answer.
	Response circulation.Response `json:"response"`
	// Text details the answer.
	Text string `json:"text,omitempty"`
}

// respondInput returns the answer as operatorID, normalized like an answer.
func (p AnswerPayload) respondInput(operatorID string) (circulation.RespondInput, error) {
	return circulation.NormalizeResponse(circulation.RespondInput{RecipientID: p.RecipientID, Response: p.Response, Text: p.Text, OperatorID: operatorID})
}

// TimelineTrace names the timeline draft of a TIMELINE_ENTRY proposal.
type TimelineTrace struct {
	// EntryID is the timeline entry.
	EntryID string `json:"entry_id"`
	// EntryType is the entry type name.
	EntryType string `json:"entry_type,omitempty"`
	// Title is the entry title.
	Title string `json:"title,omitempty"`
}

// Content is the payload of a proposal; exactly the field of its kind is set.
type Content struct {
	// Task is a TASK proposal.
	Task *TaskPayload
	// Relationship is a RELATIONSHIP proposal.
	Relationship *RelationshipPayload
	// Answer is a CIRCULATION_ANSWER proposal.
	Answer *AnswerPayload
	// Timeline is the trace of a TIMELINE_ENTRY proposal.
	Timeline *TimelineTrace
}

// Kind returns the kind of the content, 0 when not exactly one field is set.
func (c Content) Kind() aiaction.Kind {
	kinds := make([]aiaction.Kind, 0, 1)
	if c.Task != nil {
		kinds = append(kinds, aiaction.KindTask)
	}
	if c.Relationship != nil {
		kinds = append(kinds, aiaction.KindRelationship)
	}
	if c.Answer != nil {
		kinds = append(kinds, aiaction.KindCirculationAnswer)
	}
	if c.Timeline != nil {
		kinds = append(kinds, aiaction.KindTimelineEntry)
	}
	if len(kinds) != 1 {
		return 0
	}
	return kinds[0]
}

// payload returns the set field, to be stored as JSON.
func (c Content) payload() any {
	switch c.Kind() {
	case aiaction.KindTask:
		return c.Task
	case aiaction.KindRelationship:
		return c.Relationship
	case aiaction.KindCirculationAnswer:
		return c.Answer
	case aiaction.KindTimelineEntry:
		return c.Timeline
	default:
		return nil
	}
}

// ToMap encodes the content as the JSON object stored in ai_action.
func (c Content) ToMap() (map[string]any, error) {
	payload := c.payload()
	if payload == nil {
		return nil, fmt.Errorf("%w: a proposal holds exactly one payload", apperr.ErrInvalidInput)
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode the proposal: %w", err)
	}
	out := map[string]any{}
	return out, json.Unmarshal(encoded, &out)
}

// ContentFromMap decodes a stored payload of the given kind.
func ContentFromMap(kind aiaction.Kind, m map[string]any) (Content, error) {
	if m == nil {
		return Content{}, nil
	}
	encoded, err := json.Marshal(m)
	if err != nil {
		return Content{}, fmt.Errorf("read the proposal: %w", err)
	}
	var c Content
	switch kind {
	case aiaction.KindTask:
		c.Task = &TaskPayload{}
		err = json.Unmarshal(encoded, c.Task)
	case aiaction.KindRelationship:
		c.Relationship = &RelationshipPayload{}
		err = json.Unmarshal(encoded, c.Relationship)
	case aiaction.KindCirculationAnswer:
		c.Answer = &AnswerPayload{}
		err = json.Unmarshal(encoded, c.Answer)
	case aiaction.KindTimelineEntry:
		c.Timeline = &TimelineTrace{}
		err = json.Unmarshal(encoded, c.Timeline)
	default:
		return Content{}, fmt.Errorf("%w: unknown proposal kind %d", apperr.ErrInvalidInput, kind)
	}
	if err != nil {
		return Content{}, fmt.Errorf("read the proposal: %w", err)
	}
	return c, nil
}

// ProposeInput is a proposal an agent makes.
type ProposeInput struct {
	// CaseID is the case (empty for an answer: its circulation's case).
	CaseID uuid.UUID
	// Content is the proposed payload.
	Content Content
	// Rationale explains the proposal to the person deciding.
	Rationale string
	// DeclaredModel is the model the agent says it is.
	DeclaredModel string
	// OperatorID is the user the agent acts for, set server-side.
	OperatorID string
}

// AcceptInput is a person's acceptance.
type AcceptInput struct {
	// ID is the proposal.
	ID uuid.UUID
	// Applied replaces the proposed payload when set (same kind).
	Applied *Content
	// Note is an optional remark kept with the decision.
	Note string
	// OperatorID is the person accepting, set server-side.
	OperatorID string
}

// Proposal is an ai_action row with what the lists show beside it.
type Proposal struct {
	*aiaction.Action
	// OtherSubject is the non-case end of a RELATIONSHIP proposal.
	OtherSubject *core.SubjectRef
	// StepLabel names the circulation and recipient of a CIRCULATION_ANSWER proposal.
	StepLabel string
}
