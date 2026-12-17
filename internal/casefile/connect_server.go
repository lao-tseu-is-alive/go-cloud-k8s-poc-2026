package casefile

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
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// ConnectServer exposes Service through the generated CaseService contract.
type ConnectServer struct {
	service *Service
	authz   *rights.Authorizer
	log     *slog.Logger
	goelandv1connect.UnimplementedCaseServiceHandler
}

// NewConnectServer builds a CaseService ConnectServer. A nil logger falls back to slog.Default.
func NewConnectServer(service *Service, authz *rights.Authorizer, log *slog.Logger) (*ConnectServer, error) {
	if service == nil {
		return nil, errors.New("case service is required")
	}
	if authz == nil {
		return nil, errors.New("case connect server: an authorizer is required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &ConnectServer{service: service, authz: authz, log: log}, nil
}

// CreateCase opens a new case.
func (s *ConnectServer) CreateCase(ctx context.Context, req *connect.Request[goelandv1.CreateCaseRequest]) (*connect.Response[goelandv1.CreateCaseResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	in := CreateInput{
		CaseTypeCode: msg.CaseTypeCode,
		Title:        msg.Title,
		Description:  msg.Description,
		Metadata:     rpckit.StructToMap(msg.Metadata),
		BusinessRef:  core.BusinessRefRequestFromProto(msg.BusinessRef),
		OperatorID:   rights.OperatorID(user),
	}
	if err := core.ApplyInitialGovernance(&in.Governance, msg.InitialGovernance); err != nil {
		return nil, err
	}
	c, ev, err := s.service.Create(ctx, in)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.CreateCaseResponse{Case: DomainToProto(c), CreatedEvent: core.DomainAuditEventToProto(ev)}), nil
}

// GetCase retrieves a case with optional relationships (both directions) and audit.
func (s *ConnectServer) GetCase(ctx context.Context, req *connect.Request[goelandv1.GetCaseRequest]) (*connect.Response[goelandv1.GetCaseResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	user, _, err := s.authz.AuditedRead(ctx, id)
	if err != nil {
		return nil, err
	}
	c, err := s.service.Get(ctx, id)
	if err != nil {
		return nil, s.mapError(err)
	}
	resp := &goelandv1.GetCaseResponse{Case: DomainToProto(c)}
	if req.Msg.IncludeRelationships {
		viewer, err := s.authz.ViewerOf(ctx, user)
		if err != nil {
			return nil, err
		}
		rels, err := s.service.Relationships(ctx, id, viewer)
		if err != nil {
			return nil, s.mapError(err)
		}
		resp.Relationships = core.DomainRelationshipsToProto(rels)
	}
	if req.Msg.IncludeAudit {
		audit, err := s.service.RecentAudit(ctx, id)
		if err != nil {
			return nil, s.mapError(err)
		}
		resp.RecentAudit = core.DomainAuditEventsToProto(audit)
	}
	return connect.NewResponse(resp), nil
}

// UpdateCase replaces the editable metadata of a case.
func (s *ConnectServer) UpdateCase(ctx context.Context, req *connect.Request[goelandv1.UpdateCaseRequest]) (*connect.Response[goelandv1.UpdateCaseResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	user, err := s.authz.Caller(ctx, rights.ScopeWrite, id, rights.LevelManage)
	if err != nil {
		return nil, err
	}
	c, ev, err := s.service.Update(ctx, id, UpdateInput{
		Title:           req.Msg.Title,
		Description:     req.Msg.Description,
		Metadata:        rpckit.StructToMap(req.Msg.Metadata),
		OperatorID:      rights.OperatorID(user),
		Reason:          req.Msg.Reason,
		ExpectedVersion: req.Msg.ExpectedVersion,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.UpdateCaseResponse{Case: DomainToProto(c), UpdateEvent: core.DomainAuditEventToProto(ev)}), nil
}

// TransitionCase moves a case to another status.
func (s *ConnectServer) TransitionCase(ctx context.Context, req *connect.Request[goelandv1.TransitionCaseRequest]) (*connect.Response[goelandv1.TransitionCaseResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	user, err := s.authz.Caller(ctx, rights.ScopeWrite, id, rights.LevelManage)
	if err != nil {
		return nil, err
	}
	c, ev, err := s.service.Transition(ctx, id, TransitionInput{
		Target:     Status(req.Msg.TargetStatus),
		OperatorID: rights.OperatorID(user),
		Reason:     req.Msg.Reason,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.TransitionCaseResponse{Case: DomainToProto(c), TransitionEvent: core.DomainAuditEventToProto(ev)}), nil
}

// SearchCases runs the filtered case search.
func (s *ConnectServer) SearchCases(ctx context.Context, req *connect.Request[goelandv1.SearchCasesRequest]) (*connect.Response[goelandv1.SearchCasesResponse], error) {
	viewer, err := s.authz.Reader(ctx)
	if err != nil {
		return nil, err
	}
	offset, err := sqlkit.ParsePageToken(req.Msg.PageToken)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	opened, err := sqlkit.ParseDateRange(req.Msg.OpenedFrom, req.Msg.OpenedTo)
	if err != nil {
		return nil, s.mapError(err)
	}
	record, err := core.ParseRecordFilter(req.Msg.CreatedFrom, req.Msg.CreatedTo, req.Msg.CreatedBy)
	if err != nil {
		return nil, s.mapError(err)
	}
	orderBy := record.MyActivityRequest(req.Msg.MyActivity, viewer.UserID, req.Msg.OrderBy)
	result, err := s.service.Search(ctx, SearchFilter{
		OrderBy:        orderBy,
		Viewer:         viewer,
		Query:          req.Msg.Query,
		CaseTypeCode:   req.Msg.CaseTypeCode,
		Status:         Status(req.Msg.Status),
		IncludeDeleted: req.Msg.IncludeDeleted,
		Opened:         opened,
		Record:         record,
		Limit:          int(req.Msg.PageSize),
		Offset:         offset,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	ids := make([]uuid.UUID, len(result.Cases))
	for i, item := range result.Cases {
		ids[i] = item.ID
	}
	activity, err := s.authz.MyActivity(ctx, req.Msg.MyActivity, viewer, ids)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&goelandv1.SearchCasesResponse{
		Cases:           DomainsToProto(result.Cases),
		NextPageToken:   sqlkit.NextPageToken(offset, len(result.Cases), result.TotalSize),
		TotalSize:       result.TotalSize,
		TotalSizeCapped: result.TotalCapped,
		MyActivity:      activity,
	}), nil
}

// DeleteCase logically deletes a case.
func (s *ConnectServer) DeleteCase(ctx context.Context, req *connect.Request[goelandv1.DeleteCaseRequest]) (*connect.Response[goelandv1.DeleteCaseResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	user, err := s.authz.Caller(ctx, rights.ScopeWrite, id, rights.LevelFullControl)
	if err != nil {
		return nil, err
	}
	ev, err := s.service.SoftDelete(ctx, id, rights.OperatorID(user), req.Msg.Reason)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.DeleteCaseResponse{DeletedCaseId: id.String(), DeleteEvent: core.DomainAuditEventToProto(ev)}), nil
}

// ListCaseTypes returns the case type catalogue.
func (s *ConnectServer) ListCaseTypes(ctx context.Context, req *connect.Request[goelandv1.ListCaseTypesRequest]) (*connect.Response[goelandv1.ListCaseTypesResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeRead); err != nil {
		return nil, err
	}
	types, err := s.service.ListTypes(ctx, req.Msg.OnlyActive)
	if err != nil {
		return nil, s.mapError(err)
	}
	out := make([]*goelandv1.CaseType, 0, len(types))
	for _, t := range types {
		out = append(out, TypeToProto(t))
	}
	return connect.NewResponse(&goelandv1.ListCaseTypesResponse{CaseTypes: out}), nil
}

// mapError converts domain errors to Connect status codes, logging unexpected ones.
func (s *ConnectServer) mapError(err error) *connect.Error {
	return rpckit.ToConnectError(s.log, "case", err)
}

// CreateCaseType adds a case type (administrators only).
func (s *ConnectServer) CreateCaseType(ctx context.Context, req *connect.Request[goelandv1.CreateCaseTypeRequest]) (*connect.Response[goelandv1.CreateCaseTypeResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	unit, err := rpckit.OptionalUUID(m.ResponsibleOrgUnitId)
	if err != nil {
		return nil, err
	}
	entry, change, err := s.service.CreateCaseType(ctx, CaseTypeInput{
		Code: m.Code, Label: m.Label, Description: m.Description, BusinessRefNamespace: m.BusinessRefNamespace,
		DefaultConfidentialityLevel: m.DefaultConfidentialityLevel, DefaultRetentionPolicyCode: m.DefaultRetentionPolicyCode,
		Portal:     PortalSettings{ResponsibleOrgUnitID: unit, Open: m.PortalOpen, Label: m.PortalLabel, Help: m.PortalHelp},
		OperatorID: rights.OperatorID(user), Reason: m.Reason,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.CreateCaseTypeResponse{CaseType: TypeToProto(entry), Change: core.DomainReferenceChangeToProto(change)}), nil
}

// UpdateCaseType changes a case type (administrators only).
func (s *ConnectServer) UpdateCaseType(ctx context.Context, req *connect.Request[goelandv1.UpdateCaseTypeRequest]) (*connect.Response[goelandv1.UpdateCaseTypeResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	portal, err := portalUpdateFromProto(m)
	if err != nil {
		return nil, err
	}
	entry, change, err := s.service.UpdateCaseType(ctx, m.Code, CaseTypeUpdate{
		Label: m.Label, Description: m.Description, BusinessRefNamespace: m.BusinessRefNamespace, IsActive: m.IsActive,
		DefaultConfidentialityLevel: m.DefaultConfidentialityLevel, DefaultRetentionPolicyCode: m.DefaultRetentionPolicyCode,
		Portal: portal, OperatorID: rights.OperatorID(user), Reason: m.Reason,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.UpdateCaseTypeResponse{CaseType: TypeToProto(entry), Change: core.DomainReferenceChangeToProto(change)}), nil
}

// portalUpdateFromProto reads the portal fields of a case type update; an
// empty responsible unit removes it (uuid.Nil).
func portalUpdateFromProto(m *goelandv1.UpdateCaseTypeRequest) (PortalUpdate, error) {
	out := PortalUpdate{Open: m.PortalOpen, Label: m.PortalLabel, Help: m.PortalHelp}
	if m.ResponsibleOrgUnitId != nil {
		unit := uuid.Nil
		if *m.ResponsibleOrgUnitId != "" {
			id, err := rpckit.ParseUUID(*m.ResponsibleOrgUnitId)
			if err != nil {
				return PortalUpdate{}, err
			}
			unit = id
		}
		out.ResponsibleOrgUnitID = &unit
	}
	return out, nil
}

// SetCaseTypeDefaultGrants replaces the default grants of a case type (administrators only).
func (s *ConnectServer) SetCaseTypeDefaultGrants(ctx context.Context, req *connect.Request[goelandv1.SetCaseTypeDefaultGrantsRequest]) (*connect.Response[goelandv1.SetCaseTypeDefaultGrantsResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	grants, err := DefaultGrantsFromProto(req.Msg.Grants)
	if err != nil {
		return nil, s.mapError(err)
	}
	entry, change, err := s.service.SetDefaultGrants(ctx, req.Msg.Code, DefaultGrantsInput{Grants: grants, OperatorID: rights.OperatorID(user), Reason: req.Msg.Reason})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.SetCaseTypeDefaultGrantsResponse{CaseType: TypeToProto(entry), Change: core.DomainReferenceChangeToProto(change)}), nil
}
