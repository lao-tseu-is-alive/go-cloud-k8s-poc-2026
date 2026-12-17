package core

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// PostgresRepository implements Repository with pgx. Row scanning uses pgx named
// scanning driven by the `db` tags on the model structs.
type PostgresRepository struct {
	pool *pgxpool.Pool
	log  *slog.Logger
}

// NewPostgresRepository builds a PostgresRepository from a connection pool. A nil logger falls back to slog.Default.
func NewPostgresRepository(pool *pgxpool.Pool, log *slog.Logger) (*PostgresRepository, error) {
	if pool == nil {
		return nil, fmt.Errorf("%w: PostgreSQL pool is required", apperr.ErrInvalidInput)
	}
	if log == nil {
		log = slog.Default()
	}
	return &PostgresRepository{pool: pool, log: log}, nil
}

// Pool exposes the underlying connection pool so other domain repositories in the
// same bundle can share a single pool and compose transactions with core helpers.
func (r *PostgresRepository) Pool() *pgxpool.Pool { return r.pool }

// CreateSubject inserts a subject_ref + its record_metadata and writes a SUBJECT_CREATED audit event, all in one transaction.
func (r *PostgresRepository) CreateSubject(ctx context.Context, in CreateSubjectInput) (*SubjectRef, *RecordMetadata, *AuditEvent, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("begin create subject: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ref, err := InsertSubjectRefTx(ctx, tx, in.Kind, in.DisplayLabel, in.CanonicalURL)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("insert subject_ref: %w", err)
	}
	md, err := InsertRecordMetadataTx(ctx, tx, in, ref.ID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("insert record_metadata: %w", err)
	}
	after := map[string]any{"kind": string(ref.Kind), "display_label": ref.DisplayLabel}
	if !in.BusinessRef.IsZero() {
		if ref, err = AssignBusinessRefTx(ctx, tx, ref.ID, in.BusinessRef); err != nil {
			return nil, nil, nil, err
		}
		after["business_ref"] = ref.BusinessRef
		after["business_ref_namespace"] = ref.BusinessRefNamespace
	}
	ev, err := InsertAuditEventTx(ctx, tx, AuditEvent{
		SubjectID:   ref.ID,
		EventType:   "SUBJECT_CREATED",
		ActorUserID: in.OperatorID,
		AfterState:  after,
	})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("insert audit_event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, nil, fmt.Errorf("commit create subject: %w", err)
	}
	return ref, md, ev, nil
}

// GetSubject loads a subject_ref by id.
func (r *PostgresRepository) GetSubject(ctx context.Context, id uuid.UUID) (*SubjectRef, error) {
	return GetSubjectRefTx(ctx, r.pool, id)
}

// GetRecordMetadata loads the governance record for a subject.
func (r *PostgresRepository) GetRecordMetadata(ctx context.Context, subjectID uuid.UUID) (*RecordMetadata, error) {
	rows, err := r.pool.Query(ctx, getRecordMetadataSQL, pgx.NamedArgs{"subject_id": subjectID})
	if err != nil {
		return nil, fmt.Errorf("get record_metadata: %w", err)
	}
	md, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[RecordMetadata])
	if err != nil {
		return nil, mapNotFound(err)
	}
	return md, nil
}

