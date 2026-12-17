package portal

import (
	"mime"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
)

// RequestToProto maps a request to its wire form.
func RequestToProto(r *Request) *goelandv1.PortalRequest {
	if r == nil {
		return nil
	}
	return &goelandv1.PortalRequest{
		CaseId: r.CaseID.String(), BusinessRefNamespace: r.Namespace, BusinessRef: r.BusinessRef, Title: r.Title,
		CaseTypeLabel: r.CaseTypeLabel, Status: goelandv1.CaseStatus(r.Status), OpenedAt: timestamppb.New(r.OpenedAt),
		ClosedAt: rpckit.TimestampPtrOrNil(r.ClosedAt), ServiceLabel: r.ServiceLabel,
		LastSharedAt: rpckit.TimestampPtrOrNil(r.LastSharedAt), AwaitingAnswer: r.AwaitingAnswer, Withdrawable: r.Withdrawable,
	}
}

// CaseTypesToProto maps the kinds of request a citizen may file.
func CaseTypesToProto(list []*CaseType) []*goelandv1.PortalCaseType {
	out := make([]*goelandv1.PortalCaseType, len(list))
	for i, t := range list {
		out[i] = &goelandv1.PortalCaseType{Code: t.Code, Label: t.Label, Help: t.Help}
	}
	return out
}

// RequestsToProto maps a list of requests.
func RequestsToProto(list []*Request) []*goelandv1.PortalRequest {
	out := make([]*goelandv1.PortalRequest, len(list))
	for i, r := range list {
		out[i] = RequestToProto(r)
	}
	return out
}

// DetailToProto maps a request detail; a request for more information is
// answerable while the case is not closed.
func DetailToProto(d *RequestDetail) *goelandv1.PortalRequestDetail {
	if d == nil {
		return nil
	}
	out := &goelandv1.PortalRequestDetail{Request: RequestToProto(d.Request)}
	for _, s := range d.Steps {
		out.Steps = append(out.Steps, &goelandv1.PortalStep{Status: goelandv1.CaseStatus(s.Status), At: timestamppb.New(s.At)})
	}
	open := d.Request.Status != int16(goelandv1.CaseStatus_CASE_STATUS_CLOSED)
	for _, e := range d.Entries {
		request := e.Type == int16(goelandv1.TimelineEntryType_TIMELINE_ENTRY_TYPE_REQUEST) && !e.FromRequester
		out.Entries = append(out.Entries, &goelandv1.PortalEntry{
			Id: e.ID.String(), EntryType: goelandv1.TimelineEntryType(e.Type), Title: e.Title, Body: e.Body,
			OccurredAt: timestamppb.New(e.OccurredAt), SharedAt: timestamppb.New(e.SharedAt), FromRequester: e.FromRequester,
			AnswersEntryId: e.AnswersEntryID, Answerable: request && open, Answered: request && e.Answered,
			DocumentVersionIds: uuidStrings(e.VersionIDs), Filing: e.Filing, Acknowledgement: e.Acknowledgement,
		})
	}
	for _, doc := range d.Documents {
		out.Documents = append(out.Documents, &goelandv1.PortalDocument{
			DocumentId: doc.DocumentID.String(), VersionId: doc.VersionID.String(), VersionNo: doc.VersionNo, Title: doc.Title,
			Filename: DownloadName(doc.Title, doc.MimeType), MimeType: doc.MimeType, SizeBytes: doc.SizeBytes,
			SharedAt: timestamppb.New(doc.SharedAt), FromRequester: doc.FromRequester,
		})
	}
	return out
}

// DownloadName is the filename offered for a document: its title, without
// characters a filesystem refuses, with the extension of its content type.
func DownloadName(title, mimeType string) string {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < ' ' {
			return '_'
		}
		return r
	}, strings.TrimSpace(title))
	if name == "" {
		name = "document"
	}
	if exts, err := mime.ExtensionsByType(mimeType); err == nil && len(exts) > 0 && !strings.HasSuffix(strings.ToLower(name), exts[0]) {
		name += preferredExtension(mimeType, exts)
	}
	return name
}

// preferredExtension picks the usual extension of a content type.
func preferredExtension(mimeType string, exts []string) string {
	usual := map[string]string{"application/pdf": ".pdf", "image/jpeg": ".jpg", "image/png": ".png", "text/plain": ".txt"}
	if ext, ok := usual[mimeType]; ok {
		return ext
	}
	return exts[0]
}

// ShareToProto maps a share.
func ShareToProto(s *Share) *goelandv1.RequesterShare {
	if s == nil {
		return nil
	}
	out := &goelandv1.RequesterShare{Id: s.ID.String(), CaseId: s.CaseID.String(), SharedBy: s.SharedBy, SharedAt: timestamppb.New(s.SharedAt), Label: s.Label}
	if s.VersionNo != nil {
		out.VersionNo = *s.VersionNo
	}
	if s.EntryID != nil {
		out.EntryId = s.EntryID.String()
	}
	if s.DocumentID != nil {
		out.DocumentId = s.DocumentID.String()
	}
	if s.DocumentVersionID != nil {
		out.DocumentVersionId = s.DocumentVersionID.String()
	}
	return out
}

// AccountToProto maps an account.
func AccountToProto(a *Account) *goelandv1.PortalAccount {
	if a == nil {
		return nil
	}
	return &goelandv1.PortalAccount{
		Id: a.ID.String(), ActorId: a.ActorID.String(), ExternalId: a.ExternalID,
		CreatedAt: timestamppb.New(a.CreatedAt), CreatedBy: a.CreatedBy, DisabledAt: rpckit.TimestampPtrOrNil(a.DisabledAt),
	}
}

// uuidStrings formats ids.
func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}
