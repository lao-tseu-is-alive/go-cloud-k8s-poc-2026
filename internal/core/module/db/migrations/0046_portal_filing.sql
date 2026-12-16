-- migrate:up

-- Goéland POC — filing a request from the portal (roadmap GLD-101).
--
-- A case type may be opened to the portal: a citizen then files a request of
-- that type from /portail. Such a type names the unit responsible for its
-- requests (it owns the case, gets MANAGE and the triage task) and may give
-- the citizen its own label and help text. The responsible unit is required
-- while the type is open to the portal; the service also requires it live.
--
-- A filing creates a triage task of origin PORTAL (5), of the seeded type
-- PORTAL_TRIAGE, assigned to the responsible unit; people then handle it like
-- a manual task.

ALTER TABLE case_type
    ADD COLUMN responsible_org_unit_id UUID REFERENCES org_unit (id),
    ADD COLUMN portal_open BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN portal_label TEXT NOT NULL DEFAULT '' CHECK (length(portal_label) <= 200),
    ADD COLUMN portal_help TEXT NOT NULL DEFAULT '' CHECK (length(portal_help) <= 2000),
    ADD CONSTRAINT case_type_portal_needs_unit CHECK (NOT portal_open OR responsible_org_unit_id IS NOT NULL);

ALTER TABLE case_task DROP CONSTRAINT case_task_origin_valid;
ALTER TABLE case_task ADD CONSTRAINT case_task_origin_valid CHECK (origin BETWEEN 1 AND 5);

INSERT INTO task_type (code, label, description) VALUES
    ('PORTAL_TRIAGE', 'Prise en charge d''une demande', 'Qualifier et prendre en charge une demande déposée sur le portail')
ON CONFLICT (code) DO NOTHING;

-- migrate:down

-- Tasks of origin PORTAL written since keep their rows: the former rule
-- applies to new rows only, and the task type stays (tasks reference it).
ALTER TABLE case_task DROP CONSTRAINT case_task_origin_valid;
ALTER TABLE case_task ADD CONSTRAINT case_task_origin_valid CHECK (origin BETWEEN 1 AND 4) NOT VALID;
ALTER TABLE case_type
    DROP CONSTRAINT case_type_portal_needs_unit,
    DROP COLUMN portal_help,
    DROP COLUMN portal_label,
    DROP COLUMN portal_open,
    DROP COLUMN responsible_org_unit_id;
