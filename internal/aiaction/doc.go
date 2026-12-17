// Package aiaction keeps the AI proposals with human validation (GLD-030,
// v2 §39-40): the ai_action table and the helpers the domains share, so the
// trace of an agent's work is written in the transaction of the change it is
// about. An agent never changes a case: it proposes (InsertTx, only from an
// agent's context), and a person decides (DecideTx); a timeline draft written
// by an agent leaves a trace decided when a person validates or withdraws it
// (DecideTimelineDraftTraceTx); closing a case expires what is still pending
// (ExpireCaseTx). It sits at the guard rank (GLD-117), under timeline and
// casefile, which record and expire these traces, and under proposal, which
// decides them.
package aiaction
