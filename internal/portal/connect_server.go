package portal

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1/goelandv1connect"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// ConnectServer exposes the citizen's side through the generated PortalService contract.
type ConnectServer struct {
	service *Service
	notes   *notification.Service
	log     *slog.Logger
	goelandv1connect.UnimplementedPortalServiceHandler
}

// NewConnectServer builds a PortalService ConnectServer; notes serves the
// citizen's notifications (GLD-102). A nil logger falls back to slog.Default.
func NewConnectServer(service *Service, notes *notification.Service, log *slog.Logger) (*ConnectServer, error) {
	if service == nil {
		return nil, errors.New("portal service is required")
	}
	if notes == nil {
		return nil, errors.New("portal connect server: the notification service is required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &ConnectServer{service: service, notes: notes, log: log}, nil
}

// Citizen resolves the caller as a citizen; failures are Connect errors.
func (s *ConnectServer) Citizen(ctx context.Context) (*Citizen, error) {
	return citizenOf(ctx, s.service, s.log)
}

// citizenOf resolves the authenticated caller of ctx as a citizen.
func citizenOf(ctx context.Context, service *Service, log *slog.Logger) (*Citizen, error) {
	user, err := authadapter.RequireUser(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeUnauthenticated, err)
	}
	c, err := service.Citizen(ctx, user)
	if err != nil {
		return nil, rpckit.ToConnectError(log, "portal", err)
	}
	return c, nil
}

// GetPortalProfile returns the signed-in citizen.
func (s *ConnectServer) GetPortalProfile(ctx context.Context, _ *connect.Request[goelandv1.GetPortalProfileRequest]) (*connect.Response[goelandv1.GetPortalProfileResponse], error) {
	c, err := s.Citizen(ctx)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&goelandv1.GetPortalProfileResponse{Profile: &goelandv1.PortalProfile{ActorId: c.ActorID.String(), DisplayName: c.DisplayName}}), nil
}

// ListMyRequests returns the citizen's requests.
func (s *ConnectServer) ListMyRequests(ctx context.Context, _ *connect.Request[goelandv1.ListMyRequestsRequest]) (*connect.Response[goelandv1.ListMyRequestsResponse], error) {
	c, err := s.Citizen(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.service.ListRequests(ctx, c)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.ListMyRequestsResponse{Requests: RequestsToProto(list)}), nil
}

// GetMyRequest returns one of the citizen's requests.
func (s *ConnectServer) GetMyRequest(ctx context.Context, req *connect.Request[goelandv1.GetMyRequestRequest]) (*connect.Response[goelandv1.GetMyRequestResponse], error) {
	c, err := s.Citizen(ctx)
	if err != nil {
		return nil, err
	}
	caseID, err := rpckit.ParseUUID(req.Msg.CaseId)
	if err != nil {
		return nil, err
	}
	detail, err := s.service.RequestDetail(ctx, c, caseID)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.GetMyRequestResponse{Detail: DetailToProto(detail)}), nil
}

// AnswerMyRequest answers a request for more information shared with the citizen.
func (s *ConnectServer) AnswerMyRequest(ctx context.Context, req *connect.Request[goelandv1.AnswerMyRequestRequest]) (*connect.Response[goelandv1.AnswerMyRequestResponse], error) {
	c, err := s.Citizen(ctx)
	if err != nil {
		return nil, err
	}
	in, err := answerFromProto(req.Msg)
	if err != nil {
		return nil, err
	}
	detail, err := s.service.Answer(ctx, c, in)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.AnswerMyRequestResponse{Detail: DetailToProto(detail)}), nil
}

// answerFromProto reads an answer request.
func answerFromProto(m *goelandv1.AnswerMyRequestRequest) (AnswerInput, error) {
	caseID, err := rpckit.ParseUUID(m.CaseId)
	if err != nil {
		return AnswerInput{}, err
	}
	entryID, err := rpckit.ParseUUID(m.RequestEntryId)
	if err != nil {
		return AnswerInput{}, err
	}
	attachments, err := attachmentsFromProto(m.Attachments)
	if err != nil {
		return AnswerInput{}, err
	}
	return AnswerInput{CaseID: caseID, RequestEntryID: entryID, Text: m.Text, Attachments: attachments}, nil
}

