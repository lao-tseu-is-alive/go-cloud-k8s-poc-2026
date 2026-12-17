package document

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// caseHasDocumentCode is the relationship type used by document creation for
// atomic auto-linking to a case.
const caseHasDocumentCode = "CASE_HAS_DOCUMENT"

// PostgresRepository implements Repository with pgx, composing core primitives.
type PostgresRepository struct {
	pool *pgxpool.Pool
	log  *slog.Logger
}

// NewPostgresRepository builds a PostgresRepository from a connection pool.
func NewPostgresRepository(pool *pgxpool.Pool, log *slog.Logger) (*PostgresRepository, error) {
	if pool == nil {
		return nil, fmt.Errorf("%w: PostgreSQL pool is required", apperr.ErrInvalidInput)
	}
	if log == nil {
		log = slog.Default()
	}
	return &PostgresRepository{pool: pool, log: log}, nil
}

// Create inserts a document with its subject_ref, record_metadata, version 1 and
// audit event (and an optional CASE_HAS_DOCUMENT link) in a single transaction,
// or reuses the live document that already holds the same content.
func (r *PostgresRepository) Create(ctx context.Context, in CreateInput) (CreateResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return CreateResult{}, fmt.Errorf("begin create document: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var blob *ContentBlob
	var existing *Document
	if in.ContentBlobID != nil {
		if blob, err = lockBlobForVersion(ctx, tx, *in.ContentBlobID, in.OperatorID); err != nil {
			return CreateResult{}, fmt.Errorf("content blob: %w", err)
		}
		if existing, err = findReusableDocument(ctx, tx, blob.ID, in.OperatorID); err != nil {
			return CreateResult{}, err
		}
	}
	var res CreateResult
	if existing != nil {
		res, err = r.reuse(ctx, tx, existing, blob, in)
	} else {
		res, err = createNew(ctx, tx, in, blob)
	}
	if err != nil {
		return CreateResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CreateResult{}, fmt.Errorf("commit create document: %w", err)
	}
	return res, r.hydrate(ctx, res.Document)
}

// createNew inserts a new document with version 1 (backed by blob when set),
// its DOCUMENT_CREATED audit event and the optional case link.
func createNew(ctx context.Context, tx pgx.Tx, in CreateInput, blob *ContentBlob) (CreateResult, error) {
	ref, err := core.InsertSubjectRefTx(ctx, tx, core.SubjectKindDocument, in.Title, in.ExternalURL)
	if err != nil {
		return CreateResult{}, fmt.Errorf("insert subject_ref: %w", err)
	}
	if in.Governance, err = depositGovernanceTx(ctx, tx, in); err != nil {
		return CreateResult{}, err
	}
	if _, err := core.InsertRecordMetadataTx(ctx, tx, in.Governance, ref.ID); err != nil {
		return CreateResult{}, fmt.Errorf("insert record_metadata: %w", err)
	}
	docType, err := getDocumentTypeByCode(ctx, tx, in.DocumentTypeCode)
	if err != nil {
		return CreateResult{}, err
	}
	if !docType.IsActive {
		return CreateResult{}, fmt.Errorf("%w: document type %q is inactive", apperr.ErrInvalidInput, in.DocumentTypeCode)
	}
	if err := insertDocument(ctx, tx, ref.ID, docType.ID, in); err != nil {
		return CreateResult{}, err
	}
	doc, version, err := addVersion(ctx, tx, ref.ID, VersionInput{
		ContentBlobID: in.ContentBlobID,
		IsFinal:       in.IsFinal,
		IsRecord:      in.IsRecord,
		PageCount:     in.PageCount,
		OperatorID:    in.OperatorID,
	})
	if err != nil {
		return CreateResult{}, err
	}
	after := map[string]any{"title": doc.Title, "document_type": docType.Code, "version_no": version.VersionNo}
	if blob != nil {
		after["content_blob_id"] = blob.ID.String()
		after["sha256"] = blob.SHA256
	}
	ev, err := core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
		SubjectID:   ref.ID,
		EventType:   "DOCUMENT_CREATED",
		ActorUserID: in.OperatorID,
		AfterState:  after,
	})
	if err != nil {
		return CreateResult{}, fmt.Errorf("insert audit_event: %w", err)
	}
	rel, err := linkToCase(ctx, tx, ref.ID, in)
	if err != nil {
		return CreateResult{}, err
	}
	if rel != nil {
		// Deposited from a case: the document starts with the case's grants (a
		// copy made once, not a live inheritance; GLD-017).
		if err := rights.CopyGrantsTx(ctx, tx, *in.LinkToCaseID, ref.ID, in.OperatorID); err != nil {
			return CreateResult{}, err
		}
	}
	return CreateResult{Document: doc, Event: ev, Relationship: rel}, nil
}

