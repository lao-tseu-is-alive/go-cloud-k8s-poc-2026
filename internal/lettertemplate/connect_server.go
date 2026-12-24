package lettertemplate

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"

	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1/goelandv1connect"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// ConnectServer exposes Service through the generated LetterTemplateService contract.
type ConnectServer struct {
	service *Service
	auth    *rights.Authorizer
	log     *slog.Logger
	goelandv1connect.UnimplementedLetterTemplateServiceHandler
}

// NewConnectServer builds a ConnectServer. A nil logger falls back to slog.Default.
func NewConnectServer(service *Service, auth *rights.Authorizer, log *slog.Logger) (*ConnectServer, error) {
	if service == nil || auth == nil {
		return nil, errors.New("letter template service and authorizer are required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &ConnectServer{service: service, auth: auth, log: log}, nil
}

// ListLetterFields returns the field catalogue.
func (s *ConnectServer) ListLetterFields(ctx context.Context, _ *connect.Request[goelandv1.ListLetterFieldsRequest]) (*connect.Response[goelandv1.ListLetterFieldsResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeRead); err != nil {
		return nil, err
	}
	out := &goelandv1.ListLetterFieldsResponse{}
	for _, f := range Catalogue() {
		out.Fields = append(out.Fields, FieldToProto(f))
	}
	return connect.NewResponse(out), nil
}

// ListLetterTemplates returns the templates of a case type, or all of them.
func (s *ConnectServer) ListLetterTemplates(ctx context.Context, req *connect.Request[goelandv1.ListLetterTemplatesRequest]) (*connect.Response[goelandv1.ListLetterTemplatesResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeRead); err != nil {
		return nil, err
	}
	templates, err := s.service.List(ctx, req.Msg.CaseTypeCode, req.Msg.IncludeInactive)
	if err != nil {
		return nil, s.mapError(err)
	}
	out := &goelandv1.ListLetterTemplatesResponse{}
	for _, t := range templates {
		out.Templates = append(out.Templates, TemplateToProto(t))
	}
	return connect.NewResponse(out), nil
}

// GetLetterTemplate returns a template and its versions.
func (s *ConnectServer) GetLetterTemplate(ctx context.Context, req *connect.Request[goelandv1.GetLetterTemplateRequest]) (*connect.Response[goelandv1.GetLetterTemplateResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	if _, err := rights.RequireCaller(ctx, rights.ScopeRead); err != nil {
		return nil, err
	}
	t, versions, err := s.service.Get(ctx, id)
	if err != nil {
		return nil, s.mapError(err)
	}
	out := &goelandv1.GetLetterTemplateResponse{Template: TemplateToProto(t)}
	for _, v := range versions {
		out.Versions = append(out.Versions, VersionToProto(v))
	}
	return connect.NewResponse(out), nil
}

// OutlineLetter returns the text of a letter and its positions to a template manager.
func (s *ConnectServer) OutlineLetter(ctx context.Context, req *connect.Request[goelandv1.OutlineLetterRequest]) (*connect.Response[goelandv1.OutlineLetterResponse], error) {
	blobID, err := rpckit.OptionalUUID(req.Msg.ContentBlobId)
	if err != nil {
		return nil, err
	}
	templateID, err := rpckit.OptionalUUID(req.Msg.TemplateId)
	if err != nil {
		return nil, err
	}
	user, err := rights.RequireCaller(ctx, rights.ScopeTemplates)
	if err != nil {
		return nil, err
	}
	letter, err := s.service.Outline(ctx, blobID, templateID, rights.OperatorID(user))
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.OutlineLetterResponse{Outline: OutlineToProto(letter)}), nil
}

// PreviewLetter returns a letter filled with invented values to a template manager.
func (s *ConnectServer) PreviewLetter(ctx context.Context, req *connect.Request[goelandv1.PreviewLetterRequest]) (*connect.Response[goelandv1.PreviewLetterResponse], error) {
	blobID, err := rpckit.OptionalUUID(req.Msg.ContentBlobId)
	if err != nil {
		return nil, err
	}
	templateID, err := rpckit.OptionalUUID(req.Msg.TemplateId)
	if err != nil {
		return nil, err
	}
	user, err := rights.RequireCaller(ctx, rights.ScopeTemplates)
	if err != nil {
		return nil, err
	}
	content, err := s.service.Preview(ctx, PreviewInput{
		ContentBlobID: blobID, TemplateID: templateID, Placements: PlacementsFromProto(req.Msg.Placements), OperatorID: rights.OperatorID(user),
		Long: req.Msg.Sample == goelandv1.LetterPreviewSample_LETTER_PREVIEW_SAMPLE_LONG, PDF: req.Msg.Pdf,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.PreviewLetterResponse{Content: content}), nil
}

// CreateLetterTemplate saves an uploaded letter as a template.
func (s *ConnectServer) CreateLetterTemplate(ctx context.Context, req *connect.Request[goelandv1.CreateLetterTemplateRequest]) (*connect.Response[goelandv1.CreateLetterTemplateResponse], error) {
	blobID, err := rpckit.ParseUUID(req.Msg.ContentBlobId)
	if err != nil {
		return nil, err
	}
	user, err := rights.RequireCaller(ctx, rights.ScopeTemplates)
	if err != nil {
		return nil, err
	}
	t, change, err := s.service.Create(ctx, CreateInput{
		Name: req.Msg.Name, Description: req.Msg.Description, CaseTypeCode: req.Msg.CaseTypeCode, DocumentTypeCode: req.Msg.DocumentTypeCode,
		ContentBlobID: blobID, Placements: PlacementsFromProto(req.Msg.Placements), OperatorID: rights.OperatorID(user), Reason: req.Msg.Reason,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.CreateLetterTemplateResponse{Template: TemplateToProto(t), Change: core.DomainReferenceChangeToProto(change)}), nil
}

// AddLetterTemplateVersion saves a new version of a template.
func (s *ConnectServer) AddLetterTemplateVersion(ctx context.Context, req *connect.Request[goelandv1.AddLetterTemplateVersionRequest]) (*connect.Response[goelandv1.AddLetterTemplateVersionResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	blobID, err := rpckit.OptionalUUID(req.Msg.ContentBlobId)
	if err != nil {
		return nil, err
	}
	user, err := rights.RequireCaller(ctx, rights.ScopeTemplates)
	if err != nil {
		return nil, err
	}
	t, change, err := s.service.AddVersion(ctx, VersionInput{
		TemplateID: id, ExpectedVersionNo: req.Msg.ExpectedVersionNo, ContentBlobID: blobID,
		Placements: PlacementsFromProto(req.Msg.Placements), OperatorID: rights.OperatorID(user), Comment: req.Msg.Comment,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.AddLetterTemplateVersionResponse{Template: TemplateToProto(t), Change: core.DomainReferenceChangeToProto(change)}), nil
}

// UpdateLetterTemplate changes how a template is offered.
func (s *ConnectServer) UpdateLetterTemplate(ctx context.Context, req *connect.Request[goelandv1.UpdateLetterTemplateRequest]) (*connect.Response[goelandv1.UpdateLetterTemplateResponse], error) {
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	user, err := rights.RequireCaller(ctx, rights.ScopeTemplates)
	if err != nil {
		return nil, err
	}
	t, change, err := s.service.Update(ctx, UpdateInput{
		ID: id, Name: req.Msg.Name, Description: req.Msg.Description, IsActive: req.Msg.IsActive,
		OperatorID: rights.OperatorID(user), Reason: req.Msg.Reason,
	})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.UpdateLetterTemplateResponse{Template: TemplateToProto(t), Change: core.DomainReferenceChangeToProto(change)}), nil
}

// GenerateLetter produces a letter on a case the caller may contribute to; a
// refusal is recorded in the access log.
func (s *ConnectServer) GenerateLetter(ctx context.Context, req *connect.Request[goelandv1.GenerateLetterRequest]) (*connect.Response[goelandv1.GenerateLetterResponse], error) {
	caseID, err := rpckit.ParseUUID(req.Msg.CaseId)
	if err != nil {
		return nil, err
	}
	templateID, err := rpckit.ParseUUID(req.Msg.TemplateId)
	if err != nil {
		return nil, err
	}
	user, err := s.auth.Caller(ctx, rights.ScopeWrite, caseID, rights.LevelContribute)
	if err != nil {
		return nil, err
	}
	res, err := s.service.Generate(ctx, GenerateInput{CaseID: caseID, TemplateID: templateID, Title: req.Msg.Title, OperatorID: rights.OperatorID(user)})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.GenerateLetterResponse{Document: document.DomainToProto(res.Document), Notices: NoticesToProto(res.Notices)}), nil
}

func (s *ConnectServer) mapError(err error) error {
	return rpckit.ToConnectError(s.log, "letter template", err)
}