// AssignBusinessRef gives an existing subject its business reference and writes
// a BUSINESS_REF_ASSIGNED audit event in the same transaction.
func (r *PostgresRepository) AssignBusinessRef(ctx context.Context, subjectID uuid.UUID, req BusinessRefRequest, operatorID, reason string) (*SubjectRef, *AuditEvent, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("begin assign business_ref: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ref, err := AssignBusinessRefTx(ctx, tx, subjectID, req)
	if err != nil {
		return nil, nil, err
	}
	ev, err := InsertAuditEventTx(ctx, tx, AuditEvent{
		SubjectID:   subjectID,
		EventType:   "BUSINESS_REF_ASSIGNED",
		ActorUserID: operatorID,
		Reason:      reason,
		AfterState: map[string]any{
			"business_ref":           ref.BusinessRef,
			"business_ref_namespace": ref.BusinessRefNamespace,
			"allocated":              req.Allocate,
		},
	})
	if err != nil {
		return nil, nil, fmt.Errorf("insert audit_event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("commit assign business_ref: %w", err)
	}
	return ref, ev, nil
}

// LookupSubjects returns at most limit subjects whose business reference
// matches filter exactly, oldest first.
func (r *PostgresRepository) LookupSubjects(ctx context.Context, filter LookupFilter, limit int) ([]*SubjectRef, error) {
	rows, err := r.pool.Query(ctx, lookupSubjectsByBusinessRefSQL, filter.Viewer.AddTo(pgx.NamedArgs{
		"business_ref":           filter.BusinessRef,
		"business_ref_namespace": filter.Namespace,
		"kind":                   string(filter.Kind),
		"limit":                  limit,
	}))
	if err != nil {
		return nil, fmt.Errorf("lookup subjects: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[SubjectRef])
}

// LinkSubjects validates and creates a typed relationship and writes a RELATIONSHIP_LINKED audit event.
func (r *PostgresRepository) LinkSubjects(ctx context.Context, in LinkInput) (*SubjectRelationship, *AuditEvent, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("begin link subjects: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rel, err := LinkSubjectsTx(ctx, tx, in)
	if err != nil {
		return nil, nil, err
	}
	ev, err := InsertAuditEventTx(ctx, tx, LinkedEvent(in, rel))
	if err != nil {
		return nil, nil, fmt.Errorf("insert audit_event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("commit link subjects: %w", err)
	}
	return rel, ev, nil
}

// UnlinkSubjects soft-deletes a relationship and writes a RELATIONSHIP_UNLINKED audit event.
func (r *PostgresRepository) UnlinkSubjects(ctx context.Context, relationshipID uuid.UUID, operatorID, reason string) (*SubjectRelationship, *AuditEvent, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("begin unlink subjects: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, err := lockRelationshipTx(ctx, tx, relationshipID)
	if err != nil {
		return nil, nil, err
	}
	if err := ensureRelationshipChangeAccessTx(ctx, tx, operatorID, current); err != nil {
		return nil, nil, err
	}
	rows, err := tx.Query(ctx, softDeleteRelationshipSQL, pgx.NamedArgs{
		"id":          relationshipID,
		"operator_id": operatorID,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("soft delete relationship: %w", err)
	}
	rel, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[SubjectRelationship])
	if err != nil {
		return nil, nil, mapNotFound(err)
	}
	ev, err := InsertAuditEventTx(ctx, tx, AuditEvent{
		SubjectID:   rel.SourceSubjectID,
		EventType:   "RELATIONSHIP_UNLINKED",
		ActorUserID: operatorID,
		Reason:      reason,
		BeforeState: map[string]any{"relationship_id": rel.ID.String()},
	})
	if err != nil {
		return nil, nil, fmt.Errorf("insert audit_event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("commit unlink subjects: %w", err)
	}
	return rel, ev, nil
}

// EndRelationship sets valid_to on an open relationship and writes a
// RELATIONSHIP_ENDED audit event in the same transaction; the returned edge is
// hydrated with its subjects and type.
func (r *PostgresRepository) EndRelationship(ctx context.Context, in EndInput) (*SubjectRelationship, *AuditEvent, error) {
	var rel *SubjectRelationship
	var ev *AuditEvent
	err := sqlkit.InTx(ctx, r.pool, "end relationship", func(tx pgx.Tx) error {
		var err error
		rel, ev, err = EndRelationshipTx(ctx, tx, in)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	if err := r.hydrateRelationships(ctx, []*SubjectRelationship{rel}); err != nil {
		return nil, nil, err
	}
	return rel, ev, nil
}

// lockOpenRelationshipTx locks the edge and checks it can be ended: it must
// exist, not be unlinked (apperr.ErrNotFound) and have no end yet (apperr.ErrInvalidState).
// An explicit end before the start of validity is apperr.ErrInvalidInput.
func lockOpenRelationshipTx(ctx context.Context, q sqlkit.Querier, in EndInput) (*SubjectRelationship, error) {
	rel, err := lockRelationshipTx(ctx, q, in.RelationshipID)
	if err != nil {
		return nil, err
	}
	switch {
	case rel.ValidTo != nil:
		return nil, fmt.Errorf("%w: the relationship already ended at %s", apperr.ErrInvalidState, rel.ValidTo.UTC().Format(time.RFC3339))
	case in.ValidTo != nil && rel.ValidFrom != nil && in.ValidTo.Before(*rel.ValidFrom):
		return nil, fmt.Errorf("%w: valid_to precedes valid_from", apperr.ErrInvalidInput)
	}
	return rel, nil
}

// LinkedEvent is the RELATIONSHIP_LINKED audit event of a new relationship,
// written on its source subject.
func LinkedEvent(in LinkInput, rel *SubjectRelationship) AuditEvent {
	return AuditEvent{
		SubjectID:   in.SourceSubjectID,
		EventType:   "RELATIONSHIP_LINKED",
		ActorUserID: in.OperatorID,
		AfterState: map[string]any{
			"relationship_id": rel.ID.String(),
			"type":            in.RelationshipTypeCode,
			"target":          in.TargetSubjectID.String(),
		},
	}
}

// EndRelationshipTx ends an open relationship (valid_to, kept as history) and
// writes RELATIONSHIP_ENDED on its source subject using q.
func EndRelationshipTx(ctx context.Context, q sqlkit.Querier, in EndInput) (*SubjectRelationship, *AuditEvent, error) {
	current, err := lockOpenRelationshipTx(ctx, q, in)
	if err != nil {
		return nil, nil, err
	}
	if err := ensureRelationshipChangeAccessTx(ctx, q, in.OperatorID, current); err != nil {
		return nil, nil, err
	}
	rows, err := q.Query(ctx, endRelationshipSQL, pgx.NamedArgs{"id": in.RelationshipID, "valid_to": in.ValidTo})
	if err != nil {
		return nil, nil, mapValidityOrder(err)
	}
	rel, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[SubjectRelationship])
	if err != nil {
		return nil, nil, mapValidityOrder(err)
	}
	ev, err := InsertAuditEventTx(ctx, q, AuditEvent{
		SubjectID:   rel.SourceSubjectID,
		EventType:   "RELATIONSHIP_ENDED",
		ActorUserID: in.OperatorID,
		Reason:      in.Reason,
		BeforeState: map[string]any{"relationship_id": current.ID.String(), "valid_to": nil},
		AfterState: map[string]any{
			"relationship_id": rel.ID.String(),
			"target":          rel.TargetSubjectID.String(),
			"valid_to":        rel.ValidTo.UTC().Format(time.RFC3339Nano),
		},
	})
	if err != nil {
		return nil, nil, fmt.Errorf("insert audit_event: %w", err)
	}
	return rel, ev, nil
}

// lockRelationshipTx locks a relationship that is not soft-deleted (ended ones
// included); an unknown or unlinked one is apperr.ErrNotFound.
func lockRelationshipTx(ctx context.Context, q sqlkit.Querier, id uuid.UUID) (*SubjectRelationship, error) {
	rows, err := q.Query(ctx, getRelationshipForUpdateSQL, pgx.NamedArgs{"id": id})
	if err != nil {
		return nil, fmt.Errorf("lock relationship: %w", err)
	}
	rel, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[SubjectRelationship])
	if err != nil {
		return nil, mapNotFound(err)
	}
	if rel.DeletedAt != nil {
		return nil, apperr.ErrNotFound
	}
	return rel, nil
}

// mapValidityOrder translates the validity-order CHECK violation (the default
// end, now, precedes a future valid_from) into apperr.ErrInvalidInput.
func mapValidityOrder(err error) error {
	if _, ok := sqlkit.PgErrorWithCode(err, sqlkit.PgCheckViolation); ok {
		return fmt.Errorf("%w: valid_to precedes valid_from", apperr.ErrInvalidInput)
	}
	return fmt.Errorf("end relationship: %w", err)
}

// AppendAuditEvent writes a standalone audit event outside any domain transaction.
func (r *PostgresRepository) AppendAuditEvent(ctx context.Context, ev AuditEvent) (*AuditEvent, error) {
	return InsertAuditEventTx(ctx, r.pool, ev)
}

// relationshipListRow adds the window total to the base relationship columns for search scanning.
type relationshipListRow struct {
	SubjectRelationship
	// TotalSize is the capped count of the matches (sqlkit.CappedPageSQL), repeated on every row.
	TotalSize int32 `db:"total_count"`
}

// ListRelationships returns a sorted page of the relationships of a subject, hydrated with subject refs and types.
func (r *PostgresRepository) ListRelationships(ctx context.Context, filter RelationshipFilter) (RelationshipResult, error) {
	rows, err := r.pool.Query(ctx, sqlkit.SortedQuery(listRelationshipsSQL, filter.Sort, defaultRelationshipSort), filter.Viewer.AddTo(pgx.NamedArgs{
		"count_limit":            sqlkit.CountLimit,
		"subject_id":             filter.SubjectID,
		"outgoing":               filter.Outgoing || filter.BothDirections,
		"incoming":               !filter.Outgoing || filter.BothDirections,
		"relationship_type_code": filter.RelationshipTypeCode,
		"other_case_status":      filter.OtherCaseStatus,
		"other_type_code":        filter.OtherTypeCode,
		"other_year_from":        filter.OtherYearFrom,
		"other_year_to":          filter.OtherYearTo,
		"other_query":            filter.OtherQuery,
		"limit":                  filter.Limit,
		"offset":                 filter.Offset,
	}))
	if err != nil {
		return RelationshipResult{}, fmt.Errorf("list relationships: %w", err)
	}
	listRows, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[relationshipListRow])
	if err != nil {
		return RelationshipResult{}, fmt.Errorf("read relationships: %w", err)
	}
	result := RelationshipResult{Relationships: make([]*SubjectRelationship, len(listRows))}
	for i := range listRows {
		rel := listRows[i].SubjectRelationship
		result.Relationships[i] = &rel
		result.TotalSize = listRows[i].TotalSize
	}
	if err := r.hydrateRelationships(ctx, result.Relationships); err != nil {
		return RelationshipResult{}, err
	}
	if filter.IncludeDetails && len(result.Relationships) > 0 {
		if err := r.attachRelatedDetails(ctx, result.Relationships, filter.SubjectID); err != nil {
			return RelationshipResult{}, err
		}
	}
	result.TotalSize, result.TotalCapped = sqlkit.CapTotal(result.TotalSize)
	return result, nil
}

// hydrateRelationships fills Source, Target and RelationshipType for each edge using two batch queries.
func (r *PostgresRepository) hydrateRelationships(ctx context.Context, rels []*SubjectRelationship) error {
	if len(rels) == 0 {
		return nil
	}
	subjectIDs := make([]uuid.UUID, 0, len(rels)*2)
	typeIDs := make([]uuid.UUID, 0, len(rels))
	for _, rel := range rels {
		subjectIDs = append(subjectIDs, rel.SourceSubjectID, rel.TargetSubjectID)
		typeIDs = append(typeIDs, rel.RelationshipTypeID)
	}

	subjectRows, err := r.pool.Query(ctx, getSubjectRefsByIDsSQL, pgx.NamedArgs{"ids": subjectIDs})
	if err != nil {
		return fmt.Errorf("hydrate subjects: %w", err)
	}
	subjects, err := pgx.CollectRows(subjectRows, pgx.RowToAddrOfStructByNameLax[SubjectRef])
	if err != nil {
		return fmt.Errorf("read hydrate subjects: %w", err)
	}
	subjectByID := make(map[uuid.UUID]*SubjectRef, len(subjects))
	for _, s := range subjects {
		subjectByID[s.ID] = s
	}

	typeRows, err := r.pool.Query(ctx, getRelationshipTypesByIDsSQL, pgx.NamedArgs{"ids": typeIDs})
	if err != nil {
		return fmt.Errorf("hydrate relationship types: %w", err)
	}
	types, err := pgx.CollectRows(typeRows, pgx.RowToAddrOfStructByNameLax[RelationshipType])
	if err != nil {
		return fmt.Errorf("read hydrate relationship types: %w", err)
	}
	typeByID := make(map[uuid.UUID]*RelationshipType, len(types))
	for _, t := range types {
		typeByID[t.ID] = t
	}

	for _, rel := range rels {
		rel.Source = subjectByID[rel.SourceSubjectID]
		rel.Target = subjectByID[rel.TargetSubjectID]
		rel.RelationshipType = typeByID[rel.RelationshipTypeID]
	}
	return nil
}

// ListRelationshipTypes returns the catalogue of relationship types, optionally filtered, by label then code.
func (r *PostgresRepository) ListRelationshipTypes(ctx context.Context, onlyActive bool, sourceKind, targetKind SubjectKind) ([]*RelationshipType, error) {
	rows, err := r.pool.Query(ctx, listRelationshipTypesSQL, pgx.NamedArgs{
		"only_active": onlyActive,
		"source_kind": string(sourceKind),
		"target_kind": string(targetKind),
	})
	if err != nil {
		return nil, fmt.Errorf("list relationship types: %w", err)
	}
	types, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[RelationshipType])
	if err != nil {
		return nil, fmt.Errorf("read relationship types: %w", err)
	}
	return types, nil
}

// auditListRow adds the window total to the base audit columns for search scanning.
type auditListRow struct {
	AuditEvent
	// TotalSize is the COUNT(*) OVER () window total, repeated on every row.
	TotalSize int32 `db:"total_count"`
}

// ListAuditEvents returns a page of audit events for a subject, newest first.
func (r *PostgresRepository) ListAuditEvents(ctx context.Context, filter AuditFilter) (AuditResult, error) {
	rows, err := r.pool.Query(ctx, listAuditEventsSQL, pgx.NamedArgs{
		"subject_id": filter.SubjectID,
		"event_type": filter.EventType,
		"from":       filter.From,
		"to":         filter.To,
		"limit":      filter.Limit,
		"offset":     filter.Offset,
	})
	if err != nil {
		return AuditResult{}, fmt.Errorf("list audit events: %w", err)
	}
	listRows, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[auditListRow])
	if err != nil {
		return AuditResult{}, fmt.Errorf("read audit events: %w", err)
	}
	result := AuditResult{Events: make([]*AuditEvent, len(listRows))}
	for i := range listRows {
		ev := listRows[i].AuditEvent
		result.Events[i] = &ev
		result.TotalSize = listRows[i].TotalSize
	}
	return result, nil
}

// mapNotFound translates pgx.ErrNoRows to the domain apperr.ErrNotFound.
func mapNotFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	return err
}

// mapConflict translates a unique-violation into apperr.ErrConflict and a foreign-key violation into apperr.ErrNotFound.
func mapConflict(err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pgErr.Code {
		case sqlkit.PgUniqueViolation:
			return fmt.Errorf("%w: an open relationship of this type already links the subjects", apperr.ErrConflict)
		case sqlkit.PgForeignKeyViolation:
			return fmt.Errorf("%w: referenced subject or type does not exist", apperr.ErrNotFound)
		}
	}
	return err
}

// ListAccessAudit returns a page of the access log (rights.ListAccessAudit).
func (r *PostgresRepository) ListAccessAudit(ctx context.Context, filter rights.AccessAuditFilter) (rights.AccessAuditResult, error) {
	return rights.ListAccessAudit(ctx, r.pool, filter)
}

// RelationshipTypeCode returns the type code of relationship id, apperr.ErrNotFound
// when there is no such relationship.
func (r *PostgresRepository) RelationshipTypeCode(ctx context.Context, id uuid.UUID) (string, error) {
	var code string
	if err := r.pool.QueryRow(ctx, relationshipCodeSQL, pgx.NamedArgs{"id": id}).Scan(&code); err != nil {
		return "", sqlkit.MapDBError(err, nil)
	}
	return code, nil
}

// relationshipCodeSQL reads the type code of a relationship.
const relationshipCodeSQL = `
SELECT rt.code FROM subject_relationship r JOIN relationship_type rt ON rt.id = r.relationship_type_id WHERE r.id = @id;`
