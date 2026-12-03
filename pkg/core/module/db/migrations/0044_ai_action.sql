-- migrate:up

-- Goéland POC — AI proposals with human validation (roadmap GLD-030, v2 §39-40).
--
-- An agent never changes a case: it proposes. Each proposal is an ai_action
-- row on a case: a task, a typed link between the case and another subject, a
-- drafted answer to a circulation step, or the trace of a timeline draft the
-- agent wrote (kind TIMELINE_ENTRY, decided when a person validates or
-- withdraws the draft). A person accepts it, after editing it if needed, which
-- runs the real action as that person in the same transaction, or rejects it
-- with a reason; closing the case expires the pending ones.
--
-- kind:   1=TASK 2=RELATIONSHIP 3=CIRCULATION_ANSWER 4=TIMELINE_ENTRY
-- status: 1=PROPOSED 2=ACCEPTED 3=REJECTED 4=EXPIRED
--
-- channel, client_name and client_version say how the agent reached Goéland
-- (MCP and the client it connected with); declared_model is what the agent
-- says it is, never verified. proposed is the payload as proposed, applied
-- what a person finally accepted (NULL until then), result_id the task,
-- relationship or timeline entry it produced. The spec's validated_by /
-- rejected_by are one decided_by with the status.

CREATE TABLE ai_action (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id         UUID NOT NULL REFERENCES case_file (id),
    kind            SMALLINT NOT NULL CHECK (kind BETWEEN 1 AND 4),
    status          SMALLINT NOT NULL DEFAULT 1 CHECK (status BETWEEN 1 AND 4),
    channel         TEXT NOT NULL CHECK (channel <> ''),
    client_name     TEXT NOT NULL DEFAULT '' CHECK (length(client_name) <= 200),
    client_version  TEXT NOT NULL DEFAULT '' CHECK (length(client_version) <= 100),
    declared_model  TEXT NOT NULL DEFAULT '' CHECK (length(declared_model) <= 200),
    rationale       TEXT NOT NULL DEFAULT '' CHECK (length(rationale) <= 4000),
    proposed        JSONB NOT NULL,
    applied         JSONB,
    target_id       UUID,
    proposed_for    TEXT NOT NULL CHECK (proposed_for <> ''),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_by      TEXT,
    decided_at      TIMESTAMPTZ,
    decision_reason TEXT NOT NULL DEFAULT '' CHECK (length(decision_reason) <= 2000),
    result_id       UUID,
    CHECK ((status = 1) = (decided_at IS NULL)),
    CHECK ((status = 1) = (decided_by IS NULL))
);

-- The proposals of a case, newest first; the pending ones of a user (its
-- dashboard); the trace of a timeline draft, found from the entry.
CREATE INDEX idx_ai_action_case ON ai_action (case_id, created_at DESC);
CREATE INDEX idx_ai_action_pending_for ON ai_action (proposed_for, created_at DESC) WHERE status = 1;
CREATE UNIQUE INDEX uq_ai_action_timeline_entry ON ai_action (target_id) WHERE kind = 4;

-- migrate:down

DROP TABLE ai_action;