// depositGovernanceTx raises the confidentiality of a document deposited from
// a case to at least the case's level (the request may ask for more).
func depositGovernanceTx(ctx context.Context, tx pgx.Tx, in CreateInput) (core.CreateSubjectInput, error) {
	gov := in.Governance
	if in.LinkToCaseID == nil || *in.LinkToCaseID == uuid.Nil {
		return gov, nil
	}
	md, err := core.GetRecordMetadataTx(ctx, tx, *in.LinkToCaseID)
	if err != nil {
		return gov, fmt.Errorf("case governance: %w", err)
	}
	gov.ConfidentialityLevel = max(gov.ConfidentialityLevel, md.ConfidentialityLevel)
	return gov, nil
}

// insertDocument inserts the document row (DRAFT, without version yet).
func insertDocument(ctx context.Context, tx pgx.Tx, id, documentTypeID uuid.UUID, in CreateInput) error {
	rows, err := tx.Query(ctx, insertDocumentSQL, pgx.NamedArgs{
		"id":               id,
		"document_type_id": documentTypeID,
		"title":            in.Title,
		"description":      in.Description,
		"official_date":    in.OfficialDate,
		"external_system":  in.ExternalSystem,
		"external_id":      in.ExternalID,
		"external_url":     in.ExternalURL,
		"language":         in.Language,
		"status":           int16(StatusDraft),
		"metadata":         jsonMap(in.Metadata),
		"created_by":       in.OperatorID,
	})
	if err != nil {
		return mapDBError(err)
	}
	if _, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[Document]); err != nil {
		return fmt.Errorf("insert document: %w", err)
	}
	return nil
}

// reuse records the reuse of an existing document for identical content: no new
// document, a DOCUMENT_REUSED audit event on the existing one, and the optional
// case link (an already active link is kept as is).
func (r *PostgresRepository) reuse(ctx context.Context, tx pgx.Tx, existing *Document, blob *ContentBlob, in CreateInput) (CreateResult, error) {
	after := map[string]any{
		"content_blob_id": blob.ID.String(),
		"sha256":          blob.SHA256,
		"requested_title": in.Title,
	}
	if in.LinkToCaseID != nil {
		after["case"] = in.LinkToCaseID.String()
	}
	ev, err := core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
		SubjectID:   existing.ID,
		EventType:   "DOCUMENT_REUSED",
		ActorUserID: in.OperatorID,
		AfterState:  after,
	})
	if err != nil {
		return CreateResult{}, fmt.Errorf("insert audit_event: %w", err)
	}
	// A failed statement aborts a PostgreSQL transaction, so the link attempt runs
	// in a savepoint: an already active link to this case is kept as is.
	savepoint, err := tx.Begin(ctx)
	if err != nil {
		return CreateResult{}, fmt.Errorf("begin link savepoint: %w", err)
	}
	rel, err := linkToCase(ctx, savepoint, existing.ID, in)
	switch {
	case errors.Is(err, apperr.ErrConflict):
		rel = nil
		if err := savepoint.Rollback(ctx); err != nil {
			return CreateResult{}, fmt.Errorf("rollback link savepoint: %w", err)
		}
	case err != nil:
		return CreateResult{}, err
	default:
		if err := savepoint.Commit(ctx); err != nil {
			return CreateResult{}, fmt.Errorf("release link savepoint: %w", err)
		}
	}
	r.log.Info("reused document for identical content", "document_id", existing.ID, "content_blob_id", blob.ID)
	return CreateResult{Document: existing, Event: ev, Relationship: rel, Reused: true}, nil
}

