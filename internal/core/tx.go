package core

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/requestid"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
)

// InsertSubjectRefTx inserts a canonical subject_ref row using q (pool or tx).
// Callers must insert the matching record_metadata, domain row and audit event
// in the same transaction; this helper writes no audit event itself.
func InsertSubjectRefTx(ctx context.Context, q sqlkit.Querier, kind SubjectKind, displayLabel, canonicalURL string) (*SubjectRef, error) {
	rows, err := q.Query(ctx, insertSubjectRefSQL, pgx.NamedArgs{
		"kind":          string(kind),
		"display_label": displayLabel,
		"canonical_url": canonicalURL,
	})
	if err != nil {
		return nil, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[SubjectRef])
}

// AssignBusinessRefTx gives subjectID the business reference described by req
// (already normalized by the service) using q, allocating it from the
// namespace counter when req.Allocate is set. It fails with apperr.ErrNotFound for an
// unknown subject, apperr.ErrDeleted for a soft-deleted one (a locked subject may still
// receive a reference: it is identity, not content), and apperr.ErrConflict when the
// subject already has a reference or the (namespace, reference) pair is taken.
// It writes no audit event: the caller records it in the same transaction.
func AssignBusinessRefTx(ctx context.Context, q sqlkit.Querier, subjectID uuid.UUID, req BusinessRefRequest) (*SubjectRef, error) {
	if _, err := EnsureMutableTx(ctx, q, subjectID, true); err != nil {
		return nil, err
	}
	value := req.Value
	if req.Allocate {
		var period string
		var sequence int64
		err := q.QueryRow(ctx, allocateBusinessRefSQL, pgx.NamedArgs{
			"namespace": req.Namespace,
			"time_zone": BusinessRefPeriodTimeZone,
		}).Scan(&period, &sequence)
		if err != nil {
			return nil, fmt.Errorf("allocate business_ref: %w", err)
		}
		value = FormatAllocatedBusinessRef(period, sequence)
	}
	rows, err := q.Query(ctx, assignBusinessRefSQL, pgx.NamedArgs{
		"id":                     subjectID,
		"business_ref":           value,
		"business_ref_namespace": req.Namespace,
	})
	if err != nil {
		return nil, mapBusinessRefConflict(err)
	}
	ref, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[SubjectRef])
	if errors.Is(err, pgx.ErrNoRows) {
		// EnsureMutableTx proved the subject exists, so it already has a reference.
		return nil, fmt.Errorf("%w: subject already has a business reference", apperr.ErrConflict)
	}
	if err != nil {
		return nil, mapBusinessRefConflict(err)
	}
	return ref, nil
}

// mapBusinessRefConflict translates the unique (namespace, business_ref) index
// violation into apperr.ErrConflict.
func mapBusinessRefConflict(err error) error {
	if _, ok := sqlkit.PgErrorWithCode(err, sqlkit.PgUniqueViolation); ok {
		return fmt.Errorf("%w: business reference already in use in this namespace", apperr.ErrConflict)
	}
	return err
}

// InsertRecordMetadataTx inserts the 1:1 governance record for a subject using q,
// with the creator's FULL_CONTROL and the owning unit's MANAGE grants (GLD-048);
// in.NoCreatorGrant leaves the creator out, for what a citizen deposits or files
// on the portal (GLD-086, GLD-101).
func InsertRecordMetadataTx(ctx context.Context, q sqlkit.Querier, in CreateSubjectInput, subjectID uuid.UUID) (*RecordMetadata, error) {
	if in.OwnerOrgID != nil {
		if err := EnsureLiveOrgUnitTx(ctx, q, *in.OwnerOrgID); err != nil {
			return nil, err
		}
	}
	metadata := in.Metadata
	if metadata == nil {
		metadata = map[string]string{}
	}
	rows, err := q.Query(ctx, insertRecordMetadataSQL, pgx.NamedArgs{
		"subject_id":            subjectID,
		"created_by":            in.OperatorID,
		"owner_user_id":         in.OwnerUserID,
		"owner_org_id":          in.OwnerOrgID,
		"confidentiality_level": in.ConfidentialityLevel,
		"retention_until":       in.RetentionUntil,
		"sort_final":            in.SortFinal,
		"metadata":              metadata,
	})
	if err != nil {
		return nil, err
	}
	md, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[RecordMetadata])
	if err != nil {
		return nil, err
	}
	if err := insertCreatorGrantsTx(ctx, q, in, subjectID); err != nil {
		return nil, err
	}
	return md, nil
}

