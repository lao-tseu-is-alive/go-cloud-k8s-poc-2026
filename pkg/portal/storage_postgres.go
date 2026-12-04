package portal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/timeline"
)

// incomingDocumentType is the type of the documents a citizen sends.
const incomingDocumentType = "INCOMING_LETTER"

// statusOpen is casefile.StatusOpen, the first step of every request.
const statusOpen int16 = 1

// PostgresRepository is the portal storage on PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
	log  *slog.Logger
}

// NewPostgresRepository builds the repository. A nil logger falls back to slog.Default.
func NewPostgresRepository(pool *pgxpool.Pool, log *slog.Logger) (*PostgresRepository, error) {
	if pool == nil {
		return nil, errors.New("portal repository: database pool is required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &PostgresRepository{pool: pool, log: log}, nil
}

// inTx runs fn in a transaction, committed when fn succeeds.
func (r *PostgresRepository) inTx(ctx context.Context, what string, fn func(pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin %s: %w", what, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit %s: %w", what, err)
	}
	return nil
}

// Citizen resolves the active account of an external id; core.ErrPermissionDenied without one.
func (r *PostgresRepository) Citizen(ctx context.Context, externalID string) (*Citizen, error) {
	c, err := collectOne[Citizen](r.pool.Query(ctx, citizenSQL, pgx.NamedArgs{"external_id": externalID}))
	if errors.Is(err, core.ErrNotFound) {
		return nil, fmt.Errorf("%w: no active portal account", core.ErrPermissionDenied)
	}
	return c, err
}

// ListRequests returns the citizen's requests, most recent first.
func (r *PostgresRepository) ListRequests(ctx context.Context, c *Citizen) ([]*Request, error) {
	rows, err := r.pool.Query(ctx, listRequestsSQL, pgx.NamedArgs{"actor_id": c.ActorID})
	if err != nil {
		return nil, fmt.Errorf("list requests: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[Request])
}

// RequestDetail returns one of the citizen's requests and records the read in
// the access log, in one transaction.
func (r *PostgresRepository) RequestDetail(ctx context.Context, c *Citizen, caseID uuid.UUID) (*RequestDetail, error) {
	var detail *RequestDetail
	err := r.inTx(ctx, "read request", func(tx pgx.Tx) error {
		var err error
		detail, err = requestDetailTx(ctx, tx, c, caseID)
		if err != nil {
			return err
		}
		return core.RecordGrantedAccessTx(ctx, tx, c.OperatorID(), requesterAccess(caseID, core.SubjectKindCase, detail.Request.Confidentiality), core.AccessRead, nil)
	})
	return detail, err
}

// requestDetailTx reads a request, its steps and what was shared with the citizen.
func requestDetailTx(ctx context.Context, q core.Querier, c *Citizen, caseID uuid.UUID) (*RequestDetail, error) {
	req, err := collectOne[Request](q.Query(ctx, getRequestSQL, pgx.NamedArgs{"case_id": caseID, "actor_id": c.ActorID}))
	if err != nil {
		return nil, err
	}
	detail := &RequestDetail{Request: req, Steps: []Step{{Status: statusOpen, At: req.OpenedAt}}}
	args := pgx.NamedArgs{"case_id": caseID, "operator_id": c.OperatorID()}
	steps, err := collectAll[Step](q.Query(ctx, stepsSQL, args))
	if err != nil {
		return nil, fmt.Errorf("request steps: %w", err)
	}
	for _, s := range steps {
		detail.Steps = append(detail.Steps, *s)
	}
	if detail.Entries, err = collectAll[SharedEntry](q.Query(ctx, sharedEntriesSQL, args)); err != nil {
		return nil, fmt.Errorf("shared entries: %w", err)
	}
	if detail.Documents, err = collectAll[SharedDocument](q.Query(ctx, sharedDocumentsSQL, args)); err != nil {
		return nil, fmt.Errorf("shared documents: %w", err)
	}
	return detail, nil
}

// requesterAccess is the access a citizen has to its own request (or a
// document shared with it on one), as the access log records it.
func requesterAccess(id uuid.UUID, kind core.SubjectKind, confidentiality int32) core.Access {
	return core.Access{
		SubjectID: id, Kind: kind, Confidentiality: confidentiality, Confidential: confidentiality >= core.ConfidentialLevel,
		Level: core.LevelRead, Source: core.SourceRequester,
	}
}

// Answer records the citizen's answer to a shared request for more
// information: its attachments become documents of the case, the answer a
// locked RESPONSE entry, both shared back with it; one transaction.
func (r *PostgresRepository) Answer(ctx context.Context, c *Citizen, in AnswerInput) (*RequestDetail, error) {
	var detail *RequestDetail
	err := r.inTx(ctx, "answer request", func(tx pgx.Tx) error {
		title, err := lockAnswerableTx(ctx, tx, c, in)
		if err != nil {
			return err
		}
		operator := c.OperatorID()
		documentIDs := make([]uuid.UUID, 0, len(in.Attachments))
		for _, a := range in.Attachments {
			doc, version, err := document.DepositTx(ctx, tx, document.DepositInput{
				CaseID: in.CaseID, DocumentTypeCode: incomingDocumentType, Title: a.Title, ContentBlobID: a.ContentBlobID,
				AuthorActorID: &c.ActorID, OperatorID: operator, Metadata: map[string]any{"origin": "PORTAL"},
			})
			if err != nil {
				return err
			}
			if _, err := insertShareTx(ctx, tx, in.CaseID, nil, &doc.ID, &version.ID, operator); err != nil {
				return err
			}
			documentIDs = append(documentIDs, doc.ID)
		}
		entry, err := timeline.RecordRequesterAnswerTx(ctx, tx, timeline.RequesterAnswer{
			CaseID: in.CaseID, RequestEntryID: in.RequestEntryID, Title: title, Body: in.Text,
			DocumentIDs: documentIDs, OperatorID: operator,
		})
		if err != nil {
			return err
		}
		if _, err := insertShareTx(ctx, tx, in.CaseID, &entry.ID, nil, nil, operator); err != nil {
			return err
		}
		detail, err = requestDetailTx(ctx, tx, c, in.CaseID)
		return err
	})
	return detail, err
}

// lockAnswerableTx checks that the case is one of the citizen's requests, not
// closed (locking it), and that the request entry was shared with it; it
// returns the request's title, which the answer takes.
func lockAnswerableTx(ctx context.Context, tx pgx.Tx, c *Citizen, in AnswerInput) (string, error) {
	if _, err := collectOne[Request](tx.Query(ctx, getRequestSQL, pgx.NamedArgs{"case_id": in.CaseID, "actor_id": c.ActorID})); err != nil {
		return "", err
	}
	if err := core.EnsureOpenCaseTx(ctx, tx, in.CaseID); err != nil {
		return "", err
	}
	var title string
	err := tx.QueryRow(ctx, sharedRequestEntrySQL, pgx.NamedArgs{"case_id": in.CaseID, "entry_id": in.RequestEntryID}).Scan(&title)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("%w: no request for more information %s was shared with you on this case", core.ErrNotFound, in.RequestEntryID)
	}
	if err != nil {
		return "", fmt.Errorf("read the request: %w", err)
	}
	return title, nil
}

// SharedContent finds a version shared with the citizen and records the
// download in the access log, in one transaction; core.ErrNotFound when the
// version was not shared with it (or its bytes are gone).
func (r *PostgresRepository) SharedContent(ctx context.Context, c *Citizen, versionID uuid.UUID) (*SharedContent, error) {
	var content *SharedContent
	err := r.inTx(ctx, "download shared document", func(tx pgx.Tx) error {
		var err error
		content, err = collectOne[SharedContent](tx.Query(ctx, sharedContentSQL, pgx.NamedArgs{"version_id": versionID, "actor_id": c.ActorID}))
		if err != nil {
			return err
		}
		return core.RecordGrantedAccessTx(ctx, tx, c.OperatorID(), requesterAccess(content.DocumentID, core.SubjectKindDocument, content.Confidentiality), core.AccessDownload, &content.VersionID)
	})
	return content, err
}

// Share shares an entry or a document version with the requester of a case
// and audits SHARED_WITH_REQUESTER on the case, in one transaction.
func (r *PostgresRepository) Share(ctx context.Context, in ShareInput) (*Share, *core.AuditEvent, error) {
	var share *Share
	var ev *core.AuditEvent
	err := r.inTx(ctx, "share with requester", func(tx pgx.Tx) error {
		if err := core.EnsureAccessTx(ctx, tx, in.OperatorID, in.CaseID, core.LevelContribute); err != nil {
			return err
		}
		documentID, err := checkShareableTx(ctx, tx, in)
		if err != nil {
			return err
		}
		if share, err = insertShareTx(ctx, tx, in.CaseID, in.EntryID, documentID, in.DocumentVersionID, in.OperatorID); err != nil {
			return err
		}
		ev, err = core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
			SubjectID: in.CaseID, EventType: "SHARED_WITH_REQUESTER", ActorUserID: in.OperatorID, AfterState: shareState(share),
		})
		return err
	})
	return share, ev, err
}

