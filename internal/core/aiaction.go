package core

// AI proposals with human validation (GLD-030, v2 §39-40): the ai_action
// table and the helpers the domains share, so the trace of an agent's work is
// written in the transaction of the change it is about. An agent never changes
// a case: it proposes (InsertAIActionTx, only from an agent's context), and a
// person decides (DecideAIActionTx); a timeline draft written by an agent
// leaves a trace decided when a person validates or withdraws it
// (DecideTimelineDraftTraceTx); closing a case expires what is still pending
// (ExpireCaseAIActionsTx).

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
)

// AIActionKind mirrors ai_action.kind and the ProposalKind proto enum.
type AIActionKind int16

const (
	// AIActionTask proposes a task on the case.
	AIActionTask AIActionKind = 1
	// AIActionRelationship proposes a typed link between the case and another subject.
	AIActionRelationship AIActionKind = 2
	// AIActionCirculationAnswer proposes the answer of a circulation step to its recipient.
	AIActionCirculationAnswer AIActionKind = 3
	// AIActionTimelineEntry traces a timeline draft written by an agent.
	AIActionTimelineEntry AIActionKind = 4
)

// Valid reports whether k is a known kind.
func (k AIActionKind) Valid() bool { return k >= AIActionTask && k <= AIActionTimelineEntry }

// String returns the kind's name, used in audit states.
func (k AIActionKind) String() string {
	switch k {
	case AIActionTask:
		return "TASK"
	case AIActionRelationship:
		return "RELATIONSHIP"
	case AIActionCirculationAnswer:
		return "CIRCULATION_ANSWER"
	case AIActionTimelineEntry:
		return "TIMELINE_ENTRY"
	default:
		return fmt.Sprintf("KIND_%d", int16(k))
	}
}

// AIActionStatus mirrors ai_action.status and the ProposalStatus proto enum.
type AIActionStatus int16

const (
	// AIActionProposed waits for a person's decision.
	AIActionProposed AIActionStatus = 1
	// AIActionAccepted was accepted: its action ran as the person who accepted it.
	AIActionAccepted AIActionStatus = 2
	// AIActionRejected was refused by a person, with a reason.
	AIActionRejected AIActionStatus = 3
	// AIActionExpired was still pending when its case closed.
	AIActionExpired AIActionStatus = 4
)

// String returns the status name, used in audit states.
func (s AIActionStatus) String() string {
	switch s {
	case AIActionProposed:
		return "PROPOSED"
	case AIActionAccepted:
		return "ACCEPTED"
	case AIActionRejected:
		return "REJECTED"
	case AIActionExpired:
		return "EXPIRED"
	default:
		return fmt.Sprintf("STATUS_%d", int16(s))
	}
}

// Bounds of the free texts of a proposal (CHECK constraints of migration 0044).
const (
	// MaxAIRationaleLength bounds the agent's explanation, in code points.
	MaxAIRationaleLength = 4000
	// MaxAIDecisionReasonLength bounds the reason of a decision, in code points.
	MaxAIDecisionReasonLength = 2000
	maxAIClientLength         = 200
	maxAIClientVersionLength  = 100
	maxAIModelLength          = 200
)

// AIAction is one row of ai_action: what an agent proposed on a case and what
// a person decided.
type AIAction struct {
	// ID is the proposal identity.
	ID uuid.UUID `db:"id"`
	// CaseID is the case the proposal is about.
	CaseID uuid.UUID `db:"case_id"`
	// Kind is what is proposed.
	Kind AIActionKind `db:"kind"`
	// Status is where the proposal stands.
	Status AIActionStatus `db:"status"`
	// Channel is how the agent reached Goéland (AgentChannelMCP).
	Channel string `db:"channel"`
	// ClientName is the client the agent connected with, as it named itself.
	ClientName string `db:"client_name"`
	// ClientVersion is that client's announced version.
	ClientVersion string `db:"client_version"`
	// DeclaredModel is the model the agent says it is; never verified.
	DeclaredModel string `db:"declared_model"`
	// Rationale is the agent's explanation, shown to the person deciding.
	Rationale string `db:"rationale"`
	// Proposed is the payload as the agent proposed it.
	Proposed map[string]any `db:"proposed"`
	// Applied is what a person accepted, possibly edited; nil until then.
	Applied map[string]any `db:"applied"`
	// TargetID is the circulation recipient or timeline entry the proposal is about, if any.
	TargetID *uuid.UUID `db:"target_id"`
	// ProposedFor is the user the agent acted for (operator id).
	ProposedFor string `db:"proposed_for"`
	// CreatedAt is when the agent proposed.
	CreatedAt time.Time `db:"created_at"`
	// DecidedBy is the person (or system) who decided; nil while pending.
	DecidedBy *string `db:"decided_by"`
	// DecidedAt is when it was decided; nil while pending.
	DecidedAt *time.Time `db:"decided_at"`
	// DecisionReason is why it was rejected (or a note on its acceptance).
	DecisionReason string `db:"decision_reason"`
	// ResultID is the task, relationship or timeline entry the acceptance produced.
	ResultID *uuid.UUID `db:"result_id"`
	// CaseLabel is the case's business reference and title, filled by list queries.
	CaseLabel string `db:"case_label"`
}

