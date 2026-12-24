package document

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// DepositInput is a document the server deposits on a case on its own
// authority: a citizen's attachment to its answer on the portal (GLD-086), or
// the letter an employee produced from a template (GLD-119). The caller has
// checked the right itself (the citizen is the requester of the open case, the
// employee may contribute to it); no grant of the operator is checked.
type DepositInput struct {
	// CaseID is the case the document is deposited on.
	CaseID uuid.UUID
	// DocumentTypeCode is the type of the new document (e.g. INCOMING_LETTER).
	DocumentTypeCode string
	// Title is the document title.
	Title string
	// ContentBlobID is the uploaded content.
	ContentBlobID uuid.UUID
	// AuthorActorID, when set, links the document to its author
	// (DOCUMENT_AUTHORED_BY_ACTOR).
	AuthorActorID *uuid.UUID
	// OperatorID is who deposits it: an employee's id, or "portal:<actor id>"; it becomes
	// created_by and the audit actor.
	OperatorID string
	// Metadata is secondary data of the document (e.g. {"origin": "PORTAL"}).
	Metadata map[string]any
	// EmployeeDraft deposits for an employee: the version stays a draft, and the
	// operator owns the document with its creator grant. Otherwise the version is
	// final and the operator, a citizen, gets no grant.
	EmployeeDraft bool
	// Origin is recorded with the DOCUMENT_CREATED event (e.g. the version of
	// the template the letter comes from).
	Origin map[string]any
}

// DepositTx creates a new document with one version (final, or a draft with
// EmployeeDraft) holding the uploaded content, owned by the case's unit with the case's confidentiality
// and grants, links it to the case (CASE_HAS_DOCUMENT) and to its author, and
// audits every step, in the caller's transaction. It never reuses an existing
// document: a citizen never learns that identical content exists elsewhere.
func DepositTx(ctx context.Context, tx pgx.Tx, in DepositInput) (*Document, *Version, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.CaseID == uuid.Nil || in.Title == "" || in.OperatorID == "" {
		return nil, nil, fmt.Errorf("%w: a deposit needs a case, a title and an operator", apperr.ErrInvalidInput)
	}
	if _, err := lockBlobForVersion(ctx, tx, in.ContentBlobID, in.OperatorID); err != nil {
		return nil, nil, fmt.Errorf("content blob: %w", err)
	}
	caseGov, err := core.GetRecordMetadataTx(ctx, tx, in.CaseID)
	if err != nil {
		return nil, nil, fmt.Errorf("case governance: %w", err)
	}
	docType, err := getDocumentTypeByCode(ctx, tx, in.DocumentTypeCode)
	if err != nil {
		return nil, nil, err
	}
	ref, err := core.InsertSubjectRefTx(ctx, tx, core.SubjectKindDocument, in.Title, "")
	if err != nil {
		return nil, nil, fmt.Errorf("insert subject_ref: %w", err)
	}
	if _, err := core.InsertRecordMetadataTx(ctx, tx, depositGovernance(in, caseGov.OwnerOrgID, caseGov.ConfidentialityLevel), ref.ID); err != nil {
		return nil, nil, fmt.Errorf("insert record_metadata: %w", err)
	}
	if err := insertDocument(ctx, tx, ref.ID, docType.ID, CreateInput{Title: in.Title, Metadata: in.Metadata, OperatorID: in.OperatorID}); err != nil {
		return nil, nil, err
	}
	blobID := in.ContentBlobID
	doc, version, err := addVersion(ctx, tx, ref.ID, VersionInput{ContentBlobID: &blobID, IsFinal: !in.EmployeeDraft, OperatorID: in.OperatorID})
	if err != nil {
		return nil, nil, err
	}
	origin := map[string]any{"deposited_on": in.CaseID.String()}
	maps.Copy(origin, in.Origin)
	if _, err := core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
		SubjectID: ref.ID, EventType: "DOCUMENT_CREATED", ActorUserID: in.OperatorID,
		AfterState: map[string]any{"title": doc.Title, "document_type": docType.Code, "version_no": version.VersionNo, "content_blob_id": blobID.String()},
		Metadata:   origin,
	}); err != nil {
		return nil, nil, fmt.Errorf("insert audit_event: %w", err)
	}
	if err := depositLinkTx(ctx, tx, in.CaseID, ref.ID, caseHasDocumentCode, in.OperatorID); err != nil {
		return nil, nil, err
	}
	if err := rights.CopyGrantsTx(ctx, tx, in.CaseID, ref.ID, in.OperatorID); err != nil {
		return nil, nil, err
	}
	if in.AuthorActorID != nil {
		if err := depositLinkTx(ctx, tx, ref.ID, *in.AuthorActorID, "DOCUMENT_AUTHORED_BY_ACTOR", in.OperatorID); err != nil {
			return nil, nil, err
		}
	}
	return doc, version, nil
}

// depositLinkTx links source to target on the server's authority and audits
// RELATIONSHIP_LINKED on the source (the case, or the document for its author).
func depositLinkTx(ctx context.Context, tx pgx.Tx, source, target uuid.UUID, typeCode, operatorID string) error {
	rel, err := core.LinkSubjectsAsServerTx(ctx, tx, core.LinkInput{
		SourceSubjectID: source, TargetSubjectID: target, RelationshipTypeCode: typeCode, OperatorID: operatorID,
	})
	if err != nil {
		return fmt.Errorf("link %s: %w", typeCode, err)
	}
	if _, err := core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
		SubjectID: source, EventType: "RELATIONSHIP_LINKED", ActorUserID: operatorID,
		AfterState: map[string]any{"relationship_id": rel.ID.String(), "type": typeCode, "source": source.String(), "target": target.String()},
	}); err != nil {
		return fmt.Errorf("insert link audit_event: %w", err)
	}
	return nil
}

// depositGovernance gives the document the unit and the confidentiality of its
// case; only an employee owns what it deposits.
func depositGovernance(in DepositInput, ownerOrgID *uuid.UUID, confidentiality int32) core.CreateSubjectInput {
	gov := core.CreateSubjectInput{
		Kind: core.SubjectKindDocument, DisplayLabel: in.Title, OperatorID: in.OperatorID, NoCreatorGrant: !in.EmployeeDraft,
		OwnerOrgID: ownerOrgID, ConfidentialityLevel: confidentiality,
	}
	if in.EmployeeDraft {
		gov.OwnerUserID = in.OperatorID
	}
	return gov
}

// LockUploadTx locks, until the commit, the content blob a letter template will
// reference (GLD-119), under the rules of a new document version: the operator
// uploaded these bytes or may read a document holding them, and they are still
// stored (apperr.ErrNotFound, apperr.ErrInvalidState).
func LockUploadTx(ctx context.Context, q sqlkit.Querier, blobID uuid.UUID, operatorID string) (*ContentBlob, error) {
	return lockBlobForVersion(ctx, q, blobID, operatorID)
}
