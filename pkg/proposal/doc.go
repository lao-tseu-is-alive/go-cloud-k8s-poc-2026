// Package proposal implements the AI proposals with human validation of the
// Goéland POC (spec v2 §39-40, roadmap GLD-030): an agent never changes a
// case, it proposes, and a person decides.
//
// An agent (a request carrying core.WithAgentOrigin, which only in-process
// code such as the MCP endpoint sets) proposes a task, a typed link between
// the case and another subject, or the answer of a circulation step addressed
// to the user it acts for. The proposal is checked with the rules of the real
// action (task.CheckContentTx, core.CheckLinkTx, circulation.NormalizeResponse)
// and stored as an ai_action row (core.InsertAIActionTx); AI_PROPOSAL_CREATED
// is audited on the case.
//
// A person accepts it, after editing it if needed: the real action runs in the
// same transaction through the domain helpers (task.CreateTx with origin AI,
// core.LinkSubjectsTx, circulation.RespondTx), as that person and with that
// person's rights, and the proposal keeps both what was proposed and what was
// applied (AI_PROPOSAL_ACCEPTED). Or the person rejects it with a reason
// (AI_PROPOSAL_REJECTED). An agent never decides. Closing a case expires its
// pending proposals (core.ExpireCaseAIActionsTx, called by casefile), and a
// timeline draft written by an agent leaves a TIMELINE_ENTRY proposal decided
// by the timeline itself.
//
// Import order: casefile → proposal → circulation → task → timeline → core;
// no domain imports this package.
package proposal
