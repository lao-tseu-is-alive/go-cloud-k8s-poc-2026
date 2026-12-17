package proposal

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1/goelandv1connect"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// ConnectServer exposes Service through the generated ProposalService contract.
type ConnectServer struct {
	service *Service
	authz   *rights.Authorizer
	log     *slog.Logger
	goelandv1connect.UnimplementedProposalServiceHandler
}

// NewConnectServer builds a ProposalService ConnectServer. A nil logger falls back to slog.Default.
func NewConnectServer(service *Service, authz *rights.Authorizer, log *slog.Logger) (*ConnectServer, error) {
	if service == nil {
		return nil, errors.New("proposal service is required")
	}
	if authz == nil {
		return nil, errors.New("proposal connect server: an authorizer is required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &ConnectServer{service: service, authz: authz, log: log}, nil
}

// ListCaseProposals returns the proposals of a case (READ on the case).
func (s *ConnectServer) ListCaseProposals(ctx context.Context, req *connect.Request[goelandv1.ListCaseProposalsRequest]) (*connect.Response[goelandv1.ListCaseProposalsResponse], error) {
	caseID, err := rpckit.ParseUUID(req.Msg.CaseId)
	if err != nil {
		return nil, err
	}
	if _, err := s.authz.Caller(ctx, rights.ScopeRead, caseID, rights.LevelRead); err != nil {
		return nil, err
	}
	list, err := s.service.ListCase(ctx, caseID, req.Msg.PendingOnly)
	if err != nil {
		return nil, s.mapError(err)
	}
	if err := s.hideUnreadable(ctx, list); err != nil {
		return nil, err
	}
	return connect.NewResponse(&goelandv1.ListCaseProposalsResponse{Proposals: DomainsToProto(list)}), nil
}

// ListMyProposals returns the pending proposals made for the caller.
func (s *ConnectServer) ListMyProposals(ctx context.Context, _ *connect.Request[goelandv1.ListMyProposalsRequest]) (*connect.Response[goelandv1.ListMyProposalsResponse], error) {
	viewer, err := s.authz.Reader(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.service.ListMine(ctx, viewer)
	if err != nil {
		return nil, s.mapError(err)
	}
	if err := s.hideUnreadable(ctx, list); err != nil {
		return nil, err
	}
	return connect.NewResponse(&goelandv1.ListMyProposalsResponse{Proposals: DomainsToProto(list)}), nil
}

// GetProposal returns one proposal (READ on its case).
func (s *ConnectServer) GetProposal(ctx context.Context, req *connect.Request[goelandv1.GetProposalRequest]) (*connect.Response[goelandv1.GetProposalResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeRead)
	if err != nil {
		return nil, err
	}
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	p, err := s.service.Get(ctx, id)
	if err != nil {
		return nil, s.mapError(err)
	}
	if err := s.authz.Require(ctx, user, p.CaseID, rights.LevelRead); err != nil {
		return nil, err
	}
	if err := s.hideUnreadable(ctx, []*Proposal{p}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&goelandv1.GetProposalResponse{Proposal: DomainToProto(p)}), nil
}

// ProposeTask records a task proposed by an agent.
func (s *ConnectServer) ProposeTask(ctx context.Context, req *connect.Request[goelandv1.ProposeTaskRequest]) (*connect.Response[goelandv1.ProposeTaskResponse], error) {
	m := req.Msg
	caseID, err := rpckit.ParseUUID(m.CaseId)
	if err != nil {
		return nil, err
	}
	t, err := TaskFromProto(m.Task)
	if err != nil {
		return nil, s.mapError(err)
	}
	p, err := s.propose(ctx, ProposeInput{CaseID: caseID, Content: Content{Task: t}, Rationale: m.Rationale, DeclaredModel: m.DeclaredModel})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&goelandv1.ProposeTaskResponse{Proposal: p}), nil
}

// ProposeRelationship records a link proposed by an agent.
func (s *ConnectServer) ProposeRelationship(ctx context.Context, req *connect.Request[goelandv1.ProposeRelationshipRequest]) (*connect.Response[goelandv1.ProposeRelationshipResponse], error) {
	m := req.Msg
	caseID, err := rpckit.ParseUUID(m.CaseId)
	if err != nil {
		return nil, err
	}
	r, err := RelationshipFromProto(m.Relationship)
	if err != nil {
		return nil, s.mapError(err)
	}
	p, err := s.propose(ctx, ProposeInput{CaseID: caseID, Content: Content{Relationship: r}, Rationale: m.Rationale, DeclaredModel: m.DeclaredModel})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&goelandv1.ProposeRelationshipResponse{Proposal: p}), nil
}

// ProposeCirculationAnswer records a circulation answer proposed by an agent.
func (s *ConnectServer) ProposeCirculationAnswer(ctx context.Context, req *connect.Request[goelandv1.ProposeCirculationAnswerRequest]) (*connect.Response[goelandv1.ProposeCirculationAnswerResponse], error) {
	m := req.Msg
	a, err := AnswerFromProto(m.RecipientId, m.Response, m.Text)
	if err != nil {
		return nil, err
	}
	p, err := s.propose(ctx, ProposeInput{Content: Content{Answer: a}, Rationale: m.Rationale, DeclaredModel: m.DeclaredModel})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&goelandv1.ProposeCirculationAnswerResponse{Proposal: p}), nil
}

