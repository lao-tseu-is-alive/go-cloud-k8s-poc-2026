package proposal

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/aiaction"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/casefile/guard"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/circulation"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/agentctx"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/task"
)

// listCaseSQL lists the proposals of a case, newest first.
const listCaseSQL = `SELECT ` + aiaction.Columns + `
  FROM ai_action a
 WHERE a.case_id = @case_id AND (NOT @pending_only OR a.status = 1)
 ORDER BY a.created_at DESC, a.id
 LIMIT @limit`

// listMineSQL lists the pending proposals made for a user on cases it may read.
var listMineSQL = `SELECT ` + aiaction.Columns + `
  FROM ai_action a
 WHERE a.proposed_for = @user_id AND a.status = 1 AND ` + rights.ReadableSQL("a.case_id", "") + `
 ORDER BY a.created_at DESC, a.id
 LIMIT @limit`

// getSQL loads one proposal.
const getSQL = `SELECT ` + aiaction.Columns + ` FROM ai_action a WHERE a.id = @id`

// stepLabelsSQL names the circulation and recipient of answer proposals.
var stepLabelsSQL = `
SELECT r.id, c.title || ' — ' || ` + task.AssigneeLabelSQL("r") + ` AS label
  FROM case_circulation_recipient r
  JOIN case_circulation c ON c.id = r.circulation_id
  LEFT JOIN app_user au ON au.user_id = r.assignee_user_id
  LEFT JOIN subject_ref su ON su.id = r.assignee_org_unit_id
 WHERE r.id = ANY(@ids::uuid[])`

// PostgresRepository stores proposals in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
	log  *slog.Logger
}

// NewPostgresRepository builds the repository over a shared pool.
func NewPostgresRepository(pool *pgxpool.Pool, log *slog.Logger) (*PostgresRepository, error) {
	if pool == nil {
		return nil, fmt.Errorf("%w: PostgreSQL pool is required", apperr.ErrInvalidInput)
	}
	if log == nil {
		log = slog.Default()
	}
	return &PostgresRepository{pool: pool, log: log}, nil
}

// ListCase returns the proposals of a case, newest first (MaxCaseProposals).
func (r *PostgresRepository) ListCase(ctx context.Context, caseID uuid.UUID, pendingOnly bool) ([]*Proposal, error) {
	return r.list(ctx, listCaseSQL, pgx.NamedArgs{"case_id": caseID, "pending_only": pendingOnly, "limit": MaxCaseProposals})
}

// ListMine returns the pending proposals made for the viewer on the cases it
// may read, newest first (MaxMyProposals).
func (r *PostgresRepository) ListMine(ctx context.Context, viewer rights.Viewer) ([]*Proposal, error) {
	return r.list(ctx, listMineSQL, viewer.AddTo(pgx.NamedArgs{"user_id": viewer.UserID, "limit": MaxMyProposals}))
}

// Get loads one proposal (apperr.ErrNotFound when unknown).
func (r *PostgresRepository) Get(ctx context.Context, id uuid.UUID) (*Proposal, error) {
	list, err := r.list(ctx, getSQL, pgx.NamedArgs{"id": id})
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, apperr.ErrNotFound
	}
	return list[0], nil
}

// list runs a proposal query and adds what the lists show beside each row.
func (r *PostgresRepository) list(ctx context.Context, sql string, args pgx.NamedArgs) ([]*Proposal, error) {
	rows, err := r.pool.Query(ctx, sql, args)
	if err != nil {
		return nil, fmt.Errorf("list proposals: %w", err)
	}
	actions, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[aiaction.Action])
	if err != nil {
		return nil, fmt.Errorf("list proposals: %w", err)
	}
	out := make([]*Proposal, len(actions))
	for i, a := range actions {
		out[i] = &Proposal{Action: a}
	}
	return out, r.describe(ctx, out)
}