// EnsureLiveOrgUnitTx requires id to name an existing, not dissolved ORG_UNIT
// (the owning unit of a subject, a relationship end, a task assignee): unknown
// or dissolved units are apperr.ErrInvalidInput.
func EnsureLiveOrgUnitTx(ctx context.Context, q sqlkit.Querier, id uuid.UUID) error {
	var dissolved bool
	err := q.QueryRow(ctx, orgUnitDissolvedSQL, pgx.NamedArgs{"id": id}).Scan(&dissolved)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("%w: owning org unit %s does not exist", apperr.ErrInvalidInput, id)
	case err != nil:
		return fmt.Errorf("check owning org unit: %w", err)
	case dissolved:
		return fmt.Errorf("%w: owning org unit %s is dissolved", apperr.ErrInvalidInput, id)
	}
	return nil
}

// ensureLiveOrgUnitEndsTx refuses a relationship end that is a dissolved
// ORG_UNIT: a dissolved unit stays as history but takes no new relationship.
func ensureLiveOrgUnitEndsTx(ctx context.Context, q sqlkit.Querier, ends ...*SubjectRef) error {
	for _, end := range ends {
		if end.Kind != SubjectKindOrgUnit {
			continue
		}
		if err := EnsureLiveOrgUnitTx(ctx, q, end.ID); err != nil {
			return err
		}
	}
	return nil
}

// caseStatusClosed is case_file.status for a closed case (casefile.StatusClosed;
// repeated here because the case domain builds on core).
const caseStatusClosed = 4

// EnsureOpenCaseTx locks the case's governance row (rejecting a locked or
// deleted case) and rejects a closed case (apperr.ErrInvalidState). It guards every
// mutation of what belongs to a case (timeline entries, tasks); the governance
// lock serializes them with the case status changes, which take it too.
func EnsureOpenCaseTx(ctx context.Context, q sqlkit.Querier, caseID uuid.UUID) error {
	if _, err := EnsureMutableTx(ctx, q, caseID, false); err != nil {
		return err
	}
	var status int16
	err := q.QueryRow(ctx, caseStatusSQL, pgx.NamedArgs{"id": caseID}).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: subject %s is not a case", apperr.ErrNotFound, caseID)
	}
	if err != nil {
		return fmt.Errorf("read case status: %w", err)
	}
	if status == caseStatusClosed {
		return fmt.Errorf("%w: a closed case must be reopened before it changes", apperr.ErrInvalidState)
	}
	return nil
}

// InsertAuditEventTx appends an append-only audit event using q. Every domain
// mutation must call this within the same transaction as the mutation itself.
// It also writes the event's outbox entry (GLD-028), so every committed change
// is announced to the outbox consumers and a rolled-back one never is.
func InsertAuditEventTx(ctx context.Context, q sqlkit.Querier, ev AuditEvent) (*AuditEvent, error) {
	var correlation *uuid.UUID
	if ev.CorrelationID != nil && *ev.CorrelationID != uuid.Nil {
		correlation = ev.CorrelationID
	}
	// A change made by an agent says so ("via", GLD-097).
	metadata := withAgentMetadata(ctx, ev.Metadata)
	// Stamp the request id from context when the caller didn't set one explicitly,
	// so the audit trail is correlatable with HTTP access logs.
	requestID := ev.RequestID
	if requestID == "" {
		requestID = requestid.FromContext(ctx)
	}
	rows, err := q.Query(ctx, insertAuditEventSQL, pgx.NamedArgs{
		"subject_id":     ev.SubjectID,
		"event_type":     ev.EventType,
		"actor_user_id":  ev.ActorUserID,
		"before_state":   ev.BeforeState,
		"after_state":    ev.AfterState,
		"reason":         ev.Reason,
		"correlation_id": correlation,
		"request_id":     requestID,
		"metadata":       metadata,
	})
	if err != nil {
		return nil, err
	}
	written, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[AuditEvent])
	if err != nil {
		return nil, err
	}
	if err := insertOutboxEventTx(ctx, q, written); err != nil {
		return nil, fmt.Errorf("insert outbox event: %w", err)
	}
	return written, nil
}