// propose records a proposal for the caller and returns its wire form.
func (s *ConnectServer) propose(ctx context.Context, in ProposeInput) (*goelandv1.Proposal, error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	in.OperatorID = rights.OperatorID(user)
	p, _, err := s.service.Propose(ctx, in)
	if err != nil {
		return nil, s.mapError(err)
	}
	if err := s.hideUnreadable(ctx, []*Proposal{p}); err != nil {
		return nil, err
	}
	return DomainToProto(p), nil
}

// AcceptProposal runs a proposal's action as the caller.
func (s *ConnectServer) AcceptProposal(ctx context.Context, req *connect.Request[goelandv1.AcceptProposalRequest]) (*connect.Response[goelandv1.AcceptProposalResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	applied, err := ContentFromProto(req.Msg.Applied)
	if err != nil {
		return nil, s.mapError(err)
	}
	p, ev, err := s.service.Accept(ctx, AcceptInput{ID: id, Applied: applied, Note: req.Msg.Note, OperatorID: rights.OperatorID(user)})
	if err != nil {
		return nil, s.mapError(err)
	}
	if err := s.hideUnreadable(ctx, []*Proposal{p}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&goelandv1.AcceptProposalResponse{Proposal: DomainToProto(p), AcceptedEvent: core.DomainAuditEventToProto(ev)}), nil
}

// RejectProposal refuses a proposal with a reason.
func (s *ConnectServer) RejectProposal(ctx context.Context, req *connect.Request[goelandv1.RejectProposalRequest]) (*connect.Response[goelandv1.RejectProposalResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	p, ev, err := s.service.Reject(ctx, id, rights.OperatorID(user), req.Msg.Reason)
	if err != nil {
		return nil, s.mapError(err)
	}
	if err := s.hideUnreadable(ctx, []*Proposal{p}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&goelandv1.RejectProposalResponse{Proposal: DomainToProto(p), RejectedEvent: core.DomainAuditEventToProto(ev)}), nil
}

// hideUnreadable blanks the label of a link's other end the caller may not
// read (GLD-070): the proposal stays, its subject is not named.
func (s *ConnectServer) hideUnreadable(ctx context.Context, list []*Proposal) error {
	ids := make([]uuid.UUID, 0, len(list))
	for _, p := range list {
		if p.OtherSubject != nil {
			ids = append(ids, p.OtherSubject.ID)
		}
	}
	hidden, err := s.authz.Unreadable(ctx, ids)
	if err != nil {
		return err
	}
	for _, p := range list {
		if p.OtherSubject != nil && hidden[p.OtherSubject.ID] {
			blank := *p.OtherSubject
			blank.DisplayLabel, blank.BusinessRef, blank.BusinessRefNamespace = "", "", ""
			p.OtherSubject = &blank
		}
	}
	return nil
}

// mapError converts a domain error to a Connect error.
func (s *ConnectServer) mapError(err error) *connect.Error {
	return rpckit.ToConnectError(s.log, "proposal", err)
}
