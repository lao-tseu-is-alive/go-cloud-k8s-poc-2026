package integration

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/actor"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/aiaction"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/casefile"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/circulation"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/agentctx"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/proposal"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/task"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/timeline"
)

// agentContext is the context of an agent connected through MCP with a test client.
func agentContext(ctx context.Context) context.Context {
	return agentctx.WithClient(agentctx.WithOrigin(ctx, agentctx.ChannelMCP), "test-client", "1.0")
}

// propose makes a proposal as an agent acting for operatorID.
func propose(t *testing.T, env *testEnv, operatorID string, caseID uuid.UUID, c proposal.Content) *proposal.Proposal {
	t.Helper()
	p, ev, err := env.proposalSvc.Propose(agentContext(env.ctx), proposal.ProposeInput{
		CaseID: caseID, Content: c, Rationale: "Les préavis sont en retard.", DeclaredModel: "test-model", OperatorID: operatorID,
	})
	if err != nil {
		t.Fatalf("propose %v: %v", c.Kind(), err)
	}
	if ev.EventType != "AI_PROPOSAL_CREATED" || ev.Metadata["via"] != agentctx.ChannelMCP {
		t.Fatalf("a proposal is audited as the agent's: %+v", ev)
	}
	return p
}

// TestAIProposals covers GLD-030 (v2 §39-40, scenario steps 26-27): only an
// agent proposes, a person accepts (after editing) or rejects, the action runs
// with that person's rights, and closing the case expires what is pending.
func TestAIProposals(t *testing.T) {
	env := newTestEnv(t)
	ctx := env.ctx
	c := openCase(t, env, "Propositions "+uniqueToken())
	taskContent := proposal.Content{Task: &proposal.TaskPayload{TypeCode: "OTHER", Title: "Relancer les services"}}

	_, _, err := env.proposalSvc.Propose(ctx, proposal.ProposeInput{CaseID: c.ID, Content: taskContent, OperatorID: testOperator})
	denied(t, "a person proposing", err)
	bad := proposal.Content{Task: &proposal.TaskPayload{TypeCode: "NO_SUCH_TYPE", Title: "x"}}
	if _, _, err := env.proposalSvc.Propose(agentContext(ctx), proposal.ProposeInput{CaseID: c.ID, Content: bad, OperatorID: testOperator}); err == nil {
		t.Fatal("a task of an unknown type is refused when proposed")
	}

	proposed := propose(t, env, testOperator, c.ID, taskContent)
	if proposed.Status != aiaction.StatusProposed || proposed.ClientName != "test-client" || proposed.DeclaredModel != "test-model" || proposed.CaseLabel == "" {
		t.Fatalf("a pending proposal with its agent: %+v", proposed.Action)
	}
	mine, err := env.proposalSvc.ListMine(ctx, operatorViewer)
	if err != nil || len(mine) == 0 || mine[0].ID != proposed.ID {
		t.Fatalf("the user's pending proposals: %d (%v)", len(mine), err)
	}
	assertTaskAcceptance(t, env, proposed.ID)
	assertLinkRejection(t, env, c.ID)
	assertAnswerProposal(t, env, c.ID)
	assertExpiryOnClosing(t, env, c.ID, taskContent)
}