// CheckLinkTx checks that a link could be made, everything LinkSubjectsTx
// checks except the operator's rights and a duplicate: both ends exist and are
// not deleted, the type is active and fits their kinds, no end is a dissolved
// unit. An AI proposal of a link is checked this way when it is made (GLD-030);
// the rights are those of the person who accepts it.
func CheckLinkTx(ctx context.Context, q sqlkit.Querier, in LinkInput) error {
	_, _, _, err := checkLinkTx(ctx, q, in)
	return err
}

// checkLinkTx runs the checks of CheckLinkTx and returns both ends and the type.
func checkLinkTx(ctx context.Context, q sqlkit.Querier, in LinkInput) (*SubjectRef, *SubjectRef, *RelationshipType, error) {
	source, err := GetSubjectRefTx(ctx, q, in.SourceSubjectID)
	if err != nil {
		return nil, nil, nil, err
	}
	target, err := GetSubjectRefTx(ctx, q, in.TargetSubjectID)
	if err != nil {
		return nil, nil, nil, err
	}
	rt, err := GetRelationshipTypeByCodeTx(ctx, q, in.RelationshipTypeCode)
	if err != nil {
		return nil, nil, nil, err
	}
	if !rt.IsActive {
		return nil, nil, nil, fmt.Errorf("%w: relationship type %q is inactive", apperr.ErrInvalidInput, in.RelationshipTypeCode)
	}
	if source.Kind != rt.SourceKind || target.Kind != rt.TargetKind {
		return nil, nil, nil, apperr.ErrKindMismatch
	}
	// A relationship must not reference a soft-deleted subject on either end
	// (locked subjects may still be linked — locking freezes content, not references).
	if _, err := EnsureMutableTx(ctx, q, in.SourceSubjectID, true); err != nil {
		return nil, nil, nil, err
	}
	if _, err := EnsureMutableTx(ctx, q, in.TargetSubjectID, true); err != nil {
		return nil, nil, nil, err
	}
	if err := ensureLiveOrgUnitEndsTx(ctx, q, source, target); err != nil {
		return nil, nil, nil, err
	}
	return source, target, rt, nil
}

// GetRelationshipTypeByCodeTx loads a relationship type by its code using q.
// Returns apperr.ErrNotFound when the code is unknown.
func GetRelationshipTypeByCodeTx(ctx context.Context, q sqlkit.Querier, code string) (*RelationshipType, error) {
	rows, err := q.Query(ctx, getRelationshipTypeByCodeSQL, pgx.NamedArgs{"code": code})
	if err != nil {
		return nil, err
	}
	rt, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[RelationshipType])
	if err != nil {
		return nil, mapNotFound(err)
	}
	return rt, nil
}

// GetSubjectRefTx loads a subject_ref by id using q. Returns apperr.ErrNotFound when absent.
func GetSubjectRefTx(ctx context.Context, q sqlkit.Querier, id uuid.UUID) (*SubjectRef, error) {
	rows, err := q.Query(ctx, getSubjectRefSQL, pgx.NamedArgs{"id": id})
	if err != nil {
		return nil, err
	}
	ref, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[SubjectRef])
	if err != nil {
		return nil, mapNotFound(err)
	}
	return ref, nil
}

// GetRecordMetadataTx loads the governance record for a subject using q. Returns apperr.ErrNotFound when absent.
func GetRecordMetadataTx(ctx context.Context, q sqlkit.Querier, subjectID uuid.UUID) (*RecordMetadata, error) {
	rows, err := q.Query(ctx, getRecordMetadataSQL, pgx.NamedArgs{"subject_id": subjectID})
	if err != nil {
		return nil, err
	}
	md, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[RecordMetadata])
	if err != nil {
		return nil, mapNotFound(err)
	}
	return md, nil
}

