-- migrate:up

-- Goéland POC — letter templates (roadmap GLD-119).
--
-- A template is a Word letter whose changing values became fields, for the
-- cases of one type. It is reference data, not a subject: its changes are
-- logged in reference_change (catalogue letter_template, code = its id). Its
-- versions are numbered from 1 and immutable; the last one produces the letters.

CREATE TABLE letter_template (
    id               UUID PRIMARY KEY,
    case_type_id     UUID NOT NULL REFERENCES case_type (id),
    -- The type given to the documents it produces.
    document_type_id UUID NOT NULL REFERENCES document_type (id),
    name             TEXT NOT NULL,
    description      TEXT NOT NULL DEFAULT '',
    is_active        BOOLEAN NOT NULL DEFAULT true,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by       TEXT NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT letter_template_name_not_blank CHECK (length(btrim(name)) > 0)
);

CREATE UNIQUE INDEX uq_letter_template_name ON letter_template (case_type_id, lower(name));
CREATE INDEX idx_letter_template_document_type ON letter_template (document_type_id);

CREATE TABLE letter_template_version (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    template_id      UUID NOT NULL REFERENCES letter_template (id),
    version_no       INTEGER NOT NULL,
    -- The letter as it was uploaded, and the same letter with its fields. Both
    -- are held for ever: the orphan collection (GLD-045) and the elimination
    -- (GLD-077) leave a blob referenced here alone.
    source_blob_id   UUID NOT NULL REFERENCES content_blob (id),
    document_blob_id UUID NOT NULL REFERENCES content_blob (id),
    -- The fields the letter uses (codes of the server's field catalogue).
    field_codes      TEXT[] NOT NULL,
    comment          TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by       TEXT NOT NULL,

    CONSTRAINT letter_template_version_no_positive CHECK (version_no > 0),
    CONSTRAINT letter_template_version_has_field CHECK (cardinality(field_codes) > 0),
    CONSTRAINT letter_template_version_unique UNIQUE (template_id, version_no)
);

CREATE INDEX idx_letter_template_version_source ON letter_template_version (source_blob_id);
CREATE INDEX idx_letter_template_version_document ON letter_template_version (document_blob_id);

-- migrate:statementbegin
CREATE FUNCTION letter_template_version_is_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'a version of a letter template is immutable (%)', OLD.id USING ERRCODE = 'restrict_violation';
END;
$$;
-- migrate:statementend

CREATE TRIGGER trg_letter_template_version_immutable
    BEFORE UPDATE OR DELETE ON letter_template_version
    FOR EACH ROW EXECUTE FUNCTION letter_template_version_is_immutable();

ALTER TABLE reference_change DROP CONSTRAINT reference_change_catalogue_valid;
ALTER TABLE reference_change ADD CONSTRAINT reference_change_catalogue_valid CHECK (
    catalogue IN ('case_type', 'relationship_type', 'organization_category', 'document_type', 'thing_type', 'org_unit_type', 'task_type', 'retention_policy', 'letter_template')
);

-- The template manager prepares the templates; the role gives no right on the
-- cases, so it has no scope_kind.
INSERT INTO app_role (code, label, description) VALUES
    ('TEMPLATE_MANAGER', 'Gestionnaire des modèles', 'Prépare les modèles de lettres et leurs versions (aucun droit sur les affaires)')
ON CONFLICT (code) DO NOTHING;

-- migrate:down

DELETE FROM app_user_role WHERE role_code = 'TEMPLATE_MANAGER';
DELETE FROM app_role WHERE code = 'TEMPLATE_MANAGER';
-- The log is append-only: the changes of the templates stay in it, so the
-- constraint of before is not checked against them.
ALTER TABLE reference_change DROP CONSTRAINT reference_change_catalogue_valid;
ALTER TABLE reference_change ADD CONSTRAINT reference_change_catalogue_valid CHECK (
    catalogue IN ('case_type', 'relationship_type', 'organization_category', 'document_type', 'thing_type', 'org_unit_type', 'task_type', 'retention_policy')
) NOT VALID;
DROP TABLE IF EXISTS letter_template_version;
DROP FUNCTION IF EXISTS letter_template_version_is_immutable();
DROP TABLE IF EXISTS letter_template;