// NewAIAction is a proposal an agent makes.
type NewAIAction struct {
	// CaseID is the case the proposal is about.
	CaseID uuid.UUID
	// Kind is what is proposed.
	Kind AIActionKind
	// DeclaredModel is the model the agent says it is (truncated, unverified).
	DeclaredModel string
	// Rationale is the agent's explanation (at most MaxAIRationaleLength).
	Rationale string
	// Proposed is the payload; required.
	Proposed map[string]any
	// TargetID is the circulation recipient or timeline entry concerned, if any.
	TargetID *uuid.UUID
	// ProposedFor is the user the agent acts for.
	ProposedFor string
}

// AIActionDecision is a person's (or the system's) decision on a pending proposal.
type AIActionDecision struct {
	// Status is AIActionAccepted, AIActionRejected or AIActionExpired.
	Status AIActionStatus
	// DecidedBy is the operator id of who decided.
	DecidedBy string
	// Reason explains the decision (required to reject).
	Reason string
	// Applied is what was accepted; nil otherwise.
	Applied map[string]any
	// ResultID is what the acceptance produced; nil otherwise.
	ResultID *uuid.UUID
}

// AIActionColumns is the projection of ai_action (alias a) with the case label.
const AIActionColumns = `a.id, a.case_id, a.kind, a.status, a.channel, a.client_name, a.client_version,
a.declared_model, a.rationale, a.proposed, a.applied, a.target_id, a.proposed_for, a.created_at,
a.decided_by, a.decided_at, a.decision_reason, a.result_id,
(SELECT CASE WHEN sr.business_ref <> '' THEN concat_ws(' ', nullif(sr.business_ref_namespace, ''), sr.business_ref) || ' — ' || sr.display_label ELSE sr.display_label END
   FROM subject_ref sr WHERE sr.id = a.case_id) AS case_label`

const insertAIActionSQL = `
INSERT INTO ai_action AS a (case_id, kind, channel, client_name, client_version, declared_model,
    rationale, proposed, target_id, proposed_for)
VALUES (@case_id, @kind, @channel, @client_name, @client_version, @declared_model,
    @rationale, @proposed, @target_id, @proposed_for)
RETURNING ` + AIActionColumns

const getAIActionForUpdateSQL = `SELECT ` + AIActionColumns + ` FROM ai_action a WHERE a.id = @id FOR UPDATE OF a`

const decideAIActionSQL = `
UPDATE ai_action AS a
   SET status = @status, decided_by = @decided_by, decided_at = now(), decision_reason = @reason,
       applied = @applied, result_id = @result_id
 WHERE a.id = @id AND a.status = 1
RETURNING ` + AIActionColumns

const decideTimelineTraceSQL = `
UPDATE ai_action AS a
   SET status = @status, decided_by = @decided_by, decided_at = now(), decision_reason = @reason,
       applied = a.proposed, result_id = CASE WHEN @accepted::boolean THEN a.target_id END
 WHERE a.kind = 4 AND a.target_id = @entry_id AND a.status = 1`

const expireCaseAIActionsSQL = `
UPDATE ai_action AS a
   SET status = 4, decided_by = @decided_by, decided_at = now(), decision_reason = 'case closed'
 WHERE a.case_id = @case_id AND a.status = 1`

// truncateRunes cuts s to at most n code points (announced, untrusted labels).
func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// InsertAIActionTx records a proposal in the caller's transaction. Only an
// agent proposes: it fails with apperr.ErrPermissionDenied without an agent origin
// (WithAgentOrigin). The channel and client come from the context; the model
// is the agent's own claim. The caller checks the case and the payload and
// writes the audit event.
func InsertAIActionTx(ctx context.Context, q sqlkit.Querier, in NewAIAction) (*AIAction, error) {
	channel := AgentOrigin(ctx)
	switch {
	case channel == "":
		return nil, fmt.Errorf("%w: only an agent makes proposals", apperr.ErrPermissionDenied)
	case !in.Kind.Valid() || in.Proposed == nil || in.ProposedFor == "":
		return nil, fmt.Errorf("%w: a proposal needs a kind, a payload and a user", apperr.ErrInvalidInput)
	case utf8.RuneCountInString(in.Rationale) > MaxAIRationaleLength:
		return nil, fmt.Errorf("%w: the rationale exceeds %d characters", apperr.ErrInvalidInput, MaxAIRationaleLength)
	}
	client, version := AgentClient(ctx)
	return collectAIAction(q.Query(ctx, insertAIActionSQL, pgx.NamedArgs{
		"case_id": in.CaseID, "kind": int16(in.Kind), "channel": channel,
		"client_name": truncateRunes(client, maxAIClientLength), "client_version": truncateRunes(version, maxAIClientVersionLength),
		"declared_model": truncateRunes(in.DeclaredModel, maxAIModelLength), "rationale": in.Rationale,
		"proposed": in.Proposed, "target_id": in.TargetID, "proposed_for": in.ProposedFor,
	}))
}