// attachmentsFromProto reads the attachments of an answer or a filing.
func attachmentsFromProto(list []*goelandv1.PortalAttachment) ([]Attachment, error) {
	out := make([]Attachment, 0, len(list))
	for _, a := range list {
		blobID, err := rpckit.ParseUUID(a.ContentBlobId)
		if err != nil {
			return nil, err
		}
		out = append(out, Attachment{ContentBlobID: blobID, Title: a.Title})
	}
	return out, nil
}

// ListPortalCaseTypes returns the kinds of request a citizen may file.
func (s *ConnectServer) ListPortalCaseTypes(ctx context.Context, _ *connect.Request[goelandv1.ListPortalCaseTypesRequest]) (*connect.Response[goelandv1.ListPortalCaseTypesResponse], error) {
	if _, err := s.Citizen(ctx); err != nil {
		return nil, err
	}
	types, err := s.service.CaseTypes(ctx)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.ListPortalCaseTypesResponse{CaseTypes: CaseTypesToProto(types)}), nil
}

// FileRequest files a new request of the citizen.
func (s *ConnectServer) FileRequest(ctx context.Context, req *connect.Request[goelandv1.FileRequestRequest]) (*connect.Response[goelandv1.FileRequestResponse], error) {
	c, err := s.Citizen(ctx)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	attachments, err := attachmentsFromProto(m.Attachments)
	if err != nil {
		return nil, err
	}
	detail, err := s.service.File(ctx, c, FilingInput{CaseTypeCode: m.CaseTypeCode, Title: m.Title, Text: m.Text, Attachments: attachments})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.FileRequestResponse{Detail: DetailToProto(detail)}), nil
}

// WithdrawMyRequest withdraws a request no employee has taken in charge.
func (s *ConnectServer) WithdrawMyRequest(ctx context.Context, req *connect.Request[goelandv1.WithdrawMyRequestRequest]) (*connect.Response[goelandv1.WithdrawMyRequestResponse], error) {
	c, err := s.Citizen(ctx)
	if err != nil {
		return nil, err
	}
	caseID, err := rpckit.ParseUUID(req.Msg.CaseId)
	if err != nil {
		return nil, err
	}
	detail, err := s.service.Withdraw(ctx, c, WithdrawInput{CaseID: caseID, Reason: req.Msg.Reason})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.WithdrawMyRequestResponse{Detail: DetailToProto(detail)}), nil
}

// mapError converts a domain error to a Connect error.
func (s *ConnectServer) mapError(err error) *connect.Error {
	return rpckit.ToConnectError(s.log, "portal", err)
}

// StaffConnectServer exposes the employees' side through the generated
// PortalStaffService contract.
type StaffConnectServer struct {
	service *Service
	authz   *rights.Authorizer
	log     *slog.Logger
	goelandv1connect.UnimplementedPortalStaffServiceHandler
}

