package portal

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/casefile"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/task"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/timeline"
)

// Texts the server writes on a filing (GLD-101), in the employees' language
// like the other SYSTEM entries; the portal renders the acknowledgement from
// its metadata event.
const (
	triageTaskType   = "PORTAL_TRIAGE"
	triageTaskTitle  = "Prendre en charge la demande"
	ackTitle         = "Accusé de réception"
	ackEvent         = "PORTAL_REQUEST_FILED"
	withdrawalPrefix = "Demande retirée par le requérant : "
	requesterRelType = "CASE_HAS_ACTOR_REQUESTER"
	descriptionCut   = 500
)

// zurich is the time zone of the acknowledgement's date.
var zurich = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		return time.FixedZone("CET", 3600)
	}
	return loc
}()

// CaseTypes lists the kinds of request a citizen may file.
func (r *PostgresRepository) CaseTypes(ctx context.Context) ([]*CaseType, error) {
	types, err := collectAll[CaseType](r.pool.Query(ctx, portalCaseTypesSQL))
	if err != nil {
		return nil, fmt.Errorf("list portal case types: %w", err)
	}
	return types, nil
}

// File records a citizen's new request in one transaction: an open case of a
// type the portal offers, owned by its responsible unit (no creator grant),
// the citizen as requester, its attachments, the filing entry and an
// acknowledgement shared with the citizen, and a triage task assigned to the
// unit. It refuses beyond perDay filings since midnight in Zurich.
func (r *PostgresRepository) File(ctx context.Context, c *Citizen, in FilingInput, perDay int) (*RequestDetail, error) {
	var detail *RequestDetail
	err := r.inTx(ctx, "file request", func(tx pgx.Tx) error {
		unit, err := checkFilingTx(ctx, tx, c, in.CaseTypeCode, perDay)
		if err != nil {
			return err
		}
		operator := c.OperatorID()
		created, _, err := casefile.CreateTx(ctx, tx, casefile.CreateInput{
			CaseTypeCode: in.CaseTypeCode, Title: in.Title, Description: excerpt(in.Text),
			Metadata: map[string]any{"origin": "PORTAL"}, OperatorID: operator,
			Governance: core.CreateSubjectInput{OwnerOrgID: &unit, NoCreatorGrant: true},
		})
		if err != nil {
			return err
		}
		if _, err := core.LinkSubjectsAsServerTx(ctx, tx, core.LinkInput{
			SourceSubjectID: created.ID, TargetSubjectID: c.ActorID, RelationshipTypeCode: requesterRelType, OperatorID: operator,
		}); err != nil {
			return err
		}
		if err := recordFilingTx(ctx, tx, c, created.ID, in); err != nil {
			return err
		}
		if err := acknowledgeTx(ctx, tx, created, operator); err != nil {
			return err
		}
		if _, _, err := task.CreateTx(ctx, tx, task.CreateInput{
			Content: task.Content{TypeCode: triageTaskType, Title: triageTaskTitle, Description: in.Title},
			CaseID:  created.ID, Assignee: task.Assignee{OrgUnitID: &unit}, OperatorID: operator,
		}, task.OriginPortal, ""); err != nil {
			return err
		}
		detail, err = requestDetailTx(ctx, tx, c, created.ID)
		return err
	})
	return detail, err
}

// checkFilingTx locks the citizen's account (its filings are counted one at a
// time), enforces the daily quota and returns the responsible unit of a type
// the portal offers.
func checkFilingTx(ctx context.Context, tx pgx.Tx, c *Citizen, typeCode string, perDay int) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, lockAccountSQL, pgx.NamedArgs{"account_id": c.AccountID}).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("%w: no active portal account", apperr.ErrPermissionDenied)
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("lock the portal account: %w", err)
	}
	var today int
	if err := tx.QueryRow(ctx, filingsTodaySQL, pgx.NamedArgs{"operator_id": c.OperatorID()}).Scan(&today); err != nil {
		return uuid.Nil, fmt.Errorf("count today's filings: %w", err)
	}
	if today >= perDay {
		return uuid.Nil, fmt.Errorf("%w: at most %d requests per day", apperr.ErrResourceExhausted, perDay)
	}
	var unit uuid.UUID
	err = tx.QueryRow(ctx, portalCaseTypeUnitSQL, pgx.NamedArgs{"code": typeCode}).Scan(&unit)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("%w: the kind of request %q is not offered on the portal", apperr.ErrInvalidInput, typeCode)
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("read the case type: %w", err)
	}
	return unit, nil
}

