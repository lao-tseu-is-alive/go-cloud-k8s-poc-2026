package core

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1/goelandv1connect"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// ConnectServer exposes Service through the generated CoreService contract.
type ConnectServer struct {
	service *Service
	authz   *rights.Authorizer
	log     *slog.Logger
	goelandv1connect.UnimplementedCoreServiceHandler
}

// NewConnectServer builds a CoreService ConnectServer. A nil logger falls back to slog.Default.
func NewConnectServer(service *Service, authz *rights.Authorizer, log *slog.Logger) (*ConnectServer, error) {
	if service == nil {
		return nil, errors.New("core service is required")
	}
	if authz == nil {
		return nil, errors.New("core connect server: an authorizer is required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &ConnectServer{service: service, authz: authz, log: log}, nil
}

// CreateSubjectRef creates a subject identity + governance record.
func (s *ConnectServer) CreateSubjectRef(ctx context.Context, req *connect.Request[goelandv1.CreateSubjectRefRequest]) (*connect.Response[goelandv1.CreateSubjectRefResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	in := CreateSubjectInput{
		Kind:         SubjectKindFromProto(msg.Kind),
		DisplayLabel: msg.DisplayLabel,
		CanonicalURL: msg.CanonicalUrl,
		OperatorID:   rights.OperatorID(user),
		BusinessRef:  BusinessRefRequestFromProto(msg.BusinessRef),
	}
	if err := ApplyInitialGovernance(&in, msg.InitialMetadata); err != nil {
		return nil, err
	}
	if in.OwnerUserID == "" {
		in.OwnerUserID = in.OperatorID
	}
	ref, md, ev, err := s.service.CreateSubjectRef(ctx, in)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.CreateSubjectRefResponse{
		SubjectRef:   DomainSubjectRefToProto(ref),
		Metadata:     DomainRecordMetadataToProto(md),
		CreatedEvent: DomainAuditEventToProto(ev),
	}), nil
}

// GetSubjectRef retrieves a subject with optional governance + audit info. It
// is a detail read, so it is recorded in the access log (AuditedRead).
func (s *ConnectServer) GetSubjectRef(ctx context.Context, req *connect.Request[goelandv1.GetSubjectRefRequest]) (*connect.Response[goelandv1.GetSubjectRefResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	if _, _, err := s.authz.AuditedRead(ctx, id); err != nil {
		return nil, err
	}
	ref, md, audit, err := s.service.GetSubjectRef(ctx, id, req.Msg.IncludeMetadata, req.Msg.IncludeAuditSummary)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.GetSubjectRefResponse{
		SubjectRef:  DomainSubjectRefToProto(ref),
		Metadata:    DomainRecordMetadataToProto(md),
		RecentAudit: DomainAuditEventsToProto(audit),
	}), nil
}

// LinkSubjects creates a typed, validated relationship.
func (s *ConnectServer) LinkSubjects(ctx context.Context, req *connect.Request[goelandv1.LinkSubjectsRequest]) (*connect.Response[goelandv1.LinkSubjectsResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	if err := requireMembershipAdmin(user, req.Msg.RelationshipTypeCode); err != nil {
		return nil, err
	}
	sourceID, err := rpckit.ParseUUID(req.Msg.SourceSubjectId)
	if err != nil {
		return nil, err
	}
	targetID, err := rpckit.ParseUUID(req.Msg.TargetSubjectId)
	if err != nil {
		return nil, err
	}
	rel, ev, err := s.service.LinkSubjects(ctx, LinkInput{
		SourceSubjectID:      sourceID,
		TargetSubjectID:      targetID,
		RelationshipTypeCode: req.Msg.RelationshipTypeCode,
		RoleDetail:           req.Msg.RoleDetail,
		OperatorID:           rights.OperatorID(user),
		ValidFrom:            rpckit.TimePtrFromProto(req.Msg.ValidFrom),
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.LinkSubjectsResponse{
		Relationship: DomainRelationshipToProto(rel),
		AuditEvent:   DomainAuditEventToProto(ev),
	}), nil
}

// AssignBusinessRef gives an existing subject its business reference.
func (s *ConnectServer) AssignBusinessRef(ctx context.Context, req *connect.Request[goelandv1.AssignBusinessRefRequest]) (*connect.Response[goelandv1.AssignBusinessRefResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.SubjectId)
	if err != nil {
		return nil, err
	}
	user, err := s.authz.Caller(ctx, rights.ScopeWrite, id, rights.LevelManage)
	if err != nil {
		return nil, err
	}
	ref, ev, err := s.service.AssignBusinessRef(ctx, id, BusinessRefRequestFromProto(req.Msg.BusinessRef), rights.OperatorID(user), req.Msg.Reason)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.AssignBusinessRefResponse{
		SubjectRef: DomainSubjectRefToProto(ref),
		AuditEvent: DomainAuditEventToProto(ev),
	}), nil
}

// LookupSubjects finds subjects by exact business reference.
func (s *ConnectServer) LookupSubjects(ctx context.Context, req *connect.Request[goelandv1.LookupSubjectsRequest]) (*connect.Response[goelandv1.LookupSubjectsResponse], error) {
	viewer, err := s.authz.Reader(ctx)
	if err != nil {
		return nil, err
	}
	refs, err := s.service.LookupSubjects(ctx, LookupFilter{
		Viewer:      viewer,
		BusinessRef: req.Msg.BusinessRef,
		Namespace:   req.Msg.Namespace,
		Kind:        SubjectKindFromProto(req.Msg.Kind),
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	out := make([]*goelandv1.SubjectRef, len(refs))
	for i, ref := range refs {
		out[i] = DomainSubjectRefToProto(ref)
	}
	return connect.NewResponse(&goelandv1.LookupSubjectsResponse{SubjectRefs: out}), nil
}

// SearchSubjects runs the global search over several kinds of subjects.
func (s *ConnectServer) SearchSubjects(ctx context.Context, req *connect.Request[goelandv1.SearchSubjectsRequest]) (*connect.Response[goelandv1.SearchSubjectsResponse], error) {
	viewer, err := s.authz.Reader(ctx)
	if err != nil {
		return nil, err
	}
	kinds := make([]SubjectKind, len(req.Msg.Kinds))
	for i, k := range req.Msg.Kinds {
		kinds[i] = SubjectKindFromProto(k)
	}
	groups, err := s.service.SearchSubjects(ctx, SubjectSearchFilter{
		Viewer:       viewer,
		Query:        req.Msg.Query,
		Kinds:        kinds,
		LimitPerKind: int(req.Msg.LimitPerKind),
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.SearchSubjectsResponse{Groups: SubjectSearchGroupsToProto(groups)}), nil
}

// UnlinkSubjects soft-deletes an existing relationship.
func (s *ConnectServer) UnlinkSubjects(ctx context.Context, req *connect.Request[goelandv1.UnlinkSubjectsRequest]) (*connect.Response[goelandv1.UnlinkSubjectsResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	id, err := rpckit.ParseUUID(req.Msg.RelationshipId)
	if err != nil {
		return nil, err
	}
	if err := s.requireMembershipAdminFor(ctx, user, id); err != nil {
		return nil, err
	}
	_, ev, err := s.service.UnlinkSubjects(ctx, id, rights.OperatorID(user), req.Msg.Reason)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.UnlinkSubjectsResponse{
		RelationshipId: id.String(),
		AuditEvent:     DomainAuditEventToProto(ev),
	}), nil
}

// EndRelationship records the business end of an open relationship.
func (s *ConnectServer) EndRelationship(ctx context.Context, req *connect.Request[goelandv1.EndRelationshipRequest]) (*connect.Response[goelandv1.EndRelationshipResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	id, err := rpckit.ParseUUID(req.Msg.RelationshipId)
	if err != nil {
		return nil, err
	}
	if err := s.requireMembershipAdminFor(ctx, user, id); err != nil {
		return nil, err
	}
	rel, ev, err := s.service.EndRelationship(ctx, EndInput{
		RelationshipID: id,
		ValidTo:        rpckit.TimePtrFromProto(req.Msg.ValidTo),
		OperatorID:     rights.OperatorID(user),
		Reason:         req.Msg.Reason,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.EndRelationshipResponse{
		Relationship: DomainRelationshipToProto(rel),
		AuditEvent:   DomainAuditEventToProto(ev),
	}), nil
}

// ListRelationships lists outgoing or incoming relationships for a subject.
func (s *ConnectServer) ListRelationships(ctx context.Context, req *connect.Request[goelandv1.ListRelationshipsRequest]) (*connect.Response[goelandv1.ListRelationshipsResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.SubjectId)
	if err != nil {
		return nil, err
	}
	user, err := s.authz.Caller(ctx, rights.ScopeRead, id, rights.LevelRead)
	if err != nil {
		return nil, err
	}
	viewer, err := s.authz.ViewerOf(ctx, user)
	if err != nil {
		return nil, err
	}
	offset, err := sqlkit.ParsePageToken(req.Msg.PageToken)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	result, err := s.service.ListRelationships(ctx, RelationshipFilter{
		Viewer:               viewer,
		SubjectID:            id,
		Outgoing:             req.Msg.Outgoing,
		RelationshipTypeCode: req.Msg.RelationshipTypeCode,
		Limit:                int(req.Msg.PageSize),
		Offset:               offset,
		BothDirections:       req.Msg.BothDirections,
		OrderBy:              req.Msg.OrderBy,
		IncludeDetails:       req.Msg.IncludeDetails,
		OtherCaseStatus:      req.Msg.OtherCaseStatus,
		OtherTypeCode:        req.Msg.OtherTypeCode,
		OtherYearFrom:        req.Msg.OtherYearFrom,
		OtherYearTo:          req.Msg.OtherYearTo,
		OtherQuery:           req.Msg.OtherQuery,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.ListRelationshipsResponse{
		Relationships:   DomainRelationshipsToProto(result.Relationships),
		NextPageToken:   sqlkit.NextPageToken(offset, len(result.Relationships), result.TotalSize),
		TotalSize:       result.TotalSize,
		TotalSizeCapped: result.TotalCapped,
	}), nil
}

// SummarizeRelationships counts a subject's edges per type and direction,
// as the caller may see them (GLD-063).
func (s *ConnectServer) SummarizeRelationships(ctx context.Context, req *connect.Request[goelandv1.SummarizeRelationshipsRequest]) (*connect.Response[goelandv1.SummarizeRelationshipsResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.SubjectId)
	if err != nil {
		return nil, err
	}
	user, err := s.authz.Caller(ctx, rights.ScopeRead, id, rights.LevelRead)
	if err != nil {
		return nil, err
	}
	viewer, err := s.authz.ViewerOf(ctx, user)
	if err != nil {
		return nil, err
	}
	groups, err := s.service.SummarizeRelationships(ctx, id, viewer)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.SummarizeRelationshipsResponse{Groups: RelationshipGroupsToProto(groups)}), nil
}

// ListRelationshipTypes lists the catalogue of allowed relationship types.
func (s *ConnectServer) ListRelationshipTypes(ctx context.Context, req *connect.Request[goelandv1.ListRelationshipTypesRequest]) (*connect.Response[goelandv1.ListRelationshipTypesResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeRead); err != nil {
		return nil, err
	}
	types, err := s.service.ListRelationshipTypes(ctx, req.Msg.OnlyActive,
		SubjectKindFromProto(req.Msg.SourceKind), SubjectKindFromProto(req.Msg.TargetKind))
	if err != nil {
		return nil, s.mapError(err)
	}
	out := make([]*goelandv1.RelationshipType, 0, len(types))
	for _, t := range types {
		out = append(out, DomainRelationshipTypeToProto(t))
	}
	return connect.NewResponse(&goelandv1.ListRelationshipTypesResponse{RelationshipTypes: out}), nil
}

// ListAuditEvents returns the probative history for a subject.
func (s *ConnectServer) ListAuditEvents(ctx context.Context, req *connect.Request[goelandv1.ListAuditEventsRequest]) (*connect.Response[goelandv1.ListAuditEventsResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.SubjectId)
	if err != nil {
		return nil, err
	}
	if _, err := s.authz.Caller(ctx, rights.ScopeRead, id, rights.LevelRead); err != nil {
		return nil, err
	}
	offset, err := sqlkit.ParsePageToken(req.Msg.PageToken)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	result, err := s.service.ListAuditEvents(ctx, AuditFilter{
		SubjectID: id,
		EventType: req.Msg.EventType,
		From:      rpckit.TimePtrFromProto(req.Msg.From),
		To:        rpckit.TimePtrFromProto(req.Msg.To),
		Limit:     int(req.Msg.PageSize),
		Offset:    offset,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.ListAuditEventsResponse{
		Events:        DomainAuditEventsToProto(result.Events),
		NextPageToken: sqlkit.NextPageToken(offset, len(result.Events), result.TotalSize),
		TotalSize:     result.TotalSize,
	}), nil
}

// mapError converts domain errors to Connect status codes, logging unexpected ones.
func (s *ConnectServer) mapError(err error) *connect.Error {
	return rpckit.ToConnectError(s.log, "core", err)
}

// GetCurrentUser describes the authenticated caller.
func (s *ConnectServer) GetCurrentUser(ctx context.Context, _ *connect.Request[goelandv1.GetCurrentUserRequest]) (*connect.Response[goelandv1.GetCurrentUserResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeRead)
	if err != nil {
		return nil, err
	}
	current, err := s.service.CurrentUser(ctx, user)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.GetCurrentUserResponse{
		User:   DomainUserToProto(current),
		Scopes: slices.Clone(user.Scopes),
	}), nil
}

// BatchGetUsers resolves operator ids to users.
func (s *ConnectServer) BatchGetUsers(ctx context.Context, req *connect.Request[goelandv1.BatchGetUsersRequest]) (*connect.Response[goelandv1.BatchGetUsersResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeRead); err != nil {
		return nil, err
	}
	users, err := s.service.BatchGetUsers(ctx, req.Msg.UserIds)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.BatchGetUsersResponse{Users: DomainUsersToProto(users)}), nil
}

// SearchUsers finds internal users by name or e-mail.
func (s *ConnectServer) SearchUsers(ctx context.Context, req *connect.Request[goelandv1.SearchUsersRequest]) (*connect.Response[goelandv1.SearchUsersResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeRead); err != nil {
		return nil, err
	}
	users, err := s.service.SearchUsers(ctx, req.Msg.Query, int(req.Msg.PageSize))
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.SearchUsersResponse{Users: DomainUsersToProto(users)}), nil
}

// ListAppRoles lists the application role catalogue.
func (s *ConnectServer) ListAppRoles(ctx context.Context, _ *connect.Request[goelandv1.ListAppRolesRequest]) (*connect.Response[goelandv1.ListAppRolesResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeRead); err != nil {
		return nil, err
	}
	roles, err := s.service.ListAppRoles(ctx)
	if err != nil {
		return nil, s.mapError(err)
	}
	out := make([]*goelandv1.AppRole, len(roles))
	for i, r := range roles {
		out[i] = DomainAppRoleToProto(r)
	}
	return connect.NewResponse(&goelandv1.ListAppRolesResponse{Roles: out}), nil
}

// ListRoleHolders lists the users currently holding a role.
func (s *ConnectServer) ListRoleHolders(ctx context.Context, req *connect.Request[goelandv1.ListRoleHoldersRequest]) (*connect.Response[goelandv1.ListRoleHoldersResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeRead); err != nil {
		return nil, err
	}
	users, err := s.service.ListRoleHolders(ctx, req.Msg.RoleCode)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.ListRoleHoldersResponse{Users: DomainUsersToProto(users)}), nil
}

// ListUserRoles lists a user's role assignments.
func (s *ConnectServer) ListUserRoles(ctx context.Context, req *connect.Request[goelandv1.ListUserRolesRequest]) (*connect.Response[goelandv1.ListUserRolesResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeRead); err != nil {
		return nil, err
	}
	roles, err := s.service.ListUserRoles(ctx, req.Msg.UserId, req.Msg.IncludeRevoked)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.ListUserRolesResponse{Roles: userRolesToProto(roles)}), nil
}

// RegisterUser pre-registers an employee (administrators only, GLD-093).
func (s *ConnectServer) RegisterUser(ctx context.Context, req *connect.Request[goelandv1.RegisterUserRequest]) (*connect.Response[goelandv1.RegisterUserResponse], error) {
	admin, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	user, ev, err := s.service.RegisterUser(ctx, RegisterUserInput{
		UserID: m.UserId, DisplayName: m.DisplayName, Email: m.Email, Reason: m.Reason, OperatorID: rights.OperatorID(admin),
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.RegisterUserResponse{User: DomainUserToProto(user), AuditEvent: DomainAuditEventToProto(ev)}), nil
}

// GrantUserRole grants an application role (administrators only).
func (s *ConnectServer) GrantUserRole(ctx context.Context, req *connect.Request[goelandv1.GrantUserRoleRequest]) (*connect.Response[goelandv1.GrantUserRoleResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	role, ev, err := s.service.GrantUserRole(ctx, RoleChangeInput{UserID: m.UserId, RoleCode: m.RoleCode, Reason: m.Reason, OperatorID: rights.OperatorID(user)})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.GrantUserRoleResponse{Role: DomainUserRoleToProto(role), AuditEvent: DomainAuditEventToProto(ev)}), nil
}

// RevokeUserRole revokes an application role (administrators only).
func (s *ConnectServer) RevokeUserRole(ctx context.Context, req *connect.Request[goelandv1.RevokeUserRoleRequest]) (*connect.Response[goelandv1.RevokeUserRoleResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	role, ev, err := s.service.RevokeUserRole(ctx, RoleChangeInput{UserID: m.UserId, RoleCode: m.RoleCode, Reason: m.Reason, OperatorID: rights.OperatorID(user)})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.RevokeUserRoleResponse{Role: DomainUserRoleToProto(role), AuditEvent: DomainAuditEventToProto(ev)}), nil
}

// userRolesToProto converts a list of role assignments.
func userRolesToProto(roles []*UserRole) []*goelandv1.UserRole {
	out := make([]*goelandv1.UserRole, len(roles))
	for i, r := range roles {
		out[i] = DomainUserRoleToProto(r)
	}
	return out
}

// CreateRelationshipType adds a relationship type (administrators only).
func (s *ConnectServer) CreateRelationshipType(ctx context.Context, req *connect.Request[goelandv1.CreateRelationshipTypeRequest]) (*connect.Response[goelandv1.CreateRelationshipTypeResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	rt, change, err := s.service.CreateRelationshipType(ctx, RelationshipTypeInput{
		Code: m.Code, Label: m.Label, SourceKind: SubjectKindFromProto(m.SourceKind), TargetKind: SubjectKindFromProto(m.TargetKind),
		IsDirected: m.IsDirected, InverseLabel: m.InverseLabel, Description: m.Description,
		Role:       RoleInput{Label: m.RoleLabel, Plural: m.RoleLabelPlural, End: RoleEndFromProto(m.RoleEnd), Preposition: m.RolePreposition},
		OperatorID: rights.OperatorID(user), Reason: m.Reason,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.CreateRelationshipTypeResponse{
		RelationshipType: DomainRelationshipTypeToProto(rt), Change: DomainReferenceChangeToProto(change),
	}), nil
}

// UpdateRelationshipType changes a relationship type (administrators only).
func (s *ConnectServer) UpdateRelationshipType(ctx context.Context, req *connect.Request[goelandv1.UpdateRelationshipTypeRequest]) (*connect.Response[goelandv1.UpdateRelationshipTypeResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	rt, change, err := s.service.UpdateRelationshipType(ctx, m.Code, RelationshipTypeUpdate{
		Label: m.Label, InverseLabel: m.InverseLabel, Description: m.Description, IsActive: m.IsActive,
		RoleLabel: m.RoleLabel, RoleLabelPlural: m.RoleLabelPlural, RoleEnd: optionalRoleEnd(m.RoleEnd),
		RolePreposition: m.RolePreposition,
		OperatorID:      rights.OperatorID(user), Reason: m.Reason,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.UpdateRelationshipTypeResponse{
		RelationshipType: DomainRelationshipTypeToProto(rt), Change: DomainReferenceChangeToProto(change),
	}), nil
}

// ListAccessAuditEvents pages the access log (GLD-033, GLD-089): the whole log
// for an administrator, one subject's log for anyone who may read the subject
// (who consulted it, who was refused, in the open as in the legacy Goéland).
// Labels are shown only for subjects the caller may read.
func (s *ConnectServer) ListAccessAuditEvents(ctx context.Context, req *connect.Request[goelandv1.ListAccessAuditEventsRequest]) (*connect.Response[goelandv1.ListAccessAuditEventsResponse], error) {
	subjectID, err := rpckit.OptionalUUID(req.Msg.SubjectId)
	if err != nil {
		return nil, err
	}
	user, err := rights.RequireCaller(ctx, rights.ScopeRead)
	if err != nil {
		return nil, err
	}
	if !user.HasScope(rights.ScopeAdmin) {
		if subjectID == nil {
			return nil, connect.NewError(connect.CodePermissionDenied, errors.New("the whole access log needs goeland:admin; name a subject"))
		}
		if err := s.authz.Require(ctx, user, *subjectID, rights.LevelRead); err != nil {
			return nil, err
		}
	}
	viewer, err := s.authz.ViewerOf(ctx, user)
	if err != nil {
		return nil, err
	}
	offset, err := sqlkit.ParsePageToken(req.Msg.PageToken)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	result, err := s.service.ListAccessAudit(ctx, rights.AccessAuditFilter{
		Viewer: viewer, SubjectID: subjectID, UserID: req.Msg.UserId,
		Action: rights.AccessAction(req.Msg.Action), Outcome: rights.AccessOutcome(req.Msg.Outcome),
		From: rpckit.TimePtrFromProto(req.Msg.From), To: rpckit.TimePtrFromProto(req.Msg.To),
		Limit: int(req.Msg.PageSize), Offset: offset, OrderBy: req.Msg.OrderBy,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	out := make([]*goelandv1.AccessAuditEvent, len(result.Events))
	for i, e := range result.Events {
		out[i] = AccessAuditEventToProto(e)
	}
	return connect.NewResponse(&goelandv1.ListAccessAuditEventsResponse{
		Events: out, NextPageToken: sqlkit.NextPageToken(offset, len(out), result.TotalSize),
		TotalSize: result.TotalSize, TotalSizeCapped: result.TotalCapped,
	}), nil
}

// ListReferenceChanges pages the reference change log (administrators only).
func (s *ConnectServer) ListReferenceChanges(ctx context.Context, req *connect.Request[goelandv1.ListReferenceChangesRequest]) (*connect.Response[goelandv1.ListReferenceChangesResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeAdmin); err != nil {
		return nil, err
	}
	offset, err := sqlkit.ParsePageToken(req.Msg.PageToken)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	result, err := s.service.ListReferenceChanges(ctx, ReferenceFilter{Catalogue: req.Msg.Catalogue, Limit: int(req.Msg.PageSize), Offset: offset, OrderBy: req.Msg.OrderBy})
	if err != nil {
		return nil, s.mapError(err)
	}
	out := make([]*goelandv1.ReferenceChange, len(result.Changes))
	for i, c := range result.Changes {
		out[i] = DomainReferenceChangeToProto(c)
	}
	return connect.NewResponse(&goelandv1.ListReferenceChangesResponse{
		Changes: out, NextPageToken: sqlkit.NextPageToken(offset, len(out), result.TotalSize), TotalSize: result.TotalSize,
	}), nil
}

// optionalRoleEnd maps an optional proto role end (nil keeps the current one).
func optionalRoleEnd(e *goelandv1.RoleEnd) *RoleEnd {
	if e == nil {
		return nil
	}
	end := RoleEndFromProto(*e)
	return &end
}

// GetOutboxStatus describes the transactional outbox (administrators only, GLD-028).
func (s *ConnectServer) GetOutboxStatus(ctx context.Context, _ *connect.Request[goelandv1.GetOutboxStatusRequest]) (*connect.Response[goelandv1.GetOutboxStatusResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeAdmin); err != nil {
		return nil, err
	}
	status, err := s.service.OutboxStatus(ctx)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(OutboxStatusToProto(status, s.service.OutboxRetention())), nil
}

// ReplayOutboxEvents puts failed outbox events back in the queue (administrators only, GLD-028).
func (s *ConnectServer) ReplayOutboxEvents(ctx context.Context, req *connect.Request[goelandv1.ReplayOutboxEventsRequest]) (*connect.Response[goelandv1.ReplayOutboxEventsResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(req.Msg.EventIds))
	for _, raw := range req.Msg.EventIds {
		id, err := rpckit.ParseUUID(raw)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	n, err := s.service.ReplayOutbox(ctx, rights.OperatorID(user), ids, req.Msg.AllFailed)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.ReplayOutboxEventsResponse{Replayed: n}), nil
}

// errMembershipNeedsAdmin explains why a membership change was refused.
var errMembershipNeedsAdmin = errors.New("the members of org units and security groups are managed by administrators (goeland:admin)")

// requireMembershipAdmin requires goeland:admin to change a membership
// (typeCode USER_MEMBER_OF_ORG_UNIT, USER_DISPATCHES_ORG_UNIT or
// USER_MEMBER_OF_GROUP, membershipTypes): org units and
// security groups are managed by administrators only (GLD-090), whatever level
// a user holds on the unit or group.
func requireMembershipAdmin(user *authadapter.AuthenticatedUser, typeCode string) error {
	if membershipTypes[typeCode] && !user.HasScope(rights.ScopeAdmin) {
		return connect.NewError(connect.CodePermissionDenied, errMembershipNeedsAdmin)
	}
	return nil
}

// requireMembershipAdminFor is requireMembershipAdmin for an existing
// relationship; an unknown one is left to the service (NOT_FOUND).
func (s *ConnectServer) requireMembershipAdminFor(ctx context.Context, user *authadapter.AuthenticatedUser, relationshipID uuid.UUID) error {
	code, err := s.service.Repo().RelationshipTypeCode(ctx, relationshipID)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return rpckit.ToConnectError(s.log, "relationship", err)
	}
	return requireMembershipAdmin(user, code)
}
