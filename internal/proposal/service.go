package proposal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/aiaction"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/agentctx"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// Repository is the storage of proposals.
type Repository interface {
	ListCase(ctx context.Context, caseID uuid.UUID, pendingOnly bool) ([]*Proposal, error)
	ListMine(ctx context.Context, viewer rights.Viewer) ([]*Proposal, error)
	Get(ctx context.Context, id uuid.UUID) (*Proposal, error)
	Propose(ctx context.Context, in ProposeInput) (*Proposal, *core.AuditEvent, error)
	Accept(ctx context.Context, in AcceptInput) (*Proposal, *core.AuditEvent, error)
	Reject(ctx context.Context, id uuid.UUID, operatorID, reason string) (*Proposal, *core.AuditEvent, error)
}

// Service holds the proposal rules that need no database.
type Service struct {
	repo Repository
	log  *slog.Logger
}

// NewService builds the proposal service. A nil logger falls back to slog.Default.
func NewService(repo Repository, log *slog.Logger) (*Service, error) {
	if repo == nil {
		return nil, errors.New("proposal repository is required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, log: log}, nil
}

// ListCase returns the proposals of a case, newest first.
func (s *Service) ListCase(ctx context.Context, caseID uuid.UUID, pendingOnly bool) ([]*Proposal, error) {
	return s.repo.ListCase(ctx, caseID, pendingOnly)
}

// ListMine returns the pending proposals made for the viewer.
func (s *Service) ListMine(ctx context.Context, viewer rights.Viewer) ([]*Proposal, error) {
	return s.repo.ListMine(ctx, viewer)
}

// Get loads one proposal.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*Proposal, error) {
	return s.repo.Get(ctx, id)
}

// Propose records an agent's proposal (apperr.ErrPermissionDenied for a person).
func (s *Service) Propose(ctx context.Context, in ProposeInput) (*Proposal, *core.AuditEvent, error) {
	if agentctx.Origin(ctx) == "" {
		return nil, nil, fmt.Errorf("%w: only an agent makes proposals", apperr.ErrPermissionDenied)
	}
	in.Rationale = strings.TrimSpace(in.Rationale)
	in.DeclaredModel = strings.TrimSpace(in.DeclaredModel)
	if utf8.RuneCountInString(in.Rationale) > aiaction.MaxRationaleLength {
		return nil, nil, fmt.Errorf("%w: the rationale exceeds %d characters", apperr.ErrInvalidInput, aiaction.MaxRationaleLength)
	}
	p, ev, err := s.repo.Propose(ctx, in)
	if err != nil {
		return nil, nil, fmt.Errorf("propose: %w", err)
	}
	s.log.Info("recorded AI proposal", "proposal_id", p.ID, "case_id", p.CaseID, "kind", p.Kind.String())
	return p, ev, nil
}

// Accept runs a proposal's action as the operator and records the decision.
func (s *Service) Accept(ctx context.Context, in AcceptInput) (*Proposal, *core.AuditEvent, error) {
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > aiaction.MaxDecisionReasonLength {
		return nil, nil, fmt.Errorf("%w: the note exceeds %d characters", apperr.ErrInvalidInput, aiaction.MaxDecisionReasonLength)
	}
	p, ev, err := s.repo.Accept(ctx, in)
	if err != nil {
		return nil, nil, fmt.Errorf("accept proposal: %w", err)
	}
	s.log.Info("accepted AI proposal", "proposal_id", p.ID, "case_id", p.CaseID, "kind", p.Kind.String())
	return p, ev, nil
}

// Reject refuses a proposal; a reason is required.
func (s *Service) Reject(ctx context.Context, id uuid.UUID, operatorID, reason string) (*Proposal, *core.AuditEvent, error) {
	reason = strings.TrimSpace(reason)
	switch {
	case reason == "":
		return nil, nil, fmt.Errorf("%w: a rejection needs a reason", apperr.ErrInvalidInput)
	case utf8.RuneCountInString(reason) > aiaction.MaxDecisionReasonLength:
		return nil, nil, fmt.Errorf("%w: the reason exceeds %d characters", apperr.ErrInvalidInput, aiaction.MaxDecisionReasonLength)
	}
	p, ev, err := s.repo.Reject(ctx, id, operatorID, reason)
	if err != nil {
		return nil, nil, fmt.Errorf("reject proposal: %w", err)
	}
	s.log.Info("rejected AI proposal", "proposal_id", p.ID, "case_id", p.CaseID)
	return p, ev, nil
}