// recordFilingTx deposits the attachments and writes the filing entry citing
// them, each shared with the citizen.
func recordFilingTx(ctx context.Context, tx pgx.Tx, c *Citizen, caseID uuid.UUID, in FilingInput) error {
	documentIDs, err := depositAttachmentsTx(ctx, tx, c, caseID, in.Attachments)
	if err != nil {
		return err
	}
	operator := c.OperatorID()
	entry, err := timeline.RecordRequesterFilingTx(ctx, tx, timeline.RequesterAnswer{
		CaseID: caseID, Title: in.Title, Body: in.Text, DocumentIDs: documentIDs, OperatorID: operator,
	})
	if err != nil {
		return err
	}
	_, err = insertShareTx(ctx, tx, caseID, &entry.ID, nil, nil, operator)
	return err
}

// depositAttachmentsTx deposits the citizen's files as incoming documents of
// the case, each shared back with it; it returns their ids.
func depositAttachmentsTx(ctx context.Context, tx pgx.Tx, c *Citizen, caseID uuid.UUID, attachments []Attachment) ([]uuid.UUID, error) {
	operator := c.OperatorID()
	ids := make([]uuid.UUID, 0, len(attachments))
	for _, a := range attachments {
		doc, version, err := document.DepositTx(ctx, tx, document.DepositInput{
			CaseID: caseID, DocumentTypeCode: incomingDocumentType, Title: a.Title, ContentBlobID: a.ContentBlobID,
			AuthorActorID: &c.ActorID, OperatorID: operator, Metadata: map[string]any{"origin": "PORTAL"},
		})
		if err != nil {
			return nil, err
		}
		if _, err := insertShareTx(ctx, tx, caseID, nil, &doc.ID, &version.ID, operator); err != nil {
			return nil, err
		}
		ids = append(ids, doc.ID)
	}
	return ids, nil
}

// acknowledgeTx writes the acknowledgement of a filing (reference and date)
// as a SYSTEM entry shared with the citizen.
func acknowledgeTx(ctx context.Context, tx pgx.Tx, created *casefile.Case, operator string) error {
	ref := ""
	if created.Subject != nil {
		ref = created.Subject.BusinessRef
		if ns := created.Subject.BusinessRefNamespace; ns != "" && ref != "" {
			ref = ns + " " + ref
		}
	}
	at := created.OpenedAt.In(zurich)
	body := "Votre demande a été enregistrée le " + at.Format("02.01.2006 à 15:04") + "."
	if ref != "" {
		body = "Votre demande a été enregistrée sous la référence " + ref + " le " + at.Format("02.01.2006 à 15:04") + "."
	}
	entry, err := timeline.RecordSystemEntryTx(ctx, tx, timeline.SystemEntry{
		CaseID: created.ID, Title: ackTitle, Body: body, OperatorID: operator,
		Metadata: map[string]any{"event": ackEvent, "business_ref": ref, "filed_at": created.OpenedAt.UTC().Format(time.RFC3339)},
	})
	if err != nil {
		return err
	}
	_, err = insertShareTx(ctx, tx, created.ID, &entry.ID, nil, nil, operator)
	return err
}

// Withdraw closes a request the citizen filed whose triage task is still open:
// the task is cancelled and the case closed with the citizen's reason, in one
// transaction (apperr.ErrInvalidState once an employee took it in charge or when
// the case cannot be closed).
func (r *PostgresRepository) Withdraw(ctx context.Context, c *Citizen, in WithdrawInput) (*RequestDetail, error) {
	var detail *RequestDetail
	err := r.inTx(ctx, "withdraw request", func(tx pgx.Tx) error {
		if _, err := collectOne[Request](tx.Query(ctx, getRequestSQL, pgx.NamedArgs{"case_id": in.CaseID, "actor_id": c.ActorID})); err != nil {
			return err
		}
		operator := c.OperatorID()
		var taskID uuid.UUID
		err := tx.QueryRow(ctx, openTriageTaskSQL, pgx.NamedArgs{"case_id": in.CaseID, "operator_id": operator}).Scan(&taskID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: the request has been taken in charge and can no longer be withdrawn", apperr.ErrInvalidState)
		}
		if err != nil {
			return fmt.Errorf("read the triage task: %w", err)
		}
		reason := withdrawalPrefix + in.Reason
		if _, _, err := task.MoveTx(ctx, tx, taskID, task.MoveCancel, operator, reason, task.MoveOptions{ByOrigin: true, AsServer: true}); err != nil {
			return err
		}
		if _, _, err := casefile.TransitionTx(ctx, tx, in.CaseID, casefile.TransitionInput{
			Target: casefile.StatusClosed, OperatorID: operator, Reason: reason,
		}); err != nil {
			return err
		}
		detail, err = requestDetailTx(ctx, tx, c, in.CaseID)
		return err
	})
	return detail, err
}

// excerpt is the start of a filing's text, as the case description.
func excerpt(text string) string {
	if utf8.RuneCountInString(text) <= descriptionCut {
		return text
	}
	return string([]rune(text)[:descriptionCut-1]) + "…"
}