// linkToCase creates the optional CASE_HAS_DOCUMENT edge and its audit event.
func linkToCase(ctx context.Context, tx pgx.Tx, documentID uuid.UUID, in CreateInput) (*core.SubjectRelationship, error) {
	if in.LinkToCaseID == nil || *in.LinkToCaseID == uuid.Nil {
		return nil, nil
	}
	rel, err := core.LinkSubjectsTx(ctx, tx, core.LinkInput{
		SourceSubjectID:      *in.LinkToCaseID,
		TargetSubjectID:      documentID,
		RelationshipTypeCode: caseHasDocumentCode,
		OperatorID:           in.OperatorID,
	})
	if err != nil {
		return nil, fmt.Errorf("auto-link document to case: %w", err)
	}
	if _, err := core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
		SubjectID:   documentID,
		EventType:   "RELATIONSHIP_LINKED",
		ActorUserID: in.OperatorID,
		AfterState:  map[string]any{"type": caseHasDocumentCode, "case": in.LinkToCaseID.String()},
	}); err != nil {
		return nil, fmt.Errorf("insert link audit_event: %w", err)
	}
	return rel, nil
}

// addVersion appends a version to documentID and makes it current, aligning the
// document status. The caller holds the transaction and, for existing
// documents, the governance row lock.
func addVersion(ctx context.Context, tx pgx.Tx, documentID uuid.UUID, in VersionInput) (*Document, *Version, error) {
	final := in.IsFinal || in.IsRecord
	rows, err := tx.Query(ctx, insertVersionSQL, pgx.NamedArgs{
		"document_id":     documentID,
		"content_blob_id": in.ContentBlobID,
		"page_count":      in.PageCount,
		"is_final":        final,
		"is_record":       in.IsRecord,
		"metadata":        jsonMap(in.Metadata),
		"created_by":      in.OperatorID,
	})
	if err != nil {
		return nil, nil, mapDBError(err)
	}
	version, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[Version])
	if err != nil {
		return nil, nil, mapDBError(err)
	}
	status := StatusDraft
	if final {
		status = StatusFinal
	}
	rows, err = tx.Query(ctx, setCurrentVersionSQL, pgx.NamedArgs{"id": documentID, "version_id": version.ID, "status": int16(status)})
	if err != nil {
		return nil, nil, fmt.Errorf("set current version: %w", err)
	}
	doc, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[Document])
	if err != nil {
		return nil, nil, mapDBError(err)
	}
	return doc, version, nil
}

// AddVersion appends a version to a mutable document, makes it current and
// writes a DOCUMENT_VERSION_ADDED audit event in one transaction.
func (r *PostgresRepository) AddVersion(ctx context.Context, documentID uuid.UUID, in VersionInput) (*Document, *Version, *core.AuditEvent, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("begin add version: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Reject a locked or soft-deleted document; the row lock also serializes
	// concurrent additions so version numbers stay gap-free.
	if _, err := core.EnsureMutableTx(ctx, tx, documentID, false); err != nil {
		return nil, nil, nil, err
	}
	after := map[string]any{}
	if in.ContentBlobID != nil {
		blob, err := lockBlobForVersion(ctx, tx, *in.ContentBlobID, in.OperatorID)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("content blob: %w", err)
		}
		after["content_blob_id"] = blob.ID.String()
		after["sha256"] = blob.SHA256
	}
	doc, version, err := addVersion(ctx, tx, documentID, in)
	if err != nil {
		return nil, nil, nil, err
	}
	after["version_no"] = version.VersionNo
	after["is_final"] = version.IsFinal
	ev, err := core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
		SubjectID:   documentID,
		EventType:   "DOCUMENT_VERSION_ADDED",
		ActorUserID: in.OperatorID,
		Reason:      in.Reason,
		AfterState:  after,
	})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("insert audit_event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, nil, fmt.Errorf("commit add version: %w", err)
	}
	if err := r.hydrate(ctx, doc); err != nil {
		return nil, nil, nil, err
	}
	return doc, doc.CurrentVersion, ev, nil
}

// ListVersions returns every version of a document, newest first, with content.
func (r *PostgresRepository) ListVersions(ctx context.Context, documentID uuid.UUID) ([]*Version, error) {
	if _, err := core.GetSubjectRefTx(ctx, r.pool, documentID); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, listVersionsSQL, pgx.NamedArgs{"document_id": documentID})
	if err != nil {
		return nil, fmt.Errorf("list versions: %w", err)
	}
	versions, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[Version])
	if err != nil {
		return nil, fmt.Errorf("read versions: %w", err)
	}
	return versions, hydrateVersions(ctx, r.pool, versions)
}