// describe fills the other end of link proposals and the step of answer proposals.
func (r *PostgresRepository) describe(ctx context.Context, list []*Proposal) error {
	steps := map[uuid.UUID][]*Proposal{}
	for _, p := range list {
		switch {
		case p.Kind == aiaction.KindRelationship:
			if err := r.describeLink(ctx, p); err != nil {
				return err
			}
		case p.Kind == aiaction.KindCirculationAnswer && p.TargetID != nil:
			steps[*p.TargetID] = append(steps[*p.TargetID], p)
		}
	}
	if len(steps) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(steps))
	for id := range steps {
		ids = append(ids, id)
	}
	rows, err := r.pool.Query(ctx, stepLabelsSQL, pgx.NamedArgs{"ids": ids})
	if err != nil {
		return fmt.Errorf("name circulation steps: %w", err)
	}
	var id uuid.UUID
	var label string
	_, err = pgx.ForEachRow(rows, []any{&id, &label}, func() error {
		for _, p := range steps[id] {
			p.StepLabel = label
		}
		return nil
	})
	return err
}

// describeLink loads the non-case end of a link proposal; a payload without
// one, or an end that no longer exists, leaves it empty.
func (r *PostgresRepository) describeLink(ctx context.Context, p *Proposal) error {
	c, err := ContentFromMap(p.Kind, p.Proposed)
	if err != nil || c.Relationship == nil {
		return err
	}
	if other, otherErr := c.Relationship.other(p.CaseID); otherErr == nil {
		if ref, refErr := core.GetSubjectRefTx(ctx, r.pool, other); refErr == nil {
			p.OtherSubject = ref
		}
	}
	return nil
}

