package actor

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

// ConnectServer exposes Service through the generated ActorService contract.
type ConnectServer struct {
	service *Service
	authz   *rights.Authorizer
	log     *slog.Logger
	goelandv1connect.UnimplementedActorServiceHandler
}

// NewConnectServer builds an ActorService ConnectServer. A nil logger falls back to slog.Default.
func NewConnectServer(service *Service, authz *rights.Authorizer, log *slog.Logger) (*ConnectServer, error) {
	if service == nil {
		return nil, errors.New("actor service is required")
	}
	if authz == nil {
		return nil, errors.New("actor connect server: an authorizer is required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &ConnectServer{service: service, authz: authz, log: log}, nil
}

// CreateActor registers a new person or organization actor.
func (s *ConnectServer) CreateActor(ctx context.Context, req *connect.Request[goelandv1.CreateActorRequest]) (*connect.Response[goelandv1.CreateActorResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	in := CreateInput{
		ActorKind:       Kind(msg.ActorKind),
		DisplayName:     msg.DisplayName,
		PublicationCode: msg.PublicationCode,
		Contacts:        protoContactsToDomain(msg.Contacts),
		Addresses:       protoAddressesToDomain(msg.Addresses),
		OperatorID:      rights.OperatorID(user),
	}
	if org := msg.GetOrganization(); org != nil {
		in.LegalName = org.LegalName
		in.CategoryCode = org.CategoryCode
		in.OrgComplement = org.Complement
	}
	if p := msg.GetPerson(); p != nil {
		in.IsCHRegister = p.IsChRegister
		in.CHRegisterRef = p.ChRegisterRef
		in.Salutation = Salutation(p.Salutation)
		in.LastName = p.LastName
		in.FirstName = p.FirstName
	}
	if err := core.ApplyInitialGovernance(&in.Governance, msg.InitialGovernance); err != nil {
		return nil, err
	}
	act, ev, err := s.service.Create(ctx, in)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.CreateActorResponse{
		Actor:        DomainToProto(act),
		CreatedEvent: core.DomainAuditEventToProto(ev),
	}), nil
}

// GetActor retrieves an actor with optional relationships + audit.
func (s *ConnectServer) GetActor(ctx context.Context, req *connect.Request[goelandv1.GetActorRequest]) (*connect.Response[goelandv1.GetActorResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	user, _, err := s.authz.AuditedRead(ctx, id)
	if err != nil {
		return nil, err
	}
	act, err := s.service.Get(ctx, id)
	if err != nil {
		return nil, s.mapError(err)
	}
	resp := &goelandv1.GetActorResponse{Actor: DomainToProto(act)}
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

// UpdateActor applies a partial update (respects locking).
func (s *ConnectServer) UpdateActor(ctx context.Context, req *connect.Request[goelandv1.UpdateActorRequest]) (*connect.Response[goelandv1.UpdateActorResponse], error) {
	msg := req.Msg
	id, err := rpckit.ParseUUID(msg.Id)
	if err != nil {
		return nil, err
	}
	user, err := s.authz.Caller(ctx, rights.ScopeWrite, id, rights.LevelManage)
	if err != nil {
		return nil, err
	}
	in := UpdateInput{
		ExpectedVersion:  msg.ExpectedVersion,
		IsActive:         msg.IsActive,
		PublicationCode:  msg.PublicationCode,
		ReplaceContacts:  msg.ReplaceContacts,
		Contacts:         protoContactsToDomain(msg.Contacts),
		ReplaceAddresses: msg.ReplaceAddresses,
		Addresses:        protoAddressesToDomain(msg.Addresses),
		OperatorID:       rights.OperatorID(user),
		Reason:           msg.Reason,
	}
	// display_name is a plain string: a non-empty value signals an intended change.
	if msg.DisplayName != "" {
		name := msg.DisplayName
		in.DisplayName = &name
	}
	if org := msg.GetOrganization(); org != nil {
		legal, cat, compl := org.LegalName, org.CategoryCode, org.Complement
		in.LegalName, in.CategoryCode, in.OrgComplement = &legal, &cat, &compl
	}
	if p := msg.GetPerson(); p != nil {
		isCH, ref := p.IsChRegister, p.ChRegisterRef
		in.IsCHRegister, in.CHRegisterRef = &isCH, &ref
		salutation, last, first := Salutation(p.Salutation), p.LastName, p.FirstName
		in.Salutation, in.LastName, in.FirstName = &salutation, &last, &first
	}
	act, ev, err := s.service.Update(ctx, id, in)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.UpdateActorResponse{
		Actor:       DomainToProto(act),
		UpdateEvent: core.DomainAuditEventToProto(ev),
	}), nil
}

// SearchActors runs an accent-insensitive + filtered search.
func (s *ConnectServer) SearchActors(ctx context.Context, req *connect.Request[goelandv1.SearchActorsRequest]) (*connect.Response[goelandv1.SearchActorsResponse], error) {
	viewer, err := s.authz.Reader(ctx)
	if err != nil {
		return nil, err
	}
	offset, err := sqlkit.ParsePageToken(req.Msg.PageToken)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	record, err := core.ParseRecordFilter(req.Msg.CreatedFrom, req.Msg.CreatedTo, req.Msg.CreatedBy)
	if err != nil {
		return nil, s.mapError(err)
	}
	orderBy := record.MyActivityRequest(req.Msg.MyActivity, viewer.UserID, req.Msg.OrderBy)
	result, err := s.service.Search(ctx, SearchFilter{
		OrderBy:             orderBy,
		Viewer:              viewer,
		Query:               req.Msg.Query,
		ActorKind:           Kind(req.Msg.ActorKind),
		OrganizationCatCode: req.Msg.OrganizationCategoryCode,
		OnlyActive:          req.Msg.OnlyActive,
		IncludeDeleted:      req.Msg.IncludeDeleted,
		Record:              record,
		Limit:               int(req.Msg.PageSize),
		Offset:              offset,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	ids := make([]uuid.UUID, len(result.Actors))
	for i, item := range result.Actors {
		ids[i] = item.ID
	}
	activity, err := s.authz.MyActivity(ctx, req.Msg.MyActivity, viewer, ids)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&goelandv1.SearchActorsResponse{
		Actors:          DomainsToProto(result.Actors),
		NextPageToken:   sqlkit.NextPageToken(offset, len(result.Actors), result.TotalSize),
		TotalSize:       result.TotalSize,
		TotalSizeCapped: result.TotalCapped,
		MyActivity:      activity,
	}), nil
}

// DeleteActor logically deletes an actor.
func (s *ConnectServer) DeleteActor(ctx context.Context, req *connect.Request[goelandv1.DeleteActorRequest]) (*connect.Response[goelandv1.DeleteActorResponse], error) {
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
	return connect.NewResponse(&goelandv1.DeleteActorResponse{
		DeletedActorId: id.String(),
		DeleteEvent:    core.DomainAuditEventToProto(ev),
	}), nil
}

// ListOrganizationCategories returns the organization category catalogue.
func (s *ConnectServer) ListOrganizationCategories(ctx context.Context, req *connect.Request[goelandv1.ListOrganizationCategoriesRequest]) (*connect.Response[goelandv1.ListOrganizationCategoriesResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeRead); err != nil {
		return nil, err
	}
	cats, err := s.service.ListCategories(ctx, req.Msg.OnlyActive)
	if err != nil {
		return nil, s.mapError(err)
	}
	out := make([]*goelandv1.OrganizationCategory, 0, len(cats))
	for _, c := range cats {
		out = append(out, DomainCategoryToProto(c))
	}
	return connect.NewResponse(&goelandv1.ListOrganizationCategoriesResponse{Categories: out}), nil
}

// mapError converts domain errors to Connect status codes, logging unexpected ones.
func (s *ConnectServer) mapError(err error) *connect.Error {
	return rpckit.ToConnectError(s.log, "actor", err)
}

// CreateOrganizationCategory adds a organization category (administrators only).
func (s *ConnectServer) CreateOrganizationCategory(ctx context.Context, req *connect.Request[goelandv1.CreateOrganizationCategoryRequest]) (*connect.Response[goelandv1.CreateOrganizationCategoryResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	entry, change, err := s.service.CreateOrganizationCategory(ctx, OrganizationCategoryInput{Code: m.Code, Label: m.Label, OperatorID: rights.OperatorID(user), Reason: m.Reason})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.CreateOrganizationCategoryResponse{OrganizationCategory: DomainCategoryToProto(entry), Change: core.DomainReferenceChangeToProto(change)}), nil
}

// UpdateOrganizationCategory changes a organization category (administrators only).
func (s *ConnectServer) UpdateOrganizationCategory(ctx context.Context, req *connect.Request[goelandv1.UpdateOrganizationCategoryRequest]) (*connect.Response[goelandv1.UpdateOrganizationCategoryResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	entry, change, err := s.service.UpdateOrganizationCategory(ctx, m.Code, OrganizationCategoryUpdate{Label: m.Label, IsActive: m.IsActive, OperatorID: rights.OperatorID(user), Reason: m.Reason})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.UpdateOrganizationCategoryResponse{OrganizationCategory: DomainCategoryToProto(entry), Change: core.DomainReferenceChangeToProto(change)}), nil
}
