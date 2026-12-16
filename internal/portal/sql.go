package portal

// openRequesterEdgeSQL is the condition of an open requester edge from the
// case c to the actor @actor_id (same openness rule as the relationship unique index).
const openRequesterEdgeSQL = `
EXISTS (
    SELECT 1
    FROM subject_relationship r
    JOIN relationship_type rt ON rt.id = r.relationship_type_id
    WHERE rt.code = 'CASE_HAS_ACTOR_REQUESTER'
      AND r.source_subject_id = c.id AND r.target_subject_id = @actor_id
      AND r.deleted_at IS NULL AND r.valid_to IS NULL
)`

// answeredSQL tells whether the citizen answered the request entry e.
const answeredSQL = `
EXISTS (
    SELECT 1
    FROM case_timeline_entry a
    WHERE a.case_id = e.case_id AND a.entry_type = 5
      AND a.metadata->>'origin' = 'REQUESTER' AND a.metadata->>'answers' = e.id::text
)`

const citizenSQL = `
SELECT pa.id AS account_id, pa.actor_id, sr.display_label AS display_name
FROM portal_account pa
JOIN subject_ref sr ON sr.id = pa.actor_id
JOIN record_metadata rm ON rm.subject_id = pa.actor_id AND rm.deleted_at IS NULL
WHERE pa.external_id = @external_id AND pa.disabled_at IS NULL;`

// requestColumns are the columns of a Request, read from the case c.
const requestColumns = `
    c.id AS case_id,
    coalesce(sr.business_ref_namespace, '') AS business_ref_namespace,
    coalesce(sr.business_ref, '') AS business_ref,
    c.title, coalesce(nullif(ct.portal_label, ''), ct.label) AS case_type_label, c.status, c.opened_at, c.closed_at,
    coalesce(ou.label, '') AS service_label, rm.confidentiality_level,
    (SELECT max(s.shared_at) FROM requester_share s WHERE s.case_id = c.id) AS last_shared_at,
    (SELECT count(*)::int
       FROM requester_share s
       JOIN case_timeline_entry e ON e.id = s.entry_id
      WHERE s.case_id = c.id AND e.entry_type = 4 AND c.status <> 4 AND NOT ` + answeredSQL + `) AS awaiting_answer,
    (c.status <> 4 AND c.created_by = '` + OperatorPrefix + `' || (@actor_id::uuid)::text AND EXISTS (
        SELECT 1 FROM case_task t WHERE t.case_id = c.id AND t.origin = 5 AND t.status = 1)) AS withdrawable`

// requestFromSQL joins the case c with its reference, type, governance and unit.
const requestFromSQL = `
FROM case_file c
JOIN subject_ref sr ON sr.id = c.id
JOIN case_type ct ON ct.id = c.case_type_id
JOIN record_metadata rm ON rm.subject_id = c.id AND rm.deleted_at IS NULL
LEFT JOIN org_unit ou ON ou.id = rm.owner_org_id`

const listRequestsSQL = `
SELECT ` + requestColumns + requestFromSQL + `
WHERE ` + openRequesterEdgeSQL + `
ORDER BY c.opened_at DESC, c.id;`

// getRequestSQL reads one request of the citizen; no row when the case is not
// one of its requests (or is deleted).
const getRequestSQL = `
SELECT ` + requestColumns + requestFromSQL + `
WHERE c.id = @case_id AND ` + openRequesterEdgeSQL + `;`

// stepsSQL lists the status changes of a case from its SYSTEM entries, the
// status they moved to only (never the reason).
const stepsSQL = `
SELECT CASE e.metadata->>'to'
         WHEN 'OPEN' THEN 1 WHEN 'IN_PROGRESS' THEN 2 WHEN 'SUSPENDED' THEN 3 WHEN 'CLOSED' THEN 4
       END::smallint AS status,
       e.created_at AS at
FROM case_timeline_entry e
WHERE e.case_id = @case_id AND e.entry_type = 7 AND e.metadata->>'event' = 'CASE_STATUS_CHANGED'
  AND e.metadata->>'to' IN ('OPEN', 'IN_PROGRESS', 'SUSPENDED', 'CLOSED')
ORDER BY e.created_at, e.id;`

