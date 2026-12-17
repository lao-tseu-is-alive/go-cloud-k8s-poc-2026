package timeline

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/casefile/guard"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// EnsureNoDraftsTx fails with apperr.ErrInvalidState when the case still has
// draft entries. The case lifecycle calls it before closing a case: a draft
// must be validated, locked or withdrawn first, never frozen half-written.
func EnsureNoDraftsTx(ctx context.Context, q sqlkit.Querier, caseID uuid.UUID) error {
	drafts, err := countDraftsTx(ctx, q, caseID)
	if err != nil {
		return err
	}
	if drafts > 0 {
		return fmt.Errorf("%w: the case has %d draft timeline entries; validate, lock or withdraw them before closing it", apperr.ErrInvalidState, drafts)
	}
	return nil
}

// countDraftsTx counts the draft entries of a case.
func countDraftsTx(ctx context.Context, q sqlkit.Querier, caseID uuid.UUID) (int32, error) {
	var drafts int32
	if err := q.QueryRow(ctx, countDraftsSQL, pgx.NamedArgs{"case_id": caseID}).Scan(&drafts); err != nil {
		return 0, fmt.Errorf("count timeline drafts: %w", err)
	}
	return drafts, nil
}

// RecordSystemEntryTx records a server-written entry in a case timeline, born
// locked, and writes its TIMELINE_ENTRY_ADDED audit event on the case, in the
// caller's transaction. It does not check the case status: the caller is the
// server reacting to a change it has already validated.
func RecordSystemEntryTx(ctx context.Context, q sqlkit.Querier, in SystemEntry) (*Entry, error) {
	if in.CaseID == uuid.Nil || in.Body == "" {
		return nil, fmt.Errorf("%w: a system entry needs a case and a body", apperr.ErrInvalidInput)
	}
	if in.Type == TypeUnspecified {
		in.Type = TypeSystem
	}
	if !in.Type.Valid() || in.Type == TypeAIProposal {
		return nil, fmt.Errorf("%w: a server-written entry cannot be of type %s", apperr.ErrInvalidInput, in.Type)
	}
	e, err := collectEntry(q.Query(ctx, insertSystemEntrySQL, pgx.NamedArgs{
		"entry_type":  int16(in.Type),
		"case_id":     in.CaseID,
		"title":       in.Title,
		"body":        in.Body,
		"metadata":    jsonMap(in.Metadata),
		"operator_id": in.OperatorID,
	}))
	if err != nil {
		return nil, err
	}
	if _, err := auditTx(ctx, q, e, "TIMELINE_ENTRY_ADDED", in.OperatorID, "", nil, entryState(e)); err != nil {
		return nil, err
	}
	return e, nil
}

// lockCaseForEntryTx locks an open case (guard.EnsureOpenCaseTx) and requires
// CONTRIBUTE on it to add an entry, or the level reading audience if higher.
func lockCaseForEntryTx(ctx context.Context, q sqlkit.Querier, caseID uuid.UUID, operatorID string, audience Visibility) error {
	if err := guard.EnsureOpenCaseTx(ctx, q, caseID); err != nil {
		return err
	}
	return rights.EnsureAccessTx(ctx, q, operatorID, caseID, max(rights.LevelContribute, audience.Needs()))
}

// lockDraftTx locks the entry's case (see guard.EnsureOpenCaseTx), requires the
// operator's level need on it, then locks the entry itself and rejects an entry
// that is no longer a draft. The case is locked first, in the same order as
// entry creation, to avoid lock inversions.
func lockDraftTx(ctx context.Context, q sqlkit.Querier, id uuid.UUID, operatorID string, need rights.Level) (*Entry, error) {
	current, err := collectEntry(q.Query(ctx, getEntrySQL, pgx.NamedArgs{"id": id}))
	if err != nil {
		return nil, err
	}
	if err := guard.EnsureOpenCaseTx(ctx, q, current.CaseID); err != nil {
		return nil, err
	}
	if current.CreatedBy != operatorID {
		need = max(need, current.Visibility.Needs()) // an entry beyond the operator's audience stays out of reach
	}
	if err := rights.EnsureAccessTx(ctx, q, operatorID, current.CaseID, need); err != nil {
		return nil, err
	}
	e, err := collectEntry(q.Query(ctx, getEntryForUpdateSQL, pgx.NamedArgs{"id": id}))
	if err != nil {
		return nil, err
	}
	if e.Status != StatusDraft {
		return nil, fmt.Errorf("%w: a %s timeline entry is immutable; create a correction instead", apperr.ErrInvalidState, e.Status)
	}
	return e, nil
}

