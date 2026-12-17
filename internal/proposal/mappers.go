package proposal

import (
	"fmt"

	"google.golang.org/protobuf/types/known/timestamppb"

	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/circulation"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
)

// DomainToProto maps a proposal to its wire form.
func DomainToProto(p *Proposal) *goelandv1.Proposal {
	if p == nil || p.Action == nil {
		return nil
	}
	out := &goelandv1.Proposal{
		Id: p.ID.String(), CaseId: p.CaseID.String(), CaseLabel: p.CaseLabel,
		Kind: goelandv1.ProposalKind(p.Kind), Status: goelandv1.ProposalStatus(p.Status),
		Channel: p.Channel, ClientName: p.ClientName, ClientVersion: p.ClientVersion, DeclaredModel: p.DeclaredModel,
		Rationale: p.Rationale, ProposedFor: p.ProposedFor, CreatedAt: timestamppb.New(p.CreatedAt),
		DecidedAt: rpckit.TimestampPtrOrNil(p.DecidedAt), DecisionReason: p.DecisionReason, StepLabel: p.StepLabel,
	}
	if proposed, err := ContentFromMap(p.Kind, p.Proposed); err == nil {
		out.Proposed = ContentToProto(proposed)
	}
	if applied, err := ContentFromMap(p.Kind, p.Applied); err == nil && p.Applied != nil {
		out.Applied = ContentToProto(applied)
	}
	if p.DecidedBy != nil {
		out.DecidedBy = *p.DecidedBy
	}
	if p.ResultID != nil {
		out.ResultId = p.ResultID.String()
	}
	if p.OtherSubject != nil {
		out.OtherSubject = core.DomainSubjectRefToProto(p.OtherSubject)
	}
	return out
}

// DomainsToProto maps a list of proposals.
func DomainsToProto(list []*Proposal) []*goelandv1.Proposal {
	out := make([]*goelandv1.Proposal, len(list))
	for i, p := range list {
		out[i] = DomainToProto(p)
	}
	return out
}

// ContentToProto maps a payload to its wire form.
func ContentToProto(c Content) *goelandv1.ProposalContent {
	switch {
	case c.Task != nil:
		t := c.Task
		wire := &goelandv1.TaskProposal{TaskTypeCode: t.TypeCode, Title: t.Title, Description: t.Description, DueAt: rpckit.TimestampPtrOrNil(t.DueAt)}
		if t.AssigneeUserID != nil {
			wire.AssigneeUserId = *t.AssigneeUserID
		}
		if t.AssigneeOrgUnitID != nil {
			wire.AssigneeOrgUnitId = t.AssigneeOrgUnitID.String()
		}
		return &goelandv1.ProposalContent{Content: &goelandv1.ProposalContent_Task{Task: wire}}
	case c.Relationship != nil:
		r := c.Relationship
		return &goelandv1.ProposalContent{Content: &goelandv1.ProposalContent_Relationship{Relationship: &goelandv1.RelationshipProposal{
			RelationshipTypeCode: r.TypeCode, SourceSubjectId: r.SourceID.String(), TargetSubjectId: r.TargetID.String(),
		}}}
	case c.Answer != nil:
		a := c.Answer
		return &goelandv1.ProposalContent{Content: &goelandv1.ProposalContent_CirculationAnswer{CirculationAnswer: &goelandv1.CirculationAnswerProposal{
			RecipientId: a.RecipientID.String(), Response: goelandv1.CirculationResponse(a.Response), Text: a.Text,
		}}}
	case c.Timeline != nil:
		t := c.Timeline
		return &goelandv1.ProposalContent{Content: &goelandv1.ProposalContent_TimelineEntry{TimelineEntry: &goelandv1.TimelineEntryTrace{
			EntryId: t.EntryID, EntryType: t.EntryType, Title: t.Title,
		}}}
	default:
		return nil
	}
}

// ContentFromProto reads a payload given on the wire; nil gives nil.
func ContentFromProto(in *goelandv1.ProposalContent) (*Content, error) {
	if in == nil || in.Content == nil {
		return nil, nil
	}
	switch v := in.Content.(type) {
	case *goelandv1.ProposalContent_Task:
		t, err := TaskFromProto(v.Task)
		return &Content{Task: t}, err
	case *goelandv1.ProposalContent_Relationship:
		r, err := RelationshipFromProto(v.Relationship)
		return &Content{Relationship: r}, err
	case *goelandv1.ProposalContent_CirculationAnswer:
		a, err := AnswerFromProto(v.CirculationAnswer.RecipientId, v.CirculationAnswer.Response, v.CirculationAnswer.Text)
		return &Content{Answer: a}, err
	default:
		return nil, fmt.Errorf("%w: a timeline draft is decided in the case timeline", apperr.ErrInvalidInput)
	}
}

// TaskFromProto reads a proposed task.
func TaskFromProto(in *goelandv1.TaskProposal) (*TaskPayload, error) {
	if in == nil {
		return nil, fmt.Errorf("%w: the task is required", apperr.ErrInvalidInput)
	}
	unit, err := rpckit.OptionalUUID(in.AssigneeOrgUnitId)
	if err != nil {
		return nil, err
	}
	out := &TaskPayload{TypeCode: in.TaskTypeCode, Title: in.Title, Description: in.Description,
		DueAt: rpckit.TimePtrFromProto(in.DueAt), AssigneeOrgUnitID: unit}
	if in.AssigneeUserId != "" {
		out.AssigneeUserID = &in.AssigneeUserId
	}
	return out, nil
}

// RelationshipFromProto reads a proposed link.
func RelationshipFromProto(in *goelandv1.RelationshipProposal) (*RelationshipPayload, error) {
	if in == nil {
		return nil, fmt.Errorf("%w: the link is required", apperr.ErrInvalidInput)
	}
	source, err := rpckit.ParseUUID(in.SourceSubjectId)
	if err != nil {
		return nil, err
	}
	target, err := rpckit.ParseUUID(in.TargetSubjectId)
	if err != nil {
		return nil, err
	}
	return &RelationshipPayload{TypeCode: in.RelationshipTypeCode, SourceID: source, TargetID: target}, nil
}

// AnswerFromProto reads a proposed circulation answer.
func AnswerFromProto(recipientID string, response goelandv1.CirculationResponse, text string) (*AnswerPayload, error) {
	id, err := rpckit.ParseUUID(recipientID)
	if err != nil {
		return nil, err
	}
	return &AnswerPayload{RecipientID: id, Response: circulation.Response(response), Text: text}, nil
}
