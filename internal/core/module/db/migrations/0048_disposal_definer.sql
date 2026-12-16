-- migrate:up

-- Goéland POC — the elimination bypass is the schema owner's (roadmap GLD-105).
--
-- Migration 0037 let the guards of the audit log, of validated timeline
-- entries and of validated document versions accept an UPDATE blanking their
-- content inside a transaction that declared SET LOCAL goeland.disposal = 'on'.
-- Any role may set a custom setting, and the runtime role (GLD-046) holds UPDATE
-- on those tables: it could rewrite the audit. From now on:
--
-- * the guards accept the blanking only from the schema owner (the owner of
--   audit_event), with the setting declared;
-- * the runtime role reaches it only through eliminate_case_records(), a
--   SECURITY DEFINER function owned by the schema owner, which writes the fixed
--   blank values, and only for a case of an approved item of an open DESTROY
--   bordereau and the documents linked to it;
-- * GrantRuntimeRole no longer gives UPDATE on audit_event,
--   access_audit_event and reference_change (coremodule.RuntimeAppendOnlyTables).
--
-- Locally, where one role owns the schema and runs the server, the guards
-- still accept the owner: the separation exists with the two roles of GLD-046.

-- migrate:statementbegin
CREATE OR REPLACE FUNCTION disposal_in_progress() RETURNS boolean AS $$
    SELECT coalesce(current_setting('goeland.disposal', true), '') = 'on'
       AND current_user = (SELECT pg_get_userbyid(c.relowner) FROM pg_class c WHERE c.oid = 'public.audit_event'::regclass);
$$ LANGUAGE sql STABLE;
-- migrate:statementend

-- eliminate_case_records blanks what the guards protect for one eliminated
-- case: the texts of its timeline, the metadata of the versions of its doomed
-- documents (p_document_ids, each linked to the case) and the states and
-- reasons of the audit events of the case and of those documents. It runs as
-- the schema owner and returns the number of audit events blanked.
-- migrate:statementbegin
CREATE OR REPLACE FUNCTION eliminate_case_records(p_case_id uuid, p_document_ids uuid[], p_text text)
RETURNS bigint
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
DECLARE
    blanked bigint;
BEGIN
    IF coalesce(current_setting('goeland.disposal', true), '') <> 'on' THEN
        RAISE EXCEPTION 'eliminate_case_records needs an elimination in progress'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NOT EXISTS (
        SELECT 1
        FROM disposition_item i
        JOIN disposition_bordereau b ON b.id = i.bordereau_id
        WHERE i.case_id = p_case_id AND i.decision = 'APPROVED'
          AND b.final_disposition = 'DESTROY' AND b.status = 'OPEN'
    ) THEN
        RAISE EXCEPTION 'case % is not in an approved elimination', p_case_id
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF EXISTS (
        SELECT 1 FROM unnest(coalesce(p_document_ids, '{}')) AS d (id)
        WHERE NOT EXISTS (
            SELECT 1 FROM subject_relationship r
            WHERE r.deleted_at IS NULL
              AND ((r.source_subject_id = p_case_id AND r.target_subject_id = d.id)
                OR (r.target_subject_id = p_case_id AND r.source_subject_id = d.id))
        )
    ) THEN
        RAISE EXCEPTION 'a document to eliminate is not linked to case %', p_case_id
            USING ERRCODE = 'insufficient_privilege';
    END IF;

    UPDATE case_timeline_entry
    SET title = '', body = p_text, metadata = '{}'::jsonb, withdrawal_reason = ''
    WHERE case_id = p_case_id;

    UPDATE document_version SET metadata = '{}'::jsonb
    WHERE document_id = ANY(coalesce(p_document_ids, '{}'));

    UPDATE audit_event
    SET before_state = NULL, after_state = '{"eliminated": true}'::jsonb, reason = ''
    WHERE subject_id = p_case_id OR subject_id = ANY(coalesce(p_document_ids, '{}'));
    GET DIAGNOSTICS blanked = ROW_COUNT;
    RETURN blanked;
END;
$$;
-- migrate:statementend

-- migrate:down

DROP FUNCTION IF EXISTS eliminate_case_records(uuid, uuid[], text);

-- migrate:statementbegin
CREATE OR REPLACE FUNCTION disposal_in_progress() RETURNS boolean AS $$
    SELECT coalesce(current_setting('goeland.disposal', true), '') = 'on';
$$ LANGUAGE sql STABLE;
-- migrate:statementend
