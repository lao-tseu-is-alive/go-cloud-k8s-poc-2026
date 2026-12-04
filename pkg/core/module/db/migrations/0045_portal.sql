-- migrate:up

-- Goéland POC — citizen view, e-guichet (roadmap GLD-086).
--
-- A citizen is an ACTOR with a portal account: portal_account links the id the
-- identity provider gives it (external_id) to its actor. One active account per
-- actor and per external id; a disabled account is kept as history. A citizen
-- is never an app_user: its operator id in the audit and the access log is
-- 'portal:<actor id>'.
--
-- requester_share is what an employee shared with the requester of a case: a
-- validated or locked timeline entry, or one document version (the citizen
-- sees that version, even after a newer one). Sharing is a sending: the rows are
-- append-only, never withdrawn. The citizen's own answers and documents are
-- shared back with it by the server (shared_by = 'portal:<actor id>').
--
-- The access log gains the source REQUESTER: the citizen's reads and downloads
-- are allowed by its being the requester, not by a grant.

CREATE TABLE portal_account (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id     UUID NOT NULL REFERENCES actor (id),
    external_id  TEXT NOT NULL CHECK (length(btrim(external_id)) BETWEEN 1 AND 200),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by   TEXT NOT NULL CHECK (created_by <> ''),
    disabled_at  TIMESTAMPTZ,
    disabled_by  TEXT,
    disabled_reason TEXT NOT NULL DEFAULT '' CHECK (length(disabled_reason) <= 2000),
    CHECK ((disabled_at IS NULL) = (disabled_by IS NULL))
);

CREATE UNIQUE INDEX uq_portal_account_external_active ON portal_account (external_id) WHERE disabled_at IS NULL;
CREATE UNIQUE INDEX uq_portal_account_actor_active ON portal_account (actor_id) WHERE disabled_at IS NULL;

CREATE TABLE requester_share (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id             UUID NOT NULL REFERENCES case_file (id),
    entry_id            UUID REFERENCES case_timeline_entry (id),
    document_id         UUID REFERENCES document (id),
    document_version_id UUID REFERENCES document_version (id),
    shared_by           TEXT NOT NULL CHECK (shared_by <> ''),
    shared_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((entry_id IS NULL) <> (document_version_id IS NULL)),
    CHECK ((document_version_id IS NULL) = (document_id IS NULL))
);

CREATE UNIQUE INDEX uq_requester_share_entry ON requester_share (case_id, entry_id) WHERE entry_id IS NOT NULL;
CREATE UNIQUE INDEX uq_requester_share_version ON requester_share (case_id, document_version_id) WHERE document_version_id IS NOT NULL;
CREATE INDEX idx_requester_share_case ON requester_share (case_id, shared_at);

CREATE TRIGGER trg_requester_share_append_only
    BEFORE UPDATE OR DELETE ON requester_share
    FOR EACH ROW
    EXECUTE FUNCTION refuse_append_only_change();

ALTER TABLE access_audit_event DROP CONSTRAINT access_audit_event_source_valid;
ALTER TABLE access_audit_event ADD CONSTRAINT access_audit_event_source_valid
    CHECK (access_source IN ('PERSONAL', 'GROUP', 'ORG_UNIT', 'ROLE', 'BASELINE', 'REQUESTER'));

-- migrate:down

-- The rows written since cannot be removed (append-only): the former rule
-- applies to new rows only.
ALTER TABLE access_audit_event DROP CONSTRAINT access_audit_event_source_valid;
ALTER TABLE access_audit_event ADD CONSTRAINT access_audit_event_source_valid
    CHECK (access_source IN ('PERSONAL', 'GROUP', 'ORG_UNIT', 'ROLE', 'BASELINE')) NOT VALID;
DROP TABLE requester_share;
DROP TABLE portal_account;