// assertTaskAcceptance accepts an edited task proposal and checks the task it made.
func assertTaskAcceptance(t *testing.T, env *testEnv, id uuid.UUID) {
	t.Helper()
	ctx := env.ctx
	edited := proposal.Content{Task: &proposal.TaskPayload{TypeCode: "OTHER", Title: "Relancer ENE et PAR"}}
	_, _, err := env.proposalSvc.Accept(agentContext(ctx), proposal.AcceptInput{ID: id, OperatorID: testOperator})
	denied(t, "an agent accepting", err)
	accepted, ev, err := env.proposalSvc.Accept(ctx, proposal.AcceptInput{ID: id, Applied: &edited, Note: "titre précisé", OperatorID: testOperator})
	if err != nil || accepted.Status != aiaction.StatusAccepted || accepted.ResultID == nil || ev.AfterState["edited"] != true {
		t.Fatalf("accept the edited task: %+v / %+v (%v)", accepted, ev, err)
	}
	made, err := env.taskSvc.Get(ctx, *accepted.ResultID)
	if err != nil || made.Title != "Relancer ENE et PAR" || made.Origin != task.OriginAI || made.CreatedBy != testOperator {
		t.Fatalf("the accepted task is the person's, of origin AI: %+v (%v)", made, err)
	}
	rewrite := task.UpdateInput{Content: task.Content{TypeCode: "OTHER", Title: "Relancer ENE"}, OperatorID: testOperator}
	if _, _, err := env.taskSvc.Update(ctx, made.ID, rewrite); err != nil {
		t.Fatalf("a task from an accepted proposal is an ordinary task: %v", err)
	}
	if _, _, err := env.proposalSvc.Accept(ctx, proposal.AcceptInput{ID: id, OperatorID: testOperator}); !errors.Is(err, apperr.ErrInvalidState) {
		t.Fatalf("accepting twice: want ErrInvalidState, got %v", err)
	}
	if _, _, err := env.taskSvc.ChangeStatus(ctx, made.ID, task.MoveComplete, testOperator, "relancés"); err != nil {
		t.Fatalf("complete the task: %v", err)
	}
}

// assertLinkRejection proposes a link and checks who may reject it.
func assertLinkRejection(t *testing.T, env *testEnv, caseID uuid.UUID) {
	t.Helper()
	ctx := env.ctx
	requester, _, err := env.actorSvc.Create(ctx, actor.CreateInput{ActorKind: actor.KindPerson, LastName: "Proposé " + uniqueToken(), OperatorID: testOperator})
	if err != nil {
		t.Fatalf("create actor: %v", err)
	}
	stray := proposal.Content{Relationship: &proposal.RelationshipPayload{TypeCode: "CASE_HAS_ACTOR_REQUESTER", SourceID: requester.ID, TargetID: requester.ID}}
	if _, _, err := env.proposalSvc.Propose(agentContext(ctx), proposal.ProposeInput{CaseID: caseID, Content: stray, OperatorID: testOperator}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("a link without the case: want ErrInvalidInput, got %v", err)
	}
	link := propose(t, env, testOperator, caseID, proposal.Content{Relationship: &proposal.RelationshipPayload{
		TypeCode: "CASE_HAS_ACTOR_REQUESTER", SourceID: caseID, TargetID: requester.ID,
	}})
	if link.OtherSubject == nil || link.OtherSubject.ID != requester.ID {
		t.Fatalf("a link proposal names its other end: %+v", link.OtherSubject)
	}
	stranger := newUser(t, env, "Sam Étranger")
	_, _, err = env.proposalSvc.Reject(ctx, link.ID, stranger.UserID, "pas d'accord")
	denied(t, "rejecting another's proposal without MANAGE", err)
	if _, _, err := env.proposalSvc.Reject(ctx, link.ID, testOperator, " "); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("a rejection without a reason: want ErrInvalidInput, got %v", err)
	}
	rejected, ev, err := env.proposalSvc.Reject(ctx, link.ID, testOperator, "requérant déjà connu")
	if err != nil || rejected.Status != aiaction.StatusRejected || ev.EventType != "AI_PROPOSAL_REJECTED" || ev.Reason != "requérant déjà connu" {
		t.Fatalf("reject: %+v / %+v (%v)", rejected, ev, err)
	}
}