// citeDocumentTx links a document to a draft entry. The document must be a
// live DOCUMENT subject; when no open CASE_HAS_DOCUMENT edge links it to the
// case yet, one is created and audited (RELATIONSHIP_LINKED) in the same
// transaction. A document already cited by the entry is apperr.ErrConflict.
func citeDocumentTx(ctx context.Context, q sqlkit.Querier, e *Entry, documentID uuid.UUID, operatorID string) error {
	ref, err := core.GetSubjectRefTx(ctx, q, documentID)
	if err != nil {
		return err
	}
	if ref.Kind != core.SubjectKindDocument {
		return fmt.Errorf("%w: subject %s is a %s, not a document", apperr.ErrInvalidInput, documentID, ref.Kind)
	}
	if _, err := core.EnsureMutableTx(ctx, q, documentID, true); err != nil {
		return err
	}
	if err := ensureCaseHasDocumentTx(ctx, q, e.CaseID, documentID, operatorID); err != nil {
		return err
	}
	var linkID uuid.UUID
	err = q.QueryRow(ctx, insertLinkSQL, pgx.NamedArgs{
		"entry_id":    e.ID,
		"document_id": documentID,
		"operator_id": operatorID,
	}).Scan(&linkID)
	if isUniqueViolation(err) {
		return fmt.Errorf("%w: the document is already cited by this entry", apperr.ErrConflict)
	}
	return mapDBError(err)
}

// ensureCaseHasDocumentTx links the document to the case when no open
// CASE_HAS_DOCUMENT edge exists, auditing it as CoreService.LinkSubjects does.
func ensureCaseHasDocumentTx(ctx context.Context, q sqlkit.Querier, caseID, documentID uuid.UUID, operatorID string) error {
	var linked bool
	if err := q.QueryRow(ctx, caseHasDocumentSQL, pgx.NamedArgs{"case_id": caseID, "document_id": documentID}).Scan(&linked); err != nil {
		return fmt.Errorf("check case document: %w", err)
	}
	if linked {
		return nil
	}
	rel, err := core.LinkSubjectsTx(ctx, q, core.LinkInput{
		SourceSubjectID:      caseID,
		TargetSubjectID:      documentID,
		RelationshipTypeCode: "CASE_HAS_DOCUMENT",
		OperatorID:           operatorID,
	})
	if err != nil {
		return fmt.Errorf("link document to case: %w", err)
	}
	_, err = core.InsertAuditEventTx(ctx, q, core.AuditEvent{
		SubjectID:   caseID,
		EventType:   "RELATIONSHIP_LINKED",
		ActorUserID: operatorID,
		AfterState: map[string]any{
			"relationship_id": rel.ID.String(),
			"type":            "CASE_HAS_DOCUMENT",
			"target":          documentID.String(),
		},
		Metadata: map[string]any{"cause": "TIMELINE_DOCUMENT_LINKED"},
	})
	if err != nil {
		return fmt.Errorf("insert audit_event: %w", err)
	}
	return nil
}

// auditTx writes a timeline audit event on the entry's CASE subject, naming the
// entry in metadata so the case trail shows the whole timeline history.
func auditTx(ctx context.Context, q sqlkit.Querier, e *Entry, eventType, operatorID, reason string, before, after map[string]any) (*core.AuditEvent, error) {
	ev, err := core.InsertAuditEventTx(ctx, q, core.AuditEvent{
		SubjectID:   e.CaseID,
		EventType:   eventType,
		ActorUserID: operatorID,
		Reason:      reason,
		BeforeState: before,
		AfterState:  after,
		Metadata:    map[string]any{"timeline_entry_id": e.ID.String()},
	})
	if err != nil {
		return nil, fmt.Errorf("insert audit_event: %w", err)
	}
	return ev, nil
}

// entryState is the audited snapshot of an entry.
func entryState(e *Entry) map[string]any {
	state := map[string]any{
		"entry_type":  e.Type.String(),
		"status":      e.Status.String(),
		"title":       e.Title,
		"occurred_at": e.OccurredAt,
	}
	if e.CorrectsEntryID != nil {
		state["corrects_entry_id"] = e.CorrectsEntryID.String()
	}
	return state
}

// entryEditState is entryState with the body and the visibility: every field
// UpdateInput changes; TIMELINE_ENTRY_UPDATED keeps the fields that changed
// (core.ChangedStates, GLD-105).
func entryEditState(e *Entry) map[string]any {
	state := entryState(e)
	state["body"], state["visibility"] = e.Body, int16(e.Visibility)
	return state
}

// collectEntry reads exactly one entry row from a query result.
func collectEntry(rows pgx.Rows, err error) (*Entry, error) {
	if err != nil {
		return nil, fmt.Errorf("query timeline entry: %w", err)
	}
	e, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[Entry])
	if err != nil {
		return nil, mapDBError(err)
	}
	return e, nil
}