// Content returns a version of a document hydrated with its blob, after
// checking that operatorID may read the document (GLD-049). Every download, or
// its refusal, is recorded in the access log as DOWNLOAD with the version served
// (GLD-033, GLD-089).
func (r *PostgresRepository) Content(ctx context.Context, operatorID string, documentID uuid.UUID, versionID *uuid.UUID) (*Version, error) {
	access, err := rights.EffectiveAccessTx(ctx, r.pool, operatorID, documentID)
	if err != nil {
		return nil, err
	}
	if err := rights.RequireAuditedTx(ctx, r.pool, operatorID, access, rights.LevelRead, rights.AccessDownload); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, contentVersionSQL, pgx.NamedArgs{"document_id": documentID, "version_id": versionID})
	if err != nil {
		return nil, fmt.Errorf("get version content: %w", err)
	}
	version, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[Version])
	if err != nil {
		return nil, mapDBError(err)
	}
	if err := hydrateVersions(ctx, r.pool, []*Version{version}); err != nil {
		return nil, err
	}
	if version.Content == nil || version.Content.StorageRef == "" {
		return version, nil // no bytes to serve: nothing downloaded, nothing to record
	}
	return version, rights.RecordGrantedAccessTx(ctx, r.pool, operatorID, access, rights.AccessDownload, &version.ID)
}

// VersionContent loads a version of the document (the current one when
// versionID is nil) with its content, without any access check or record:
// the content verification reads the bytes for the server, not for the caller.
func (r *PostgresRepository) VersionContent(ctx context.Context, documentID uuid.UUID, versionID *uuid.UUID) (*Version, error) {
	rows, err := r.pool.Query(ctx, contentVersionSQL, pgx.NamedArgs{"document_id": documentID, "version_id": versionID})
	if err != nil {
		return nil, fmt.Errorf("get version content: %w", err)
	}
	version, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[Version])
	if err != nil {
		return nil, mapDBError(err)
	}
	return version, hydrateVersions(ctx, r.pool, []*Version{version})
}

// RecordContentVerification stores the outcome of a content verification on
// the blob (verified_at) and audits it on the document, in one transaction.
func (r *PostgresRepository) RecordContentVerification(ctx context.Context, documentID uuid.UUID, res ContentVerification, operatorID string) (*time.Time, *core.AuditEvent, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("begin record verification: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	blob := res.Version.Content
	var verifiedAt *time.Time
	err = tx.QueryRow(ctx, recordVerificationSQL, pgx.NamedArgs{
		"id": blob.ID, "storage_ref": res.StorageRefChecked, "verified": res.Outcome == OutcomeVerified,
	}).Scan(&verifiedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, fmt.Errorf("%w: the content of version %s changed during its verification, verify it again", apperr.ErrConflict, res.Version.ID)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("record verification: %w", err)
	}
	ev, err := core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
		SubjectID:   documentID,
		EventType:   verificationEventType(res.Outcome),
		ActorUserID: operatorID,
		AfterState:  verificationAuditState(res),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("insert audit_event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("commit record verification: %w", err)
	}
	return verifiedAt, ev, nil
}

// RegisterBlob stores the metadata of freshly written content, or returns the
// blob that already holds the digest (reused = true: the new bytes are not
// needed) when identical content is known, including when a concurrent upload
// won the race. Either way the blob's upload time is refreshed (GLD-045).
func (r *PostgresRepository) RegisterBlob(ctx context.Context, blob ContentBlob) (*ContentBlob, bool, error) {
	rows, err := r.pool.Query(ctx, insertBlobSQL, pgx.NamedArgs{
		"sha256":          blob.SHA256,
		"storage_ref":     blob.StorageRef,
		"mime_type":       blob.MimeType,
		"file_size_bytes": blob.FileSizeBytes,
		"created_by":      blob.CreatedBy,
	})
	if err != nil {
		return nil, false, mapDBError(err)
	}
	registered, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[ContentBlob])
	if err == nil {
		return registered, registered.StorageRef != blob.StorageRef, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, mapDBError(err)
	}
	// Same SHA-256, different size: storage corruption or a hash collision.
	existing, err := r.FindBlobBySHA256(ctx, blob.SHA256)
	if err != nil {
		return nil, false, err
	}
	return nil, false, fmt.Errorf("content blob %s: size %d does not match registered size %d", existing.ID, blob.FileSizeBytes, existing.FileSizeBytes)
}

