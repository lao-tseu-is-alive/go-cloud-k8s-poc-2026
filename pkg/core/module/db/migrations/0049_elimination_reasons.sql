-- migrate:up

-- Goéland POC — an elimination keeps the reasons the database requires (roadmap GLD-110).
--
-- eliminate_case_records (migration 0048) emptied the withdrawal reason of
-- every timeline entry of the case, but case_timeline_entry_stamps_consistent
-- (migration 0017) requires a non-blank reason for a withdrawn entry: one such
-- entry made the whole bordereau fail. A withdrawn entry now takes the fixed
-- eliminated text as its reason, like the cancelled tasks and circulations
-- (pkg/retention/elimination_sql.go); every other reason stays empty.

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
    SET title = '', body = p_text, metadata = '{}'::jsonb, withdrawal_reason = CASE WHEN withdrawal_reason <> '' THEN p_text ELSE '' END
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