// jsonMap turns a nil map into an empty JSON object.
func jsonMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// isUniqueViolation reports whether err is a PostgreSQL unique violation.
func isUniqueViolation(err error) bool {
	_, ok := sqlkit.PgErrorWithCode(err, sqlkit.PgUniqueViolation)
	return ok
}

// mapDBError translates pgx.ErrNoRows and foreign-key violations to
// apperr.ErrNotFound and unique violations to apperr.ErrConflict.
func mapDBError(err error) error {
	return sqlkit.MapDBError(err, func(pgErr *pgconn.PgError) error {
		switch pgErr.Code {
		case sqlkit.PgUniqueViolation:
			return fmt.Errorf("%w: %s", apperr.ErrConflict, pgErr.Message)
		case sqlkit.PgForeignKeyViolation:
			return fmt.Errorf("%w: %s", apperr.ErrNotFound, pgErr.Message)
		}
		return nil
	})
}

// RequesterAnswer is a citizen's answer to a request for more information,
// written on the portal (GLD-086).
type RequesterAnswer struct {
	// CaseID is the case, which must not be closed.
	CaseID uuid.UUID
	// RequestEntryID is the REQUEST entry the answer replies to.
	RequestEntryID uuid.UUID
	// Title is the entry title.
	Title string
	// Body is the citizen's text.
	Body string
	// DocumentIDs are the documents the citizen sent, already deposited on the case.
	DocumentIDs []uuid.UUID
	// OperatorID is the citizen ("portal:<actor id>").
	OperatorID string
}

// RecordRequesterAnswerTx records a citizen's answer as a RESPONSE entry
// visible to the participants, marked as coming from the requester
// (metadata.origin = REQUESTER, answers = the request), citing its documents
// with their versions pinned, born locked like a server-written entry, and
// audits TIMELINE_ENTRY_ADDED on the case, in the caller's transaction. It
// checks no grant: the caller has checked that the citizen is the requester
// and that the request was shared with it.
func RecordRequesterAnswerTx(ctx context.Context, q sqlkit.Querier, in RequesterAnswer) (*Entry, error) {
	if in.RequestEntryID == uuid.Nil {
		return nil, fmt.Errorf("%w: an answer needs the request it replies to", apperr.ErrInvalidInput)
	}
	return recordRequesterEntryTx(ctx, q, in, TypeResponse, map[string]any{metadataOrigin: OriginRequester, "answers": in.RequestEntryID.String()})
}

// RecordRequesterFilingTx records the text of a request a citizen filed on the
// portal (GLD-101) as a COMMENT entry marked as coming from the requester,
// citing its documents, born locked, in the caller's transaction (RequestEntryID
// is ignored). Like RecordRequesterAnswerTx it checks no grant.
func RecordRequesterFilingTx(ctx context.Context, q sqlkit.Querier, in RequesterAnswer) (*Entry, error) {
	return recordRequesterEntryTx(ctx, q, in, TypeComment, map[string]any{metadataOrigin: OriginRequester, "filing": true})
}

// recordRequesterEntryTx writes a citizen's entry of the given type and metadata.
func recordRequesterEntryTx(ctx context.Context, q sqlkit.Querier, in RequesterAnswer, entryType EntryType, metadata map[string]any) (*Entry, error) {
	if in.CaseID == uuid.Nil || in.Body == "" || in.OperatorID == "" {
		return nil, fmt.Errorf("%w: a citizen's entry needs a case, a text and an operator", apperr.ErrInvalidInput)
	}
	if err := guard.EnsureOpenCaseTx(ctx, q, in.CaseID); err != nil {
		return nil, err
	}
	e, err := collectEntry(q.Query(ctx, insertEntrySQL, pgx.NamedArgs{
		"case_id": in.CaseID, "entry_type": int16(entryType), "title": in.Title, "body": in.Body,
		"visibility": int16(VisibilityCaseParticipants), "occurred_at": nil, "corrects_entry_id": nil,
		"metadata":   metadata,
		"created_by": in.OperatorID,
	}))
	if err != nil {
		return nil, err
	}
	documentIDs, err := citeDocumentsTx(ctx, q, e, in.DocumentIDs, in.OperatorID)
	if err != nil {
		return nil, err
	}
	if _, err := q.Exec(ctx, pinVersionsSQL, pgx.NamedArgs{"entry_id": e.ID}); err != nil {
		return nil, fmt.Errorf("pin document versions: %w", err)
	}
	if e, err = collectEntry(q.Query(ctx, lockEntrySQL, pgx.NamedArgs{"id": e.ID, "operator_id": in.OperatorID})); err != nil {
		return nil, err
	}
	after := entryState(e)
	after["document_ids"] = documentIDs
	if _, err := auditTx(ctx, q, e, "TIMELINE_ENTRY_ADDED", in.OperatorID, "", nil, after); err != nil {
		return nil, err
	}
	return e, nil
}