// FindBlobBySHA256 returns the blob holding a digest, or apperr.ErrNotFound.
func (r *PostgresRepository) FindBlobBySHA256(ctx context.Context, sha256 string) (*ContentBlob, error) {
	rows, err := r.pool.Query(ctx, getBlobBySHA256SQL, pgx.NamedArgs{"sha256": sha256})
	if err != nil {
		return nil, fmt.Errorf("find content blob: %w", err)
	}
	blob, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[ContentBlob])
	if err != nil {
		return nil, mapDBError(err)
	}
	return blob, nil
}

// Get loads a document with its subject, governance, type and current version hydrated.
func (r *PostgresRepository) Get(ctx context.Context, id uuid.UUID) (*Document, error) {
	rows, err := r.pool.Query(ctx, getDocumentSQL, pgx.NamedArgs{"id": id})
	if err != nil {
		return nil, fmt.Errorf("get document: %w", err)
	}
	doc, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[Document])
	if err != nil {
		return nil, mapDBError(err)
	}
	if err := r.hydrate(ctx, doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// UpdateMetadata updates mutable metadata after verifying the record is not locked.
func (r *PostgresRepository) UpdateMetadata(ctx context.Context, id uuid.UUID, in UpdateInput) (*Document, *core.AuditEvent, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("begin update document: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Reject the mutation atomically if the record is locked, soft-deleted or
	// changed since the client read it (GLD-106).
	if _, err := core.EnsureEditableTx(ctx, tx, id, in.ExpectedVersion, in.OperatorID); err != nil {
		return nil, nil, err
	}
	currentRows, err := tx.Query(ctx, getDocumentSQL, pgx.NamedArgs{"id": id})
	if err != nil {
		return nil, nil, fmt.Errorf("get document: %w", err)
	}
	current, err := pgx.CollectExactlyOneRow(currentRows, pgx.RowToAddrOfStructByNameLax[Document])
	if err != nil {
		return nil, nil, mapDBError(err)
	}
	rows, err := tx.Query(ctx, updateDocumentMetadataSQL, pgx.NamedArgs{
		"id":            id,
		"title":         in.Title,
		"description":   in.Description,
		"official_date": in.OfficialDate,
		"language":      in.Language,
		"metadata":      jsonMap(in.Metadata),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("update document metadata: %w", err)
	}
	doc, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[Document])
	if err != nil {
		return nil, nil, mapDBError(err)
	}
	// Keep the canonical subject label in sync with the new title (QW5).
	if err := core.UpdateSubjectLabelTx(ctx, tx, id, doc.Title); err != nil {
		return nil, nil, fmt.Errorf("sync subject label: %w", err)
	}
	before, after := core.ChangedStates(documentState(current), documentState(doc))
	ev, err := core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
		SubjectID:   id,
		EventType:   "DOCUMENT_METADATA_UPDATED",
		ActorUserID: in.OperatorID,
		Reason:      in.Reason,
		BeforeState: before,
		AfterState:  after,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("insert audit_event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("commit update document: %w", err)
	}
	if err := r.hydrate(ctx, doc); err != nil {
		return nil, nil, err
	}
	return doc, ev, nil
}

// Finalize makes the current version final (once; repeating is idempotent), sets
// the document FINAL and optionally locks its governance record.
func (r *PostgresRepository) Finalize(ctx context.Context, id uuid.UUID, operatorID, reason string, alsoLock bool) (*Document, *core.AuditEvent, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("begin finalize document: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Reject finalizing a locked (already immutable) or soft-deleted document.
	if _, err := core.EnsureMutableTx(ctx, tx, id, false); err != nil {
		return nil, nil, err
	}
	var versionNo int32
	rows, err := tx.Query(ctx, finalizeCurrentVersionSQL, pgx.NamedArgs{"document_id": id, "operator_id": operatorID})
	if err != nil {
		return nil, nil, fmt.Errorf("finalize current version: %w", err)
	}
	if v, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[Version]); err == nil {
		versionNo = v.VersionNo
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, mapDBError(err)
	}
	rows, err = tx.Query(ctx, setDocumentStatusSQL, pgx.NamedArgs{"id": id, "status": int16(StatusFinal)})
	if err != nil {
		return nil, nil, fmt.Errorf("finalize document: %w", err)
	}
	doc, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[Document])
	if err != nil {
		return nil, nil, mapDBError(err)
	}
	if alsoLock {
		if _, err := core.LockRecordMetadataTx(ctx, tx, id, operatorID); err != nil {
			return nil, nil, err
		}
	}
	after := map[string]any{"is_final": true, "locked": alsoLock}
	if versionNo > 0 {
		after["version_no"] = versionNo
	}
	ev, err := core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
		SubjectID:   id,
		EventType:   "DOCUMENT_FINALIZED",
		ActorUserID: operatorID,
		Reason:      reason,
		AfterState:  after,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("insert audit_event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("commit finalize document: %w", err)
	}
	if err := r.hydrate(ctx, doc); err != nil {
		return nil, nil, err
	}
	return doc, ev, nil
}

// Verify performs an HONEST, NON-MUTATING stored-hash comparison against the
// content of the current version.
//
// It does NOT read any bytes from storage and writes nothing to the database,
// so it is deliberately non-probative: it only answers "does the caller's expected
// hash match the hash registered for this document's current content?". "verified"
// therefore requires BOTH a non-empty expected hash and a matching stored hash — a
// blank expected hash is never treated as verified (that would be false assurance).
//
// Probative verification, which streams the stored bytes, recomputes their
// SHA-256 and audits the outcome, is VerifyDocumentContent (GLD-021).
func (r *PostgresRepository) Verify(ctx context.Context, id uuid.UUID, expectedSHA256 string) (*Document, bool, error) {
	doc, err := r.Get(ctx, id)
	if err != nil {
		return nil, false, err
	}
	stored := ""
	if doc.CurrentVersion != nil && doc.CurrentVersion.Content != nil {
		stored = doc.CurrentVersion.Content.SHA256
	}
	return doc, hashMatches(stored, expectedSHA256), nil
}

// hashMatches reports whether a caller's expected hash matches the stored hash.
// BOTH must be non-empty — a blank expected hash is never a match, so the check
// cannot produce false assurance.
func hashMatches(stored, expected string) bool {
	return expected != "" && stored != "" && equalFold(stored, expected)
}

// Link creates a typed relationship from the document, delegating to core.
func (r *PostgresRepository) Link(ctx context.Context, in core.LinkInput) (*core.SubjectRelationship, *core.AuditEvent, error) {
	coreRepo, err := core.NewPostgresRepository(r.pool, r.log)
	if err != nil {
		return nil, nil, err
	}
	return coreRepo.LinkSubjects(ctx, in)
}

// SoftDelete logically deletes the document via its governance record and writes an audit event.
func (r *PostgresRepository) SoftDelete(ctx context.Context, id uuid.UUID, operatorID, reason string) (*core.AuditEvent, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin delete document: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Reject deleting an already soft-deleted document (locked is allowed to be retired).
	if _, err := core.EnsureMutableTx(ctx, tx, id, true); err != nil {
		return nil, err
	}
	if _, err := core.SoftDeleteRecordMetadataTx(ctx, tx, id, operatorID); err != nil {
		return nil, err
	}
	ev, err := core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
		SubjectID:   id,
		EventType:   "DOCUMENT_DELETED",
		ActorUserID: operatorID,
		Reason:      reason,
	})
	if err != nil {
		return nil, fmt.Errorf("insert audit_event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit delete document: %w", err)
	}
	return ev, nil
}

