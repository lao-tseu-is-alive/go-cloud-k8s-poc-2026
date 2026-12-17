package document

import (
	"time"

	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
)

// isoDate is the layout used for the probative official_date field on the wire.
const isoDate = "2006-01-02"

// DomainTypeToProto converts a document type to its proto representation.
func DomainTypeToProto(t *DocumentType) *goelandv1.DocumentType {
	if t == nil {
		return nil
	}
	return &goelandv1.DocumentType{
		Id:          t.ID.String(),
		Code:        t.Code,
		Label:       t.Label,
		Description: t.Description,
		Category:    t.Category,
		IsActive:    t.IsActive,
	}
}

// DomainToProto converts a domain Document (with hydrated associations) to its proto representation.
func DomainToProto(doc *Document) *goelandv1.Document {
	if doc == nil {
		return nil
	}
	officialDate := ""
	if doc.OfficialDate != nil {
		officialDate = doc.OfficialDate.Format(isoDate)
	}
	return &goelandv1.Document{
		SubjectRef:     core.DomainSubjectRefToProto(doc.Subject),
		DocumentType:   DomainTypeToProto(doc.Type),
		Title:          doc.Title,
		Description:    doc.Description,
		OfficialDate:   officialDate,
		ExternalSystem: doc.ExternalSystem,
		ExternalId:     doc.ExternalID,
		ExternalUrl:    doc.ExternalURL,
		Language:       doc.Language,
		Status:         goelandv1.DocumentStatus(doc.Status),
		Metadata:       rpckit.StructFromMap(doc.Metadata),
		CreatedAt:      rpckit.TimestampOrNil(doc.CreatedAt),
		CreatedBy:      doc.CreatedBy,
		UpdatedAt:      rpckit.TimestampOrNil(doc.UpdatedAt),
		RecordMetadata: core.DomainRecordMetadataToProto(doc.RecordMetadata),
		CurrentVersion: VersionToProto(doc.CurrentVersion),
	}
}

// VersionToProto converts a document version (with hydrated content) to proto; nil stays nil.
func VersionToProto(v *Version) *goelandv1.DocumentVersion {
	if v == nil {
		return nil
	}
	return &goelandv1.DocumentVersion{
		Id:          v.ID.String(),
		DocumentId:  v.DocumentID.String(),
		VersionNo:   v.VersionNo,
		Content:     BlobToProto(v.Content),
		PageCount:   v.PageCount,
		IsFinal:     v.IsFinal,
		IsRecord:    v.IsRecord,
		ValidatedAt: rpckit.TimestampPtrOrNil(v.ValidatedAt),
		ValidatedBy: v.ValidatedBy,
		Metadata:    rpckit.StructFromMap(v.Metadata),
		CreatedAt:   rpckit.TimestampOrNil(v.CreatedAt),
		CreatedBy:   v.CreatedBy,
	}
}

// BlobToProto converts a content blob to proto; nil stays nil.
func BlobToProto(b *ContentBlob) *goelandv1.ContentBlob {
	if b == nil {
		return nil
	}
	return &goelandv1.ContentBlob{
		Id:            b.ID.String(),
		Sha256:        b.SHA256,
		StorageRef:    b.StorageRef,
		MimeType:      b.MimeType,
		FileSizeBytes: b.FileSizeBytes,
		CreatedAt:     rpckit.TimestampOrNil(b.CreatedAt),
		CreatedBy:     b.CreatedBy,
		VerifiedAt:    rpckit.TimestampPtrOrNil(b.VerifiedAt),
	}
}

// DomainsToProto maps a slice of documents.
func DomainsToProto(docs []*Document) []*goelandv1.Document {
	out := make([]*goelandv1.Document, 0, len(docs))
	for _, d := range docs {
		out = append(out, DomainToProto(d))
	}
	return out
}

// parseOfficialDate parses an ISO date string into a *time.Time, tolerating empty input.
func parseOfficialDate(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse(isoDate, s)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// verificationOutcomes maps the domain outcomes to their proto values.
var verificationOutcomes = map[VerificationOutcome]goelandv1.ContentVerificationOutcome{
	OutcomeVerified: goelandv1.ContentVerificationOutcome_CONTENT_VERIFICATION_OUTCOME_VERIFIED,
	OutcomeMismatch: goelandv1.ContentVerificationOutcome_CONTENT_VERIFICATION_OUTCOME_MISMATCH,
	OutcomeMissing:  goelandv1.ContentVerificationOutcome_CONTENT_VERIFICATION_OUTCOME_MISSING,
	OutcomeNotHeld:  goelandv1.ContentVerificationOutcome_CONTENT_VERIFICATION_OUTCOME_NOT_HELD,
}

// VerificationToProto maps a content verification to its RPC response.
func VerificationToProto(res ContentVerification) *goelandv1.VerifyDocumentContentResponse {
	out := &goelandv1.VerifyDocumentContentResponse{
		Outcome:           verificationOutcomes[res.Outcome],
		ComputedSha256:    res.ComputedSHA256,
		ComputedSizeBytes: res.ComputedSize,
		StorageRefChecked: res.StorageRefChecked,
		VerifiedAt:        rpckit.TimestampPtrOrNil(res.VerifiedAt),
		AuditEvent:        core.DomainAuditEventToProto(res.Event),
	}
	if res.Version != nil {
		out.VersionId = res.Version.ID.String()
		if blob := res.Version.Content; blob != nil {
			out.RegisteredSha256 = blob.SHA256
			out.RegisteredSizeBytes = blob.FileSizeBytes
			if res.Outcome == OutcomeNotHeld {
				out.VerifiedAt = rpckit.TimestampPtrOrNil(blob.VerifiedAt)
			}
		}
	}
	return out
}