// GetAIActionForUpdateTx loads and locks a proposal (apperr.ErrNotFound when unknown).
func GetAIActionForUpdateTx(ctx context.Context, q sqlkit.Querier, id uuid.UUID) (*AIAction, error) {
	return collectAIAction(q.Query(ctx, getAIActionForUpdateSQL, pgx.NamedArgs{"id": id}))
}

// DecideAIActionTx records the decision on a pending proposal; a proposal
// already decided fails with apperr.ErrInvalidState. A rejection needs a reason.
func DecideAIActionTx(ctx context.Context, q sqlkit.Querier, id uuid.UUID, d AIActionDecision) (*AIAction, error) {
	switch {
	case d.Status == AIActionRejected && d.Reason == "":
		return nil, fmt.Errorf("%w: a rejection needs a reason", apperr.ErrInvalidInput)
	case utf8.RuneCountInString(d.Reason) > MaxAIDecisionReasonLength:
		return nil, fmt.Errorf("%w: the reason exceeds %d characters", apperr.ErrInvalidInput, MaxAIDecisionReasonLength)
	case d.Status != AIActionAccepted && d.Status != AIActionRejected && d.Status != AIActionExpired:
		return nil, fmt.Errorf("%w: unknown decision %d", apperr.ErrInvalidInput, d.Status)
	}
	a, err := collectAIAction(q.Query(ctx, decideAIActionSQL, pgx.NamedArgs{
		"id": id, "status": int16(d.Status), "decided_by": d.DecidedBy, "reason": d.Reason,
		"applied": d.Applied, "result_id": d.ResultID,
	}))
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, fmt.Errorf("%w: the proposal is not pending", apperr.ErrInvalidState)
	}
	return a, err
}

// DecideTimelineDraftTraceTx decides the trace of a timeline draft written by
// an agent, if the entry has one: accepted when a person validates or locks
// it, rejected when it is withdrawn. A person's draft has no trace: nothing
// happens.
func DecideTimelineDraftTraceTx(ctx context.Context, q sqlkit.Querier, entryID uuid.UUID, accepted bool, decidedBy, reason string) error {
	status := AIActionRejected
	if accepted {
		status = AIActionAccepted
	}
	_, err := q.Exec(ctx, decideTimelineTraceSQL, pgx.NamedArgs{
		"entry_id": entryID, "status": int16(status), "accepted": accepted, "decided_by": decidedBy, "reason": truncateRunes(reason, MaxAIDecisionReasonLength),
	})
	if err != nil {
		return fmt.Errorf("decide the trace of timeline entry %s: %w", entryID, err)
	}
	return nil
}

// ExpireCaseAIActionsTx expires the pending proposals of a case being closed
// and, when there were some, writes AI_PROPOSALS_EXPIRED on the case. The case
// lifecycle calls it in its closing transaction.
func ExpireCaseAIActionsTx(ctx context.Context, q sqlkit.Querier, caseID uuid.UUID, operatorID string) (int64, error) {
	tag, err := q.Exec(ctx, expireCaseAIActionsSQL, pgx.NamedArgs{"case_id": caseID, "decided_by": operatorID})
	if err != nil {
		return 0, fmt.Errorf("expire the proposals of case %s: %w", caseID, err)
	}
	expired := tag.RowsAffected()
	if expired == 0 {
		return 0, nil
	}
	_, err = InsertAuditEventTx(ctx, q, AuditEvent{
		SubjectID: caseID, EventType: "AI_PROPOSALS_EXPIRED", ActorUserID: operatorID,
		AfterState: map[string]any{"expired": expired}, Reason: "case closed",
	})
	return expired, err
}

// collectAIAction reads exactly one proposal, apperr.ErrNotFound when there is none.
func collectAIAction(rows pgx.Rows, err error) (*AIAction, error) {
	if err != nil {
		return nil, err
	}
	a, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[AIAction])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ErrNotFound
	}
	return a, err
}