// NewStaffConnectServer builds a PortalStaffService ConnectServer. A nil logger falls back to slog.Default.
func NewStaffConnectServer(service *Service, authz *rights.Authorizer, log *slog.Logger) (*StaffConnectServer, error) {
	if service == nil {
		return nil, errors.New("portal service is required")
	}
	if authz == nil {
		return nil, errors.New("portal staff connect server: an authorizer is required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &StaffConnectServer{service: service, authz: authz, log: log}, nil
}

// ShareWithRequester shares an entry or a document version with the requester of a case.
func (s *StaffConnectServer) ShareWithRequester(ctx context.Context, req *connect.Request[goelandv1.ShareWithRequesterRequest]) (*connect.Response[goelandv1.ShareWithRequesterResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeWrite)
	if err != nil {
		return nil, err
	}
	in, err := shareFromProto(req.Msg)
	if err != nil {
		return nil, err
	}
	in.OperatorID = rights.OperatorID(user)
	share, ev, err := s.service.Share(ctx, in)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.ShareWithRequesterResponse{Share: ShareToProto(share), SharedEvent: core.DomainAuditEventToProto(ev)}), nil
}

// shareFromProto reads a share request.
func shareFromProto(m *goelandv1.ShareWithRequesterRequest) (ShareInput, error) {
	caseID, err := rpckit.ParseUUID(m.CaseId)
	if err != nil {
		return ShareInput{}, err
	}
	in := ShareInput{CaseID: caseID}
	var target uuid.UUID
	switch t := m.Target.(type) {
	case *goelandv1.ShareWithRequesterRequest_EntryId:
		if target, err = rpckit.ParseUUID(t.EntryId); err != nil {
			return ShareInput{}, err
		}
		in.EntryID = &target
	case *goelandv1.ShareWithRequesterRequest_DocumentVersionId:
		if target, err = rpckit.ParseUUID(t.DocumentVersionId); err != nil {
			return ShareInput{}, err
		}
		in.DocumentVersionID = &target
	}
	return in, nil
}

// ListRequesterShares returns what was shared with the requester of a case (READ on the case).
func (s *StaffConnectServer) ListRequesterShares(ctx context.Context, req *connect.Request[goelandv1.ListRequesterSharesRequest]) (*connect.Response[goelandv1.ListRequesterSharesResponse], error) {
	caseID, err := rpckit.ParseUUID(req.Msg.CaseId)
	if err != nil {
		return nil, err
	}
	if _, err := s.authz.Caller(ctx, rights.ScopeRead, caseID, rights.LevelRead); err != nil {
		return nil, err
	}
	shares, portal, err := s.service.ListShares(ctx, caseID)
	if err != nil {
		return nil, s.mapError(err)
	}
	if err := s.blankUnreadableDocuments(ctx, shares); err != nil {
		return nil, err
	}
	out := &goelandv1.ListRequesterSharesResponse{HasPortalRequester: portal}
	for _, sh := range shares {
		out.Shares = append(out.Shares, ShareToProto(sh))
	}
	return connect.NewResponse(out), nil
}

// blankUnreadableDocuments blanks the title of a shared document the caller
// may not read (GLD-070); an entry's title follows the case, already readable.
func (s *StaffConnectServer) blankUnreadableDocuments(ctx context.Context, shares []*Share) error {
	var ids []uuid.UUID
	for _, sh := range shares {
		if sh.DocumentID != nil {
			ids = append(ids, *sh.DocumentID)
		}
	}
	hidden, err := s.authz.Unreadable(ctx, ids)
	if err != nil {
		return err
	}
	for _, sh := range shares {
		if sh.DocumentID != nil && hidden[*sh.DocumentID] {
			sh.Label = ""
		}
	}
	return nil
}

// CreatePortalAccount gives a citizen a portal account (administrators).
func (s *StaffConnectServer) CreatePortalAccount(ctx context.Context, req *connect.Request[goelandv1.CreatePortalAccountRequest]) (*connect.Response[goelandv1.CreatePortalAccountResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	actorID, err := rpckit.ParseUUID(req.Msg.ActorId)
	if err != nil {
		return nil, err
	}
	account, ev, err := s.service.CreateAccount(ctx, actorID, req.Msg.ExternalId, rights.OperatorID(user))
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.CreatePortalAccountResponse{Account: AccountToProto(account), CreatedEvent: core.DomainAuditEventToProto(ev)}), nil
}

// DisablePortalAccount disables a portal account (administrators).
func (s *StaffConnectServer) DisablePortalAccount(ctx context.Context, req *connect.Request[goelandv1.DisablePortalAccountRequest]) (*connect.Response[goelandv1.DisablePortalAccountResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeAdmin)
	if err != nil {
		return nil, err
	}
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	account, ev, err := s.service.DisableAccount(ctx, id, rights.OperatorID(user), req.Msg.Reason)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.DisablePortalAccountResponse{Account: AccountToProto(account), DisabledEvent: core.DomainAuditEventToProto(ev)}), nil
}

// ListPortalAccounts returns the portal accounts of an actor (administrators).
func (s *StaffConnectServer) ListPortalAccounts(ctx context.Context, req *connect.Request[goelandv1.ListPortalAccountsRequest]) (*connect.Response[goelandv1.ListPortalAccountsResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeAdmin); err != nil {
		return nil, err
	}
	actorID, err := rpckit.ParseUUID(req.Msg.ActorId)
	if err != nil {
		return nil, err
	}
	accounts, err := s.service.ListAccounts(ctx, actorID)
	if err != nil {
		return nil, s.mapError(err)
	}
	out := &goelandv1.ListPortalAccountsResponse{}
	for _, a := range accounts {
		out.Accounts = append(out.Accounts, AccountToProto(a))
	}
	return connect.NewResponse(out), nil
}

// mapError converts a domain error to a Connect error.
func (s *StaffConnectServer) mapError(err error) *connect.Error {
	return rpckit.ToConnectError(s.log, "portal", err)
}