// UpdateSubjectLabelTx keeps the canonical subject_ref.display_label in sync with
// a domain entity's human label (e.g. a document title) within the same transaction.
func UpdateSubjectLabelTx(ctx context.Context, q sqlkit.Querier, subjectID uuid.UUID, label string) error {
	_, err := q.Exec(ctx, updateSubjectRefLabelSQL, pgx.NamedArgs{
		"id":            subjectID,
		"display_label": label,
	})
	return err
}

// GetRecordMetadataForUpdateTx loads a subject's governance record and locks the
// row for the current transaction (SELECT ... FOR UPDATE). Returns apperr.ErrNotFound when absent.
func GetRecordMetadataForUpdateTx(ctx context.Context, q sqlkit.Querier, subjectID uuid.UUID) (*RecordMetadata, error) {
	rows, err := q.Query(ctx, getRecordMetadataForUpdateSQL, pgx.NamedArgs{"subject_id": subjectID})
	if err != nil {
		return nil, err
	}
	md, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[RecordMetadata])
	if err != nil {
		return nil, mapNotFound(err)
	}
	return md, nil
}

// EnsureMutableTx loads a subject's governance row FOR UPDATE and rejects the
// mutation when the record is soft-deleted (apperr.ErrDeleted) or, unless allowLocked,
// locked (apperr.ErrLocked). It returns the locked row so callers can reuse it. This is
// the single lifecycle guard used by every mutating path (update, finalize,
// delete, link) so the "no writes to locked/deleted records" invariant is real
// and enforced atomically.
func EnsureMutableTx(ctx context.Context, q sqlkit.Querier, subjectID uuid.UUID, allowLocked bool) (*RecordMetadata, error) {
	md, err := GetRecordMetadataForUpdateTx(ctx, q, subjectID)
	if err != nil {
		return nil, err
	}
	if md.DeletedAt != nil {
		return nil, apperr.ErrDeleted
	}
	if !allowLocked && md.IsLocked {
		return nil, apperr.ErrLocked
	}
	return md, nil
}

// EnsureEditableTx is EnsureMutableTx (not locked) for an edit of a subject's
// fields, which also moves its version (GLD-106): with expectedVersion set, a
// record whose version changed since the client read it answers
// apperr.ErrStaleVersion; the version is then increased, so another edit based on the
// previous one is refused in turn.
func EnsureEditableTx(ctx context.Context, q sqlkit.Querier, subjectID uuid.UUID, expectedVersion *int32, operatorID string) (*RecordMetadata, error) {
	md, err := EnsureMutableTx(ctx, q, subjectID, false)
	if err != nil {
		return nil, err
	}
	if expectedVersion != nil && *expectedVersion != md.Version {
		return nil, fmt.Errorf("%w: edited from version %d, now %d", apperr.ErrStaleVersion, *expectedVersion, md.Version)
	}
	rows, err := q.Query(ctx, bumpRecordVersionSQL, pgx.NamedArgs{"subject_id": subjectID, "operator_id": operatorID})
	if err != nil {
		return nil, err
	}
	md, err = pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[RecordMetadata])
	if err != nil {
		return nil, mapNotFound(err)
	}
	return md, nil
}

// LockRecordMetadataTx sets the immutable flag on a subject's governance record using q,
// stamping locked_at/locked_by and incrementing version. It writes no audit
// event: the caller records the business event in the same transaction.
func LockRecordMetadataTx(ctx context.Context, q sqlkit.Querier, subjectID uuid.UUID, operatorID string) (*RecordMetadata, error) {
	rows, err := q.Query(ctx, lockRecordMetadataSQL, pgx.NamedArgs{
		"subject_id":  subjectID,
		"operator_id": operatorID,
	})
	if err != nil {
		return nil, err
	}
	md, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[RecordMetadata])
	if err != nil {
		return nil, mapNotFound(err)
	}
	return md, nil
}

// SoftDeleteRecordMetadataTx logically deletes a subject's governance record using q,
// stamping deleted_at/deleted_by and incrementing version; no row is removed.
// It writes no audit event: the caller records it in the same transaction.
func SoftDeleteRecordMetadataTx(ctx context.Context, q sqlkit.Querier, subjectID uuid.UUID, operatorID string) (*RecordMetadata, error) {
	rows, err := q.Query(ctx, softDeleteRecordMetadataSQL, pgx.NamedArgs{
		"subject_id":  subjectID,
		"operator_id": operatorID,
	})
	if err != nil {
		return nil, err
	}
	md, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[RecordMetadata])
	if err != nil {
		return nil, mapNotFound(err)
	}
	return md, nil
}

