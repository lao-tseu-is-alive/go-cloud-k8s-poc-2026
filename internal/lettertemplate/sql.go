package lettertemplate

import "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"

const selectTemplatesSQL = `
SELECT t.id, t.case_type_id, ct.code AS case_type_code, ct.label AS case_type_label, dt.code AS document_type_code,
       t.name, t.description, t.is_active, t.created_at, t.created_by
FROM letter_template t
JOIN case_type ct ON ct.id = t.case_type_id
JOIN document_type dt ON dt.id = t.document_type_id
`

const listTemplatesSQL = selectTemplatesSQL + `
WHERE (@case_type_code::text = '' OR ct.code = @case_type_code) AND (t.is_active OR @include_inactive::boolean)
ORDER BY ct.label, lower(t.name), t.id;`

const getTemplateSQL = selectTemplatesSQL + `WHERE t.id = @id;`

// lockTemplateSQL serializes the changes of one template.
const lockTemplateSQL = selectTemplatesSQL + `WHERE t.id = @id FOR UPDATE OF t;`

const selectVersionsSQL = `
SELECT v.id, v.template_id, v.version_no, v.source_blob_id, sb.storage_ref AS source_ref,
       v.document_blob_id, db.storage_ref AS document_ref, v.field_codes, v.comment, v.created_at, v.created_by
FROM letter_template_version v
JOIN content_blob sb ON sb.id = v.source_blob_id
JOIN content_blob db ON db.id = v.document_blob_id
`

const listVersionsSQL = selectVersionsSQL + `WHERE v.template_id = @id ORDER BY v.version_no DESC;`

// currentVersionsSQL returns the last version of each template.
const currentVersionsSQL = selectVersionsSQL + `
WHERE v.template_id = ANY(@ids::uuid[])
  AND v.version_no = (SELECT max(m.version_no) FROM letter_template_version m WHERE m.template_id = v.template_id);`

const insertTemplateSQL = `
INSERT INTO letter_template (id, case_type_id, document_type_id, name, description, created_by)
SELECT @id, ct.id, dt.id, @name, @description, @operator_id
FROM case_type ct, document_type dt
WHERE ct.code = @case_type_code AND dt.code = @document_type_code AND dt.is_active;`

const updateTemplateSQL = `
UPDATE letter_template
SET name = @name, description = @description, is_active = @is_active, updated_at = now()
WHERE id = @id;`

const insertVersionSQL = `
INSERT INTO letter_template_version (template_id, version_no, source_blob_id, document_blob_id, field_codes, comment, created_by)
VALUES (@template_id, @version_no, @source_blob_id, @document_blob_id, @field_codes, @comment, @operator_id);`

// caseValuesSQL reads the case a letter is about, and who writes it.
const caseValuesSQL = `
SELECT c.case_type_id, c.title, coalesce(sr.business_ref, '') AS reference, c.description, c.opened_at,
       coalesce((SELECT u.display_name FROM app_user u WHERE u.user_id = @operator_id), '') AS author
FROM case_file c
JOIN subject_ref sr ON sr.id = c.id
WHERE c.id = @case_id;`

// openEdge keeps the relationships in force of the case of a letter.
const openEdge = `r.source_subject_id = @case_id AND r.deleted_at IS NULL
  AND (r.valid_from IS NULL OR r.valid_from <= now()) AND (r.valid_to IS NULL OR r.valid_to > now())
  AND rm.deleted_at IS NULL`

// actorValuesSQL reads the first linked actor of a role the viewer may read,
// with its principal (else oldest) current address, and how many there are.
var actorValuesSQL = `
SELECT a.id, a.display_name AS name, count(*) OVER () AS candidates,
       coalesce(ad.street, '') AS street, coalesce(ad.house_number, '') AS house_number,
       coalesce(ad.address_line2, '') AS complement, coalesce(ad.postal_code, '') AS postal_code,
       coalesce(ad.locality, '') AS locality, coalesce(ad.country_code, '') AS country_code
FROM subject_relationship r
JOIN relationship_type rt ON rt.id = r.relationship_type_id AND rt.code = @role
JOIN actor a ON a.id = r.target_subject_id
JOIN record_metadata rm ON rm.subject_id = a.id
LEFT JOIN LATERAL (
    SELECT x.street, x.house_number, x.address_line2, x.postal_code, x.locality, x.country_code
    FROM actor_address aa JOIN address x ON x.id = aa.address_id
    WHERE aa.actor_id = a.id AND aa.ended_at IS NULL
    ORDER BY aa.is_principal DESC, aa.created_at, aa.id LIMIT 1
) ad ON true
WHERE ` + openEdge + `
  AND ` + rights.ReadableSQL("a.id", "rm") + `
ORDER BY r.created_at, r.id
LIMIT 1;`

// unitValuesSQL reads the unit managing the case: the one linked as manager,
// else the unit owning the case.
var unitValuesSQL = `
SELECT u.id, u.label AS name, u.abbreviation, u.email, count(*) OVER (PARTITION BY m.rank) AS candidates
FROM (
    SELECT r.target_subject_id AS unit_id, 1 AS rank, r.created_at
    FROM subject_relationship r
    JOIN relationship_type rt ON rt.id = r.relationship_type_id AND rt.code = 'CASE_HAS_ORG_UNIT_MANAGER'
    JOIN record_metadata rm ON rm.subject_id = r.target_subject_id
    WHERE ` + openEdge + `
    UNION ALL
    SELECT o.owner_org_id, 2, o.created_at FROM record_metadata o WHERE o.subject_id = @case_id AND o.owner_org_id IS NOT NULL
) m
JOIN org_unit u ON u.id = m.unit_id
WHERE ` + rights.ReadableSQL("u.id", "") + `
ORDER BY m.rank, m.created_at, u.id
LIMIT 1;`

// thingValuesSQL reads the things the case concerns, one more than allowed.
var thingValuesSQL = `
SELECT t.id, t.name, tt.code AS type_code, tt.label AS type_label, t.description, t.external_ref AS reference,
       coalesce(p.parcel_number, '') AS parcel_number, coalesce(p.egrid, '') AS egrid
FROM subject_relationship r
JOIN relationship_type rt ON rt.id = r.relationship_type_id AND rt.code = 'CASE_CONCERNS_THING'
JOIN thing t ON t.id = r.target_subject_id
JOIN thing_type tt ON tt.id = t.thing_type_id
JOIN record_metadata rm ON rm.subject_id = t.id
LEFT JOIN thing_parcel p ON p.thing_id = t.id
WHERE ` + openEdge + `
  AND ` + rights.ReadableSQL("t.id", "rm") + `
ORDER BY r.created_at, r.id
LIMIT @limit;`