// documentSearchSQL picks the query of the scope (case, thing, both or none)
// and sort of filter.
func documentSearchSQL(filter SearchFilter) string {
	scope := scopeAll
	switch {
	case filter.CaseID != nil && filter.ThingID != nil:
		scope = scopeCaseThing
	case filter.CaseID != nil:
		scope = scopeCase
	case filter.ThingID != nil:
		scope = scopeThing
	}
	return sqlkit.SortedQuery(searchDocumentsSQL[scope], filter.Sort, defaultDocumentSort)
}

// documentListRow adds the window total to the document columns for search scanning.
type documentListRow struct {
	Document
	// TotalSize is the capped total of the matches, repeated on every row.
	TotalSize int32 `db:"total_count"`
	// WindowFull reports that the total was counted within a window smaller than the table.
	WindowFull bool `db:"window_full"`
}

// Search runs full-text + filtered search and hydrates the results.
func (r *PostgresRepository) Search(ctx context.Context, filter SearchFilter) (SearchResult, error) {
	args := filter.Record.AddTo(filter.Official.AddTo(filter.Viewer.AddTo(pgx.NamedArgs{
		"count_limit":         sqlkit.CountLimit,
		"query":               filter.Query,
		"text_query":          sqlkit.PrefixTSQuery(filter.Query),
		"document_type_code":  filter.DocumentTypeCode,
		"confidentiality_max": filter.ConfidentialityMax,
		"only_records":        filter.OnlyRecords,
		"only_final":          filter.OnlyFinal,
		"include_deleted":     filter.IncludeDeleted,
		"case_id":             filter.CaseID,
		"thing_id":            filter.ThingID,
		"limit":               filter.Limit,
		"offset":              filter.Offset,
		"scan_window":         sqlkit.ScanWindow,
	}), "official"))
	rows, err := r.pool.Query(ctx, documentSearchSQL(filter), args)
	if err != nil {
		return SearchResult{}, fmt.Errorf("search documents: %w", err)
	}
	listRows, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[documentListRow])
	if err != nil {
		return SearchResult{}, fmt.Errorf("read documents: %w", err)
	}
	result := SearchResult{Documents: make([]*Document, len(listRows))}
	windowFull := false
	for i := range listRows {
		doc := listRows[i].Document
		result.Documents[i] = &doc
		result.TotalSize, windowFull = listRows[i].TotalSize, listRows[i].WindowFull
	}
	result.TotalSize, result.TotalCapped = sqlkit.CapWindowTotal(result.TotalSize, windowFull, filter.Offset, len(listRows), filter.Limit)
	return result, r.hydrateAll(ctx, result.Documents)
}

