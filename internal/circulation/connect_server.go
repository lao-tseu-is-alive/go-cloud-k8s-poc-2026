package circulation

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"connectrpc.com/connect"
	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1/goelandv1connect"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/task"
)

// ConnectServer exposes Service through the generated CirculationService contract.
type ConnectServer struct {
	service *Service
	authz   *rights.Authorizer
	log     *slog.Logger
	// now is the clock deciding whether a circulation is overdue.
	now func() time.Time
	goelandv1connect.UnimplementedCirculationServiceHandler
}

// NewConnectServer builds a CirculationService ConnectServer. A nil logger falls back to slog.Default.
func NewConnectServer(service *Service, authz *rights.Authorizer, log *slog.Logger) (*ConnectServer, error) {
	if service == nil {
		return nil, errors.New("circulation service is required")
	}
	if authz == nil {
		return nil, errors.New("circulation connect server: an authorizer is required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &ConnectServer{service: service, authz: authz, log: log, now: time.Now}, nil
}

// ListCaseCirculations returns the circulations of a case.
func (s *ConnectServer) ListCaseCirculations(ctx context.Context, req *connect.Request[goelandv1.ListCaseCirculationsRequest]) (*connect.Response[goelandv1.ListCaseCirculationsResponse], error) {
	caseID, err := rpckit.ParseUUID(req.Msg.CaseId)
	if err != nil {
		return nil, err
	}
	if _, err := s.authz.Caller(ctx, rights.ScopeRead, caseID, rights.LevelRead); err != nil {
		return nil, err
	}
	list, err := s.service.ListCase(ctx, caseID)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.ListCaseCirculationsResponse{Circulations: DomainsToProto(list, s.now())}), nil
}

// GetCirculation retrieves one circulation.
func (s *ConnectServer) GetCirculation(ctx context.Context, req *connect.Request[goelandv1.GetCirculationRequest]) (*connect.Response[goelandv1.GetCirculationResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeRead)
	if err != nil {
		return nil, err
	}
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	c, err := s.service.Get(ctx, id)
	if err != nil {
		return nil, s.mapError(err)
	}
	if err := s.authz.Require(ctx, user, c.CaseID, rights.LevelRead); err != nil {
		return nil, err
	}
	return connect.NewResponse(&goelandv1.GetCirculationResponse{Circulation: DomainToProto(c, s.now())}), nil
}

// CreateCirculation sends a case to recipients.
func (s *ConnectServer) CreateCirculation(ctx context.Context, req *connect.Request[goelandv1.CreateCirculationRequest]) (*connect.Response[goelandv1.CreateCirculationResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	caseID, err := rpckit.ParseUUID(m.CaseId)
	if err != nil {
		return nil, err
	}
	recipients, err := recipientsFromProto(m.Recipients)
	if err != nil {
		return nil, err
	}
	c, ev, err := s.service.Create(ctx, CreateInput{
		CaseID: caseID, Title: m.Title, Message: m.Message, DueAt: rpckit.TimePtrFromProto(m.DueAt),
		Recipients: recipients, OperatorID: rights.OperatorID(user),
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.CreateCirculationResponse{Circulation: DomainToProto(c, s.now()), CreatedEvent: core.DomainAuditEventToProto(ev)}), nil
}

// RespondToCirculation records the answer of a recipient.
func (s *ConnectServer) RespondToCirculation(ctx context.Context, req *connect.Request[goelandv1.RespondToCirculationRequest]) (*connect.Response[goelandv1.RespondToCirculationResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	id, err := rpckit.ParseUUID(req.Msg.RecipientId)
	if err != nil {
		return nil, err
	}
	c, ev, err := s.service.Respond(ctx, RespondInput{
		RecipientID: id, Response: Response(req.Msg.Response), Text: req.Msg.Text, OperatorID: rights.OperatorID(user),
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.RespondToCirculationResponse{Circulation: DomainToProto(c, s.now()), ResponseEvent: core.DomainAuditEventToProto(ev)}), nil
}

// CancelCirculation stops an open circulation.
func (s *ConnectServer) CancelCirculation(ctx context.Context, req *connect.Request[goelandv1.CancelCirculationRequest]) (*connect.Response[goelandv1.CancelCirculationResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	c, ev, err := s.service.Cancel(ctx, id, rights.OperatorID(user), req.Msg.Reason)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.CancelCirculationResponse{Circulation: DomainToProto(c, s.now()), CancelEvent: core.DomainAuditEventToProto(ev)}), nil
}

// recipientsFromProto converts the recipient inputs.
func recipientsFromProto(in []*goelandv1.CirculationRecipientInput) ([]RecipientInput, error) {
	out := make([]RecipientInput, 0, len(in))
	for _, rec := range in {
		unit, err := rpckit.OptionalUUID(rec.AssigneeOrgUnitId)
		if err != nil {
			return nil, err
		}
		a := task.Assignee{OrgUnitID: unit}
		if rec.AssigneeUserId != "" {
			userID := rec.AssigneeUserId
			a.UserID = &userID
		}
		out = append(out, RecipientInput{Step: rec.Step, Assignee: a})
	}
	return out, nil
}

// mapError converts domain errors to Connect status codes, logging unexpected ones.
func (s *ConnectServer) mapError(err error) *connect.Error {
	return rpckit.ToConnectError(s.log, "circulation", err)
}