// assertAnswerProposal proposes the answer of a step to its recipient only and
// lets the recipient accept it.
func assertAnswerProposal(t *testing.T, env *testEnv, caseID uuid.UUID) {
	t.Helper()
	ctx := env.ctx
	recipient := newUser(t, env, "Rita Destinataire")
	circ, _, err := env.circulationSvc.Create(ctx, circulation.CreateInput{
		CaseID: caseID, Title: "Préavis", OperatorID: testOperator,
		Recipients: []circulation.RecipientInput{{Assignee: task.Assignee{UserID: &recipient.UserID}}},
	})
	if err != nil {
		t.Fatalf("create circulation: %v", err)
	}
	answer := proposal.Content{Answer: &proposal.AnswerPayload{RecipientID: circ.Recipients[0].ID, Response: circulation.ResponseFavorable, Text: "Favorable."}}
	_, _, err = env.proposalSvc.Propose(agentContext(ctx), proposal.ProposeInput{Content: answer, OperatorID: testOperator})
	denied(t, "an answer proposed for someone else's step", err)
	p := propose(t, env, recipient.UserID, uuid.Nil, answer)
	if p.CaseID != caseID || p.StepLabel == "" {
		t.Fatalf("an answer proposal belongs to the circulation's case and names its step: %+v", p)
	}
	accepted, _, err := env.proposalSvc.Accept(ctx, proposal.AcceptInput{ID: p.ID, OperatorID: recipient.UserID})
	if err != nil || accepted.Status != aiaction.StatusAccepted {
		t.Fatalf("the recipient accepts its answer: %v", err)
	}
	answered, err := env.circulationSvc.Get(ctx, circ.ID)
	if err != nil || answered.Status != circulation.StatusCompleted {
		t.Fatalf("the accepted answer completes the circulation: %+v (%v)", answered, err)
	}
}

// assertExpiryOnClosing leaves a proposal pending and closes the case.
func assertExpiryOnClosing(t *testing.T, env *testEnv, caseID uuid.UUID, c proposal.Content) {
	t.Helper()
	pending := propose(t, env, testOperator, caseID, c)
	transition(t, env, caseID, casefile.StatusClosed, "dossier traité")
	expired, err := env.proposalSvc.Get(env.ctx, pending.ID)
	if err != nil || expired.Status != aiaction.StatusExpired || expired.DecisionReason != "case closed" {
		t.Fatalf("closing the case expires its pending proposals: %+v (%v)", expired, err)
	}
	var events int
	if err := env.pool.QueryRow(env.ctx, `SELECT count(*) FROM audit_event WHERE subject_id = $1 AND event_type = 'AI_PROPOSALS_EXPIRED'`, caseID).Scan(&events); err != nil || events != 1 {
		t.Fatalf("one AI_PROPOSALS_EXPIRED event: %d (%v)", events, err)
	}
}

// TestAgentDraftTrace covers the trace of the timeline drafts an agent writes
// (GLD-030): accepted when a person validates the draft, rejected when it is
// withdrawn; a person's draft leaves none.
func TestAgentDraftTrace(t *testing.T) {
	env := newTestEnv(t)
	ctx := env.ctx
	c := openCase(t, env, "Brouillons tracés "+uniqueToken())
	draft := func(withAgent bool) uuid.UUID {
		run := ctx
		if withAgent {
			run = agentContext(ctx)
		}
		e, _, err := env.timelineSvc.Create(run, timeline.CreateInput{CaseID: c.ID, Type: timeline.TypeComment, Body: "Synthèse.", OperatorID: testOperator})
		if err != nil {
			t.Fatalf("create draft: %v", err)
		}
		return e.ID
	}
	status := func(entryID uuid.UUID) aiaction.Status {
		var s aiaction.Status
		err := env.pool.QueryRow(ctx, `SELECT status FROM ai_action WHERE kind = 4 AND target_id = $1`, entryID).Scan(&s)
		if err != nil {
			return 0
		}
		return s
	}
	kept, dropped, person := draft(true), draft(true), draft(false)
	if status(kept) != aiaction.StatusProposed || status(person) != 0 {
		t.Fatalf("an agent's draft is traced, a person's is not: %d / %d", status(kept), status(person))
	}
	if _, _, err := env.timelineSvc.Validate(ctx, kept, testOperator, ""); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if _, _, err := env.timelineSvc.Withdraw(ctx, dropped, testOperator, "hors sujet"); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	if status(kept) != aiaction.StatusAccepted || status(dropped) != aiaction.StatusRejected {
		t.Fatalf("validated and withdrawn drafts decide their trace: %d / %d", status(kept), status(dropped))
	}
}