// sharedEntriesSQL lists the validated or locked entries shared with the
// requester, with the shared versions each cites; a filing comes before its
// acknowledgement, written in the same transaction.
const sharedEntriesSQL = `
SELECT e.id, e.entry_type, e.title, e.body, e.occurred_at, s.shared_at,
       coalesce(e.metadata->>'origin', '') = 'REQUESTER' AS from_requester,
       coalesce(e.metadata->>'answers', '') AS answers_entry_id,
       ` + answeredSQL + ` AS answered,
       coalesce(ARRAY(
           SELECT l.document_version_id
           FROM timeline_document_link l
           JOIN requester_share ds ON ds.case_id = e.case_id AND ds.document_version_id = l.document_version_id
           WHERE l.timeline_entry_id = e.id AND l.removed_at IS NULL
           ORDER BY l.created_at
       ), '{}') AS version_ids,
       coalesce((e.metadata->>'filing')::boolean, false) AS filing,
       coalesce(e.metadata->>'event', '') = '` + ackEvent + `' AS acknowledgement
FROM requester_share s
JOIN case_timeline_entry e ON e.id = s.entry_id
WHERE s.case_id = @case_id AND e.status IN (2, 3)
ORDER BY e.occurred_at, e.created_at, filing DESC, e.id;`

// sharedDocumentsSQL lists the document versions shared with the requester,
// leaving out a document deleted since.
const sharedDocumentsSQL = `
SELECT s.document_id, s.document_version_id AS version_id, v.version_no, d.title,
       coalesce(b.mime_type, '') AS mime_type, coalesce(b.file_size_bytes, 0) AS size_bytes,
       s.shared_at, s.shared_by = @operator_id AS from_requester
FROM requester_share s
JOIN document d ON d.id = s.document_id
JOIN document_version v ON v.id = s.document_version_id
JOIN record_metadata rm ON rm.subject_id = d.id AND rm.deleted_at IS NULL
LEFT JOIN content_blob b ON b.id = v.content_blob_id
WHERE s.case_id = @case_id AND s.document_version_id IS NOT NULL
ORDER BY s.shared_at, s.id;`

// sharedContentSQL finds a version shared with the citizen on one of its
// requests, with the bytes still held.
const sharedContentSQL = `
SELECT d.id AS document_id, v.id AS version_id, d.title, b.storage_ref, b.mime_type, rm.confidentiality_level
FROM requester_share s
JOIN case_file c ON c.id = s.case_id
JOIN record_metadata crm ON crm.subject_id = c.id AND crm.deleted_at IS NULL
JOIN document d ON d.id = s.document_id
JOIN record_metadata rm ON rm.subject_id = d.id AND rm.deleted_at IS NULL
JOIN document_version v ON v.id = s.document_version_id
JOIN content_blob b ON b.id = v.content_blob_id AND b.disposed_at IS NULL AND b.storage_ref <> ''
WHERE s.document_version_id = @version_id AND ` + openRequesterEdgeSQL + `
LIMIT 1;`

// sharedRequestEntrySQL finds a REQUEST entry of the case shared with its requester.
const sharedRequestEntrySQL = `
SELECT e.title
FROM requester_share s
JOIN case_timeline_entry e ON e.id = s.entry_id
WHERE s.case_id = @case_id AND s.entry_id = @entry_id AND e.entry_type = 4 AND e.status IN (2, 3);`

const insertShareSQL = `
INSERT INTO requester_share (case_id, entry_id, document_id, document_version_id, shared_by)
VALUES (@case_id, @entry_id, @document_id, @document_version_id, @shared_by)
RETURNING id, case_id, entry_id, document_id, document_version_id, shared_by, shared_at;`

// listSharesSQL labels each share: the entry's title, or the document's title
// and version number (the adapter blanks a title the caller may not read).
const listSharesSQL = `
SELECT s.id, s.case_id, s.entry_id, s.document_id, s.document_version_id, s.shared_by, s.shared_at,
       COALESCE(e.title, d.title, '') AS label, v.version_no
FROM requester_share s
LEFT JOIN case_timeline_entry e ON e.id = s.entry_id
LEFT JOIN document d ON d.id = s.document_id
LEFT JOIN document_version v ON v.id = s.document_version_id
WHERE s.case_id = @case_id
ORDER BY s.shared_at, s.id;`

// hasPortalRequesterSQL tells whether a requester of the case has an active portal account.
const hasPortalRequesterSQL = `
SELECT EXISTS (
    SELECT 1
    FROM subject_relationship r
    JOIN relationship_type rt ON rt.id = r.relationship_type_id
    JOIN portal_account pa ON pa.actor_id = r.target_subject_id AND pa.disabled_at IS NULL
    WHERE rt.code = 'CASE_HAS_ACTOR_REQUESTER' AND r.source_subject_id = @case_id
      AND r.deleted_at IS NULL AND r.valid_to IS NULL
);`

// hasRequesterSQL tells whether the case has a requester at all.
const hasRequesterSQL = `
SELECT EXISTS (
    SELECT 1
    FROM subject_relationship r
    JOIN relationship_type rt ON rt.id = r.relationship_type_id
    WHERE rt.code = 'CASE_HAS_ACTOR_REQUESTER' AND r.source_subject_id = @case_id
      AND r.deleted_at IS NULL AND r.valid_to IS NULL
);`