// ListTypes returns the document type catalogue, by label then code.
func (r *PostgresRepository) ListTypes(ctx context.Context, onlyActive bool) ([]*DocumentType, error) {
	rows, err := r.pool.Query(ctx, listDocumentTypesSQL, pgx.NamedArgs{"only_active": onlyActive})
	if err != nil {
		return nil, fmt.Errorf("list document types: %w", err)
	}
	types, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[DocumentType])
	if err != nil {
		return nil, fmt.Errorf("read document types: %w", err)
	}
	return types, nil
}

// hydrate fills Subject, RecordMetadata, Type and CurrentVersion on a document.
func (r *PostgresRepository) hydrate(ctx context.Context, doc *Document) error {
	return r.hydrateAll(ctx, []*Document{doc})
}

// hydrateAll fills Subject, RecordMetadata, Type and CurrentVersion (with its
// content) on a page of documents in at most five queries, whatever the page size.
func (r *PostgresRepository) hydrateAll(ctx context.Context, docs []*Document) error {
	if len(docs) == 0 {
		return nil
	}
	headers, err := core.GetSubjectHeadersTx(ctx, r.pool, sqlkit.IDsOf(docs, func(d *Document) uuid.UUID { return d.ID }))
	if err != nil {
		return fmt.Errorf("hydrate documents: %w", err)
	}
	types, err := sqlkit.CollectIndexedTx(ctx, r.pool, getDocumentTypesByIDsSQL,
		sqlkit.IDsOf(docs, func(d *Document) uuid.UUID { return d.DocumentTypeID }), func(t *DocumentType) uuid.UUID { return t.ID })
	if err != nil {
		return fmt.Errorf("hydrate document types: %w", err)
	}
	var versionIDs []uuid.UUID
	for _, doc := range docs {
		if doc.CurrentVersionID != nil {
			versionIDs = append(versionIDs, *doc.CurrentVersionID)
		}
	}
	versions, err := sqlkit.CollectIndexedTx(ctx, r.pool, getVersionsByIDsSQL, versionIDs, func(v *Version) uuid.UUID { return v.ID })
	if err != nil {
		return fmt.Errorf("hydrate current versions: %w", err)
	}
	for _, doc := range docs {
		doc.Subject, doc.RecordMetadata, doc.Type = headers.Refs[doc.ID], headers.Metadata[doc.ID], types[doc.DocumentTypeID]
		if doc.CurrentVersionID != nil {
			doc.CurrentVersion = versions[*doc.CurrentVersionID]
		}
	}
	return hydrateVersions(ctx, r.pool, slices.Collect(maps.Values(versions)))
}