// checkShareableTx checks that the case has a requester and that the entry or
// version may be shared; it returns the version's document (nil for an entry).
func checkShareableTx(ctx context.Context, tx pgx.Tx, in ShareInput) (*uuid.UUID, error) {
	var ok bool
	if err := tx.QueryRow(ctx, hasRequesterSQL, pgx.NamedArgs{"case_id": in.CaseID}).Scan(&ok); err != nil {
		return nil, fmt.Errorf("read the requester: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("%w: the case has no requester to share with", core.ErrInvalidState)
	}
	if in.EntryID != nil {
		if err := tx.QueryRow(ctx, shareableEntrySQL, pgx.NamedArgs{"case_id": in.CaseID, "entry_id": *in.EntryID}).Scan(&ok); err != nil {
			return nil, fmt.Errorf("read the entry: %w", err)
		}
		if !ok {
			return nil, fmt.Errorf("%w: only a validated or locked entry of the case, visible to its participants, can be shared", core.ErrInvalidInput)
		}
		return nil, nil
	}
	var documentID uuid.UUID
	err := tx.QueryRow(ctx, shareableVersionSQL, pgx.NamedArgs{"case_id": in.CaseID, "version_id": *in.DocumentVersionID}).Scan(&documentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: only a version of a document of the case can be shared", core.ErrInvalidInput)
	}
	if err != nil {
		return nil, fmt.Errorf("read the version: %w", err)
	}
	if err := core.EnsureAccessTx(ctx, tx, in.OperatorID, documentID, core.LevelRead); err != nil {
		return nil, err
	}
	return &documentID, nil
}

// insertShareTx records a share; core.ErrConflict when it was already shared.
func insertShareTx(ctx context.Context, q core.Querier, caseID uuid.UUID, entryID, documentID, versionID *uuid.UUID, operatorID string) (*Share, error) {
	share, err := collectOne[Share](q.Query(ctx, insertShareSQL, pgx.NamedArgs{
		"case_id": caseID, "entry_id": entryID, "document_id": documentID, "document_version_id": versionID, "shared_by": operatorID,
	}))
	if isUniqueViolation(err) {
		return nil, fmt.Errorf("%w: already shared with the requester", core.ErrConflict)
	}
	return share, err
}

// shareState is the audit state of a share.
func shareState(s *Share) map[string]any {
	state := map[string]any{"share_id": s.ID.String()}
	if s.EntryID != nil {
		state["entry_id"] = s.EntryID.String()
	}
	if s.DocumentVersionID != nil {
		state["document_id"] = s.DocumentID.String()
		state["document_version_id"] = s.DocumentVersionID.String()
	}
	return state
}

// ListShares returns what was shared with the requester of a case, and
// whether a requester has an active portal account.
func (r *PostgresRepository) ListShares(ctx context.Context, caseID uuid.UUID) ([]*Share, bool, error) {
	shares, err := collectAll[Share](r.pool.Query(ctx, listSharesSQL, pgx.NamedArgs{"case_id": caseID}))
	if err != nil {
		return nil, false, fmt.Errorf("list shares: %w", err)
	}
	var portal bool
	if err := r.pool.QueryRow(ctx, hasPortalRequesterSQL, pgx.NamedArgs{"case_id": caseID}).Scan(&portal); err != nil {
		return nil, false, fmt.Errorf("read the portal requester: %w", err)
	}
	return shares, portal, nil
}

// CreateAccount gives a PERSON actor a portal account and audits
// PORTAL_ACCOUNT_CREATED on the actor.
func (r *PostgresRepository) CreateAccount(ctx context.Context, actorID uuid.UUID, externalID, operatorID string) (*Account, *core.AuditEvent, error) {
	var account *Account
	var ev *core.AuditEvent
	err := r.inTx(ctx, "create portal account", func(tx pgx.Tx) error {
		var person bool
		if err := tx.QueryRow(ctx, personActorSQL, pgx.NamedArgs{"actor_id": actorID}).Scan(&person); err != nil {
			return fmt.Errorf("read the actor: %w", err)
		}
		if !person {
			return fmt.Errorf("%w: a portal account belongs to a live person actor", core.ErrInvalidInput)
		}
		var err error
		account, err = collectOne[Account](tx.Query(ctx, insertAccountSQL, pgx.NamedArgs{"actor_id": actorID, "external_id": externalID, "operator_id": operatorID}))
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: the actor or the external id already has an active portal account", core.ErrConflict)
		}
		if err != nil {
			return err
		}
		ev, err = core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
			SubjectID: actorID, EventType: "PORTAL_ACCOUNT_CREATED", ActorUserID: operatorID,
			AfterState: map[string]any{"account_id": account.ID.String(), "external_id": account.ExternalID},
		})
		return err
	})
	return account, ev, err
}