// Propose records an agent's proposal after checking it with the rules of
// the real action, and writes AI_PROPOSAL_CREATED on the case.
func (r *PostgresRepository) Propose(ctx context.Context, in ProposeInput) (*Proposal, *core.AuditEvent, error) {
	var id uuid.UUID
	var ev *core.AuditEvent
	err := sqlkit.InTx(ctx, r.pool, "propose", func(tx pgx.Tx) error {
		target, err := checkProposalTx(ctx, tx, &in)
		if err != nil {
			return err
		}
		proposed, err := in.Content.ToMap()
		if err != nil {
			return err
		}
		a, err := aiaction.InsertTx(ctx, tx, aiaction.NewAction{
			CaseID: in.CaseID, Kind: in.Content.Kind(), DeclaredModel: in.DeclaredModel, Rationale: in.Rationale,
			Proposed: proposed, TargetID: target, ProposedFor: in.OperatorID,
		})
		if err != nil {
			return err
		}
		id = a.ID
		ev, err = auditTx(ctx, tx, a, "AI_PROPOSAL_CREATED", in.OperatorID, "", map[string]any{"rationale": a.Rationale})
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	p, err := r.Get(ctx, id)
	return p, ev, err
}

// checkProposalTx checks a proposal before it is recorded, fills its case for
// an answer and returns its target (the recipient of an answer). A task or a
// link needs CONTRIBUTE on the open case; an answer is proposed only for a
// step addressed to the user the agent acts for.
func checkProposalTx(ctx context.Context, q sqlkit.Querier, in *ProposeInput) (*uuid.UUID, error) {
	c := in.Content
	if c.Kind() == 0 || c.Timeline != nil {
		return nil, fmt.Errorf("%w: propose a task, a link or a circulation answer", apperr.ErrInvalidInput)
	}
	if c.Answer != nil {
		return checkAnswerProposalTx(ctx, q, in)
	}
	if err := guard.EnsureOpenCaseTx(ctx, q, in.CaseID); err != nil {
		return nil, err
	}
	if err := rights.EnsureAccessTx(ctx, q, in.OperatorID, in.CaseID, rights.LevelContribute); err != nil {
		return nil, err
	}
	if c.Task != nil {
		content, assignee, err := c.Task.content()
		if err != nil {
			return nil, err
		}
		return nil, task.CheckContentTx(ctx, q, content, assignee)
	}
	other, err := c.Relationship.other(in.CaseID)
	if err != nil {
		return nil, err
	}
	if err := rights.EnsureAccessTx(ctx, q, in.OperatorID, other, rights.LevelRead); err != nil {
		return nil, err
	}
	return nil, core.CheckLinkTx(ctx, q, c.Relationship.link(in.OperatorID))
}

// checkAnswerProposalTx checks an answer proposal: an open step addressed to
// the user (directly or through one of its units), a valid answer.
func checkAnswerProposalTx(ctx context.Context, q sqlkit.Querier, in *ProposeInput) (*uuid.UUID, error) {
	answer := in.Content.Answer
	if _, err := answer.respondInput(in.OperatorID); err != nil {
		return nil, err
	}
	step, err := circulation.AwaitingStepTx(ctx, q, answer.RecipientID)
	if err != nil {
		return nil, err
	}
	addressed, err := rights.IsAssigneeTx(ctx, q, in.OperatorID, step.AssigneeUserID, step.AssigneeOrgUnitID)
	if err != nil {
		return nil, err
	}
	if !addressed {
		return nil, fmt.Errorf("%w: an answer is proposed only to the recipient it is addressed to", apperr.ErrPermissionDenied)
	}
	in.CaseID = step.CaseID
	if err := guard.EnsureOpenCaseTx(ctx, q, in.CaseID); err != nil {
		return nil, err
	}
	return &answer.RecipientID, nil
}

// Accept runs the proposal's action as the operator, as proposed or edited,
// and records the decision and AI_PROPOSAL_ACCEPTED, in one transaction.
func (r *PostgresRepository) Accept(ctx context.Context, in AcceptInput) (*Proposal, *core.AuditEvent, error) {
	var ev *core.AuditEvent
	err := sqlkit.InTx(ctx, r.pool, "accept proposal", func(tx pgx.Tx) error {
		a, err := lockDecidableTx(ctx, tx, in.ID)
		if err != nil {
			return err
		}
		if err := guard.EnsureOpenCaseTx(ctx, tx, a.CaseID); err != nil {
			return err
		}
		applied, err := appliedContent(a, in.Applied)
		if err != nil {
			return err
		}
		resultID, err := applyTx(ctx, tx, a, applied, in.OperatorID)
		if err != nil {
			return err
		}
		appliedMap, err := applied.ToMap()
		if err != nil {
			return err
		}
		decided, err := aiaction.DecideTx(ctx, tx, a.ID, aiaction.Decision{
			Status: aiaction.StatusAccepted, DecidedBy: in.OperatorID, Reason: in.Note, Applied: appliedMap, ResultID: &resultID,
		})
		if err != nil {
			return err
		}
		ev, err = auditTx(ctx, tx, decided, "AI_PROPOSAL_ACCEPTED", in.OperatorID, in.Note, map[string]any{
			"result_id": resultID.String(), "edited": !reflect.DeepEqual(a.Proposed, appliedMap),
		})
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	p, err := r.Get(ctx, in.ID)
	return p, ev, err
}

// Reject refuses a pending proposal with a reason: the user it was made for
// or a manager of the case. It writes AI_PROPOSAL_REJECTED.
func (r *PostgresRepository) Reject(ctx context.Context, id uuid.UUID, operatorID, reason string) (*Proposal, *core.AuditEvent, error) {
	var ev *core.AuditEvent
	err := sqlkit.InTx(ctx, r.pool, "reject proposal", func(tx pgx.Tx) error {
		a, err := lockDecidableTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if a.ProposedFor != operatorID {
			if err := rights.EnsureAccessTx(ctx, tx, operatorID, a.CaseID, rights.LevelManage); err != nil {
				return err
			}
		}
		decided, err := aiaction.DecideTx(ctx, tx, id, aiaction.Decision{Status: aiaction.StatusRejected, DecidedBy: operatorID, Reason: reason})
		if err != nil {
			return err
		}
		ev, err = auditTx(ctx, tx, decided, "AI_PROPOSAL_REJECTED", operatorID, reason, nil)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	p, err := r.Get(ctx, id)
	return p, ev, err
}

// lockDecidableTx locks a pending proposal a person may decide here: never an
// agent, never the trace of a timeline draft (decided in the timeline).
func lockDecidableTx(ctx context.Context, q sqlkit.Querier, id uuid.UUID) (*aiaction.Action, error) {
	if agentctx.Origin(ctx) != "" {
		return nil, fmt.Errorf("%w: a person decides on a proposal, never an agent", apperr.ErrPermissionDenied)
	}
	a, err := aiaction.GetForUpdateTx(ctx, q, id)
	if err != nil {
		return nil, err
	}
	switch {
	case a.Status != aiaction.StatusProposed:
		return nil, fmt.Errorf("%w: the proposal is already %s", apperr.ErrInvalidState, a.Status)
	case a.Kind == aiaction.KindTimelineEntry:
		return nil, fmt.Errorf("%w: validate or withdraw the draft in the case timeline", apperr.ErrInvalidState)
	}
	return a, nil
}

// appliedContent returns what is accepted: the edited content when given (of
// the same kind; an answer keeps its recipient, a link keeps the case as one
// end), otherwise the proposal.
func appliedContent(a *aiaction.Action, edited *Content) (Content, error) {
	if edited == nil {
		return ContentFromMap(a.Kind, a.Proposed)
	}
	if edited.Kind() != a.Kind {
		return Content{}, fmt.Errorf("%w: the accepted content must be a %s like the proposal", apperr.ErrInvalidInput, a.Kind)
	}
	if edited.Answer != nil && (a.TargetID == nil || edited.Answer.RecipientID != *a.TargetID) {
		return Content{}, fmt.Errorf("%w: an answer is accepted for the recipient it was proposed to", apperr.ErrInvalidInput)
	}
	if edited.Relationship != nil {
		if _, err := edited.Relationship.other(a.CaseID); err != nil {
			return Content{}, err
		}
	}
	return *edited, nil
}

// applyTx runs the accepted action as operatorID through the domain helpers,
// which check that person's rights, and returns what it produced.
func applyTx(ctx context.Context, q sqlkit.Querier, a *aiaction.Action, c Content, operatorID string) (uuid.UUID, error) {
	switch {
	case c.Task != nil:
		content, assignee, err := c.Task.content()
		if err != nil {
			return uuid.Nil, err
		}
		t, _, err := task.CreateTx(ctx, q, task.CreateInput{Content: content, CaseID: a.CaseID, Assignee: assignee, OperatorID: operatorID},
			task.OriginAI, a.ID.String())
		if err != nil {
			return uuid.Nil, err
		}
		return t.ID, nil
	case c.Relationship != nil:
		link := c.Relationship.link(operatorID)
		rel, err := core.LinkSubjectsTx(ctx, q, link)
		if err != nil {
			return uuid.Nil, err
		}
		if _, err := core.InsertAuditEventTx(ctx, q, core.LinkedEvent(link, rel)); err != nil {
			return uuid.Nil, err
		}
		return rel.ID, nil
	default:
		in, err := c.Answer.respondInput(operatorID)
		if err != nil {
			return uuid.Nil, err
		}
		if _, _, err := circulation.RespondTx(ctx, q, in); err != nil {
			return uuid.Nil, err
		}
		return in.RecipientID, nil
	}
}

// auditTx writes a proposal event on its case.
func auditTx(ctx context.Context, q sqlkit.Querier, a *aiaction.Action, eventType, operatorID, reason string, extra map[string]any) (*core.AuditEvent, error) {
	after := map[string]any{"proposal_id": a.ID.String(), "kind": a.Kind.String(), "status": a.Status.String()}
	for k, v := range extra {
		after[k] = v
	}
	return core.InsertAuditEventTx(ctx, q, core.AuditEvent{
		SubjectID: a.CaseID, EventType: eventType, ActorUserID: operatorID, Reason: reason, AfterState: after,
	})
}