// LinkSubjectsAsServerTx is LinkSubjectsTx without the operator's access
// check: the server links on its own authority after checking the right
// itself (a citizen's answer on the portal attaches its documents to its own
// request, GLD-086). Never call it with a level the caller has not checked.
func LinkSubjectsAsServerTx(ctx context.Context, q sqlkit.Querier, in LinkInput) (*SubjectRelationship, error) {
	return linkSubjectsTx(ctx, q, in, false)
}

// LinkSubjectsTx validates kind compatibility and inserts a typed relationship using q.
// It enforces (via the DB partial unique index) that no identical open edge exists;
// an ended edge (valid_to set) does not block a new one.
//
// It fails with apperr.ErrNotFound for an unknown subject or type code, apperr.ErrInvalidInput
// for an inactive type, apperr.ErrKindMismatch when the subject kinds differ from the
// type's, apperr.ErrDeleted when either end is soft-deleted (locked subjects may still
// be linked), apperr.ErrInvalidInput when either end is a dissolved ORG_UNIT and
// apperr.ErrConflict for a duplicate open edge. It writes no audit
// event: the caller records RELATIONSHIP_LINKED in the same transaction.
func LinkSubjectsTx(ctx context.Context, q sqlkit.Querier, in LinkInput) (*SubjectRelationship, error) {
	return linkSubjectsTx(ctx, q, in, true)
}

// linkSubjectsTx links, checking the operator's access when checkAccess.
func linkSubjectsTx(ctx context.Context, q sqlkit.Querier, in LinkInput, checkAccess bool) (*SubjectRelationship, error) {
	source, target, rt, err := checkLinkTx(ctx, q, in)
	if err != nil {
		return nil, err
	}
	if checkAccess {
		if err := ensureLinkAccessTx(ctx, q, in.OperatorID, source.ID, target.ID, rt.Code); err != nil {
			return nil, err
		}
	}
	rows, err := q.Query(ctx, insertSubjectRelationshipSQL, pgx.NamedArgs{
		"source_subject_id":    in.SourceSubjectID,
		"target_subject_id":    in.TargetSubjectID,
		"relationship_type_id": rt.ID,
		"role_detail":          in.RoleDetail,
		"valid_from":           in.ValidFrom,
		"created_by":           in.OperatorID,
	})
	if err != nil {
		return nil, mapConflict(err)
	}
	// pgx reports statement errors (e.g. the unique violation) when rows are
	// read, not by Query, so the conflict mapping must apply here too.
	rel, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[SubjectRelationship])
	if err != nil {
		return nil, mapConflict(err)
	}
	rel.Source = source
	rel.Target = target
	rel.RelationshipType = rt
	return rel, nil
}

// SubjectHeaders are the identities and governance records of a page of
// subjects, indexed by subject id.
type SubjectHeaders struct {
	// Refs are the subject_ref rows.
	Refs map[uuid.UUID]*SubjectRef
	// Metadata are the record_metadata rows.
	Metadata map[uuid.UUID]*RecordMetadata
}

// GetSubjectHeadersTx loads the subject_ref and record_metadata of ids in two
// queries. A missing subject is apperr.ErrNotFound.
func GetSubjectHeadersTx(ctx context.Context, q sqlkit.Querier, ids []uuid.UUID) (SubjectHeaders, error) {
	refs, err := sqlkit.CollectIndexedTx(ctx, q, getSubjectRefsByIDsSQL, ids, func(r *SubjectRef) uuid.UUID { return r.ID })
	if err != nil {
		return SubjectHeaders{}, fmt.Errorf("load subjects: %w", err)
	}
	mds, err := sqlkit.CollectIndexedTx(ctx, q, getRecordMetadataByIDsSQL, ids, func(m *RecordMetadata) uuid.UUID { return m.SubjectID })
	if err != nil {
		return SubjectHeaders{}, fmt.Errorf("load governance: %w", err)
	}
	return SubjectHeaders{Refs: refs, Metadata: mds}, nil
}