// DisableAccount disables an active account and audits PORTAL_ACCOUNT_DISABLED on the actor.
func (r *PostgresRepository) DisableAccount(ctx context.Context, id uuid.UUID, operatorID, reason string) (*Account, *core.AuditEvent, error) {
	var account *Account
	var ev *core.AuditEvent
	err := r.inTx(ctx, "disable portal account", func(tx pgx.Tx) error {
		var err error
		account, err = collectOne[Account](tx.Query(ctx, disableAccountSQL, pgx.NamedArgs{"id": id, "operator_id": operatorID, "reason": reason}))
		if errors.Is(err, core.ErrNotFound) {
			if _, getErr := collectOne[Account](tx.Query(ctx, getAccountSQL, pgx.NamedArgs{"id": id})); getErr == nil {
				return fmt.Errorf("%w: the account is already disabled", core.ErrInvalidState)
			}
		}
		if err != nil {
			return err
		}
		ev, err = core.InsertAuditEventTx(ctx, tx, core.AuditEvent{
			SubjectID: account.ActorID, EventType: "PORTAL_ACCOUNT_DISABLED", ActorUserID: operatorID, Reason: reason,
			AfterState: map[string]any{"account_id": account.ID.String()},
		})
		return err
	})
	return account, ev, err
}

// ListAccounts returns the portal accounts of an actor, active first.
func (r *PostgresRepository) ListAccounts(ctx context.Context, actorID uuid.UUID) ([]*Account, error) {
	accounts, err := collectAll[Account](r.pool.Query(ctx, listAccountsSQL, pgx.NamedArgs{"actor_id": actorID}))
	if err != nil {
		return nil, fmt.Errorf("list portal accounts: %w", err)
	}
	return accounts, nil
}

// collectOne reads exactly one row as T; core.ErrNotFound without a row.
func collectOne[T any](rows pgx.Rows, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	v, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[T])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, core.ErrNotFound
	}
	return v, err
}

// collectAll reads every row as T.
func collectAll[T any](rows pgx.Rows, err error) ([]*T, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[T])
}

// isUniqueViolation reports a unique constraint violation.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