// hydrateVersions fills the content blob of every version that has one, in one query.
func hydrateVersions(ctx context.Context, q sqlkit.Querier, versions []*Version) error {
	var blobIDs []uuid.UUID
	for _, v := range versions {
		if v.ContentBlobID != nil {
			blobIDs = append(blobIDs, *v.ContentBlobID)
		}
	}
	blobs, err := sqlkit.CollectIndexedTx(ctx, q, getBlobsByIDsSQL, blobIDs, func(b *ContentBlob) uuid.UUID { return b.ID })
	if err != nil {
		return fmt.Errorf("hydrate content: %w", err)
	}
	for _, v := range versions {
		if v.ContentBlobID != nil {
			v.Content = blobs[*v.ContentBlobID]
		}
	}
	return nil
}

// lockBlobForVersion loads the blob a new version will reference and locks it
// until the commit (see lockBlobForVersionSQL); apperr.ErrNotFound when unknown,
// apperr.ErrInvalidState when its bytes were destroyed (an upload never attached
// within the orphan delay, GLD-045, or an elimination): upload the file again.
func lockBlobForVersion(ctx context.Context, q sqlkit.Querier, id uuid.UUID, operatorID string) (*ContentBlob, error) {
	viewer, err := rights.ViewerTx(ctx, q, operatorID)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, lockBlobForVersionSQL, viewer.AddTo(pgx.NamedArgs{"id": id}))
	if err != nil {
		return nil, err
	}
	locked, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[entitledBlob])
	if err != nil {
		return nil, mapDBError(err)
	}
	if !locked.Entitled {
		// Told apart from an unknown id by nothing: the id alone reveals no content.
		return nil, fmt.Errorf("%w: content blob %s", apperr.ErrNotFound, id)
	}
	blob := &locked.ContentBlob
	if blob.DisposedAt != nil {
		return nil, fmt.Errorf("%w: content %s is no longer stored, upload the file again", apperr.ErrInvalidState, blob.ID)
	}
	return blob, nil
}

// entitledBlob is a blob locked for a new version, with whether the operator
// may attach it (lockBlobForVersionSQL).
type entitledBlob struct {
	ContentBlob
	// Entitled is true when the operator uploaded these bytes or may read a
	// live document holding them.
	Entitled bool `db:"entitled"`
}

// findReusableDocument returns the live document already holding the blob that
// operatorID may read, or nil: content alone never reveals, nor attaches, a
// document the operator cannot read (GLD-049).
func findReusableDocument(ctx context.Context, q sqlkit.Querier, blobID uuid.UUID, operatorID string) (*Document, error) {
	viewer, err := rights.ViewerTx(ctx, q, operatorID)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, findReusableDocumentSQL, viewer.AddTo(pgx.NamedArgs{"content_blob_id": blobID}))
	if err != nil {
		return nil, fmt.Errorf("find reusable document: %w", err)
	}
	doc, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[Document])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, mapDBError(err)
	}
	return doc, nil
}

// getDocumentTypeByCode loads a document type by code using q. Returns ErrNotFound when unknown.
func getDocumentTypeByCode(ctx context.Context, q sqlkit.Querier, code string) (*DocumentType, error) {
	rows, err := q.Query(ctx, getDocumentTypeByCodeSQL, pgx.NamedArgs{"code": code})
	if err != nil {
		return nil, err
	}
	dt, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[DocumentType])
	if err != nil {
		return nil, mapDBError(err)
	}
	return dt, nil
}

// --- small helpers -----------------------------------------------------------

func jsonMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return toLowerHex(a) == toLowerHex(b)
}

func toLowerHex(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'F' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

// mapDBError translates pgx.ErrNoRows to apperr.ErrNotFound and preserves conflict/FK mapping.
func mapDBError(err error) error {
	return sqlkit.MapDBError(err, nil)
}

// documentState is the editable state of a document, every field UpdateInput
// changes; DOCUMENT_METADATA_UPDATED keeps the fields that changed
// (core.ChangedStates, GLD-105).
func documentState(d *Document) map[string]any {
	return map[string]any{
		"title": d.Title, "description": d.Description, "official_date": d.OfficialDate,
		"language": d.Language, "metadata": jsonMap(d.Metadata),
	}
}