// shareableEntrySQL reads an entry of the case that may be shared: validated
// or locked, visible to the participants, neither a SYSTEM entry nor an AI proposal.
const shareableEntrySQL = `
SELECT EXISTS (
    SELECT 1 FROM case_timeline_entry e
    WHERE e.id = @entry_id AND e.case_id = @case_id AND e.status IN (2, 3)
      AND e.visibility = 1 AND e.entry_type NOT IN (7, 8)
);`

// shareableVersionSQL reads the document of a version linked to the case by an
// open CASE_HAS_DOCUMENT edge, live; no row otherwise.
const shareableVersionSQL = `
SELECT v.document_id
FROM document_version v
JOIN record_metadata rm ON rm.subject_id = v.document_id AND rm.deleted_at IS NULL
WHERE v.id = @version_id AND EXISTS (
    SELECT 1
    FROM subject_relationship r
    JOIN relationship_type rt ON rt.id = r.relationship_type_id
    WHERE rt.code = 'CASE_HAS_DOCUMENT' AND r.source_subject_id = @case_id
      AND r.target_subject_id = v.document_id AND r.deleted_at IS NULL AND r.valid_to IS NULL
);`

// accountColumns are the columns of an Account.
const accountColumns = `id, actor_id, external_id, created_at, created_by, disabled_at, disabled_by, disabled_reason`

// personActorSQL tells whether the subject is a live PERSON actor.
const personActorSQL = `
SELECT EXISTS (
    SELECT 1 FROM actor a
    JOIN record_metadata rm ON rm.subject_id = a.id AND rm.deleted_at IS NULL
    WHERE a.id = @actor_id AND a.actor_kind = 1
);`

const insertAccountSQL = `
INSERT INTO portal_account (actor_id, external_id, created_by)
VALUES (@actor_id, @external_id, @operator_id)
RETURNING ` + accountColumns + `;`

const disableAccountSQL = `
UPDATE portal_account
SET disabled_at = now(), disabled_by = @operator_id, disabled_reason = @reason
WHERE id = @id AND disabled_at IS NULL
RETURNING ` + accountColumns + `;`

const getAccountSQL = `SELECT ` + accountColumns + ` FROM portal_account WHERE id = @id;`

const listAccountsSQL = `
SELECT ` + accountColumns + `
FROM portal_account
WHERE actor_id = @actor_id
ORDER BY disabled_at IS NOT NULL, created_at DESC;`

// --- filing a request (GLD-101) -------------------------------------------------

// genericRequestType is the seeded catch-all case type, « Autre demande » on
// the portal, listed after the others.
const genericRequestType = "GENERIC_REQUEST"

// portalCaseTypesSQL lists the active case types open to the portal whose
// responsible unit is live.
const portalCaseTypesSQL = `
SELECT ct.code, coalesce(nullif(ct.portal_label, ''), ct.label) AS label, ct.portal_help AS help
FROM case_type ct
JOIN org_unit ou ON ou.id = ct.responsible_org_unit_id AND ou.dissolved_at IS NULL
WHERE ct.is_active AND ct.portal_open
ORDER BY ct.code = '` + genericRequestType + `', label, ct.code;`

// portalCaseTypeUnitSQL reads the responsible unit of a case type the portal
// offers; no row when it does not offer it.
const portalCaseTypeUnitSQL = `
SELECT ct.responsible_org_unit_id
FROM case_type ct
JOIN org_unit ou ON ou.id = ct.responsible_org_unit_id AND ou.dissolved_at IS NULL
WHERE ct.code = @code AND ct.is_active AND ct.portal_open;`

// lockAccountSQL locks the citizen's active account, so that its filings are
// counted one at a time.
const lockAccountSQL = `
SELECT id FROM portal_account WHERE id = @account_id AND disabled_at IS NULL FOR UPDATE;`

// filingsTodaySQL counts the cases the citizen filed since midnight in Zurich.
const filingsTodaySQL = `
SELECT count(*)::int
FROM case_file c
WHERE c.created_by = @operator_id
  AND c.created_at >= (date_trunc('day', now() AT TIME ZONE 'Europe/Zurich') AT TIME ZONE 'Europe/Zurich');`

// openTriageTaskSQL locks the open triage task of a request the citizen filed;
// no row once an employee took it in charge (or for a case it did not file).
const openTriageTaskSQL = `
SELECT t.id
FROM case_task t
JOIN case_file c ON c.id = t.case_id
WHERE t.case_id = @case_id AND t.origin = 5 AND t.status = 1 AND c.created_by = @operator_id
FOR UPDATE OF t;`
