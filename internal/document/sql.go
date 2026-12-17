package document

import (
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// SQL fragments for the document repository. Column projections are the single
// source of truth for pgx named scanning (columns map to `db` tags).
//
// Queries use pgx v5 named parameters (@name) bound through pgx.NamedArgs at the
// call sites. Named binding keeps the argument list self-documenting and lets the
// SQL and the Go call site be read side by side without counting positions.

const documentColumns = `
d.id, d.document_type_id, d.title, d.description, d.official_date,
d.external_system, d.external_id, d.external_url, d.language, d.status, d.metadata,
d.current_version_id, d.created_at, d.created_by, d.updated_at`

const insertDocumentSQL = `
INSERT INTO document AS d (
    id, document_type_id, title, description, official_date,
    external_system, external_id, external_url, language, status, metadata, created_by
) VALUES (
    @id, @document_type_id, @title, @description, @official_date,
    @external_system, @external_id, @external_url, @language, @status, @metadata, @created_by
)
RETURNING ` + documentColumns + `;`

const getDocumentSQL = `
SELECT ` + documentColumns + `
FROM document d
WHERE d.id = @id;`

const updateDocumentMetadataSQL = `
UPDATE document d
SET title = @title, description = @description, official_date = @official_date, language = @language, metadata = @metadata
WHERE d.id = @id
RETURNING ` + documentColumns + `;`

// setCurrentVersionSQL points a document at its new current version and aligns
// its status (FINAL when that version is final, DRAFT otherwise).
const setCurrentVersionSQL = `
UPDATE document d
SET current_version_id = @version_id, status = @status
WHERE d.id = @id
RETURNING ` + documentColumns + `;`

const setDocumentStatusSQL = `
UPDATE document d
SET status = @status
WHERE d.id = @id
RETURNING ` + documentColumns + `;`

// findReusableDocumentSQL finds the oldest live (not soft-deleted) document with
// a version backed by the blob that the viewer may read: the target of automatic
// reuse (spec v2 §20).
var findReusableDocumentSQL = `
SELECT ` + documentColumns + `
FROM document d
JOIN record_metadata rm ON rm.subject_id = d.id
WHERE rm.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM document_version v WHERE v.document_id = d.id AND v.content_blob_id = @content_blob_id)
  AND ` + rights.ReadableSQL("d.id", "rm") + `
ORDER BY d.created_at
LIMIT 1;`

// --- document_version --------------------------------------------------------

const versionColumns = `
v.id, v.document_id, v.version_no, v.content_blob_id, v.page_count, v.is_final,
v.is_record, v.validated_at, v.validated_by, v.metadata, v.created_at, v.created_by`

// insertVersionSQL appends the next version of a document. Callers hold the
// document's record_metadata row lock (EnsureMutableTx), which serializes
// concurrent additions, so max(version_no) + 1 cannot collide.
const insertVersionSQL = `
INSERT INTO document_version AS v (
    document_id, version_no, content_blob_id, page_count, is_final, is_record,
    validated_at, validated_by, metadata, created_by
) VALUES (
    @document_id,
    (SELECT coalesce(max(version_no), 0) + 1 FROM document_version WHERE document_id = @document_id),
    @content_blob_id, @page_count, @is_final, @is_record,
    CASE WHEN @is_final::boolean THEN now() END,
    CASE WHEN @is_final::boolean THEN @created_by ELSE '' END,
    @metadata, @created_by
)
RETURNING ` + versionColumns + `;`

const getVersionsByIDsSQL = `
SELECT ` + versionColumns + `
FROM document_version v
WHERE v.id = ANY(@ids::uuid[]);`

// contentVersionSQL is the version to download: the one given (of this
// document) or, without one, the document's current version.
const contentVersionSQL = `
SELECT ` + versionColumns + `
FROM document_version v
JOIN document d ON d.id = v.document_id
WHERE v.document_id = @document_id
  AND v.id = COALESCE(@version_id::uuid, d.current_version_id);`

// recordVerificationSQL sets (VERIFIED) or clears the last successful
// verification of a blob, unless its bytes changed meanwhile (an identical
// upload restoring destroyed bytes, an elimination); it returns verified_at.
const recordVerificationSQL = `
UPDATE content_blob
SET verified_at = CASE WHEN @verified THEN now() END
WHERE id = @id AND storage_ref = @storage_ref
RETURNING verified_at;`

const listVersionsSQL = `
SELECT ` + versionColumns + `
FROM document_version v
WHERE v.document_id = @document_id
ORDER BY v.version_no DESC;`

// finalizeCurrentVersionSQL validates the current version once; zero rows means
// it was already final (finalizing is then idempotent).
const finalizeCurrentVersionSQL = `
UPDATE document_version v
SET is_final = true, validated_at = now(), validated_by = @operator_id
WHERE v.id = (SELECT current_version_id FROM document WHERE id = @document_id)
  AND v.validated_at IS NULL
RETURNING ` + versionColumns + `;`

// --- content_blob ------------------------------------------------------------

const blobColumns = `
b.id, b.sha256, b.storage_ref, b.mime_type, b.file_size_bytes, b.created_at, b.created_by, b.verified_at, b.disposed_at`

// insertBlobSQL registers content, or refreshes the blob that already holds
// the digest: its upload time restarts the orphan delay (GLD-045), and a blob
// whose bytes Goéland does not hold (destroyed by an elimination or the orphan
// collection, or imported without its bytes) takes the new bytes. The caller
// keeps its bytes only when the returned storage_ref is theirs. Zero rows
// means the digest is registered with another size (see RegisterBlob). The
// uploader is recorded in content_upload, which entitles them to attach the
// blob (GLD-104).
const insertBlobSQL = `
WITH b AS (
    INSERT INTO content_blob AS b (sha256, storage_ref, mime_type, file_size_bytes, created_by, uploaded_at)
    VALUES (@sha256, @storage_ref, @mime_type, @file_size_bytes, @created_by, now())
    ON CONFLICT (sha256) DO UPDATE
        SET storage_ref = CASE WHEN b.storage_ref = '' THEN EXCLUDED.storage_ref ELSE b.storage_ref END,
            disposed_at = NULL,
            uploaded_at = now()
        WHERE b.file_size_bytes = EXCLUDED.file_size_bytes
    RETURNING ` + blobColumns + `
), upload AS (
    INSERT INTO content_upload (content_blob_id, uploaded_by)
    SELECT b.id, @created_by FROM b
    ON CONFLICT (content_blob_id, uploaded_by) DO UPDATE SET uploaded_at = now()
)
SELECT ` + blobColumns + ` FROM b;`

const getBlobBySHA256SQL = `
SELECT ` + blobColumns + `
FROM content_blob b
WHERE b.sha256 = @sha256;`

// lockBlobForVersionSQL loads the blob a new version will reference and holds
// it FOR SHARE until the commit, so the orphan collection, which locks FOR
// UPDATE, cannot destroy its bytes in between (GLD-045). entitled tells whether
// the viewer may attach it: they uploaded these bytes, or they may read a live
// document holding them (GLD-104).
var lockBlobForVersionSQL = `
SELECT ` + blobColumns + `,
    EXISTS (SELECT 1 FROM content_upload u WHERE u.content_blob_id = b.id AND u.uploaded_by = @viewer_id)
    OR EXISTS (
        SELECT 1
        FROM document_version v
        JOIN record_metadata rm ON rm.subject_id = v.document_id
        WHERE v.content_blob_id = b.id
          AND rm.deleted_at IS NULL
          AND ` + rights.ReadableSQL("v.document_id", "rm") + `
    ) AS entitled
FROM content_blob b
WHERE b.id = @id
FOR SHARE OF b;`

const getBlobsByIDsSQL = `
SELECT ` + blobColumns + `
FROM content_blob b
WHERE b.id = ANY(@ids::uuid[]);`

// --- document_type -----------------------------------------------------------

const documentTypeColumns = `id, code, label, description, category, is_active`

const getDocumentTypeByCodeSQL = `
SELECT ` + documentTypeColumns + `
FROM document_type
WHERE code = @code;`

const getDocumentTypesByIDsSQL = `
SELECT ` + documentTypeColumns + `
FROM document_type
WHERE id = ANY(@ids::uuid[]);`

const listDocumentTypesSQL = `
SELECT ` + documentTypeColumns + `
FROM document_type
WHERE (NOT @only_active OR is_active = true)
ORDER BY label, code;`

// --- search ------------------------------------------------------------------

// documentSortFields are the sortable columns of the document list (GLD-055).
var documentSortFields = map[string]sqlkit.SortField{
	"my_activity":   core.MyActivitySortField("d.id"),
	"created_at":    {Expr: "d.created_at"},
	"title":         {Expr: "d.title"},
	"official_date": {Expr: "d.official_date", Nullable: true},
	"status":        {Expr: "d.status"},
	"is_final":      {Expr: "cv.is_final", Nullable: true},
	"document_type": {Expr: "dt.label", Join: "JOIN document_type dt ON dt.id = d.document_type_id"},
}

// defaultDocumentSort is the order of the document list without order_by: newest first.
var defaultDocumentSort = sqlkit.Sort{Field: "created_at", Desc: true}

// documentMatchSQL is the match of a document search: full-text over the
// generated tsvector (folded through immutable_unaccent, migration 0005, so
// "chateau" finds "château") plus governance, official date and creation
// filters, within scope, over from
// (the table, or a window of its newest rows), keyed by the sort field f.
func documentMatchSQL(scope, from string, f sqlkit.SortField) string {
	return `
SELECT d.id AS id, ` + f.Expr + ` AS sort_key
FROM ` + from + ` d
` + core.MetadataLateralSQL("d.id") + `
LEFT JOIN document_version cv ON cv.id = d.current_version_id
` + f.Join + `
WHERE (@query = '' OR ` + sqlkit.TextMatchSQL("d.search_vector") + `)
  AND (@document_type_code = '' OR d.document_type_id = (SELECT id FROM document_type WHERE code = @document_type_code))
  AND rm.confidentiality_level <= @confidentiality_max
  AND (NOT @only_records OR cv.is_record)
  AND (NOT @only_final OR cv.is_final)
  AND (@include_deleted OR rm.deleted_at IS NULL)
  AND ` + sqlkit.DayRangeSQL("d.official_date", "official") + `
  AND ` + core.RecordFilterSQL("d") + `
` + scope + `
  AND ` + rights.ReadableSQL("d.id", "rm")
}

// documentScope selects the documents of a case, a thing, both or none.
type documentScope int

const (
	scopeAll documentScope = iota
	scopeCase
	scopeThing
	scopeCaseThing
)

// The scopes of a document search. A case or thing scope is a top-level IN, so
// the plan starts from the few edges of that subject; nested in an OR with the
// "no scope" case, PostgreSQL scanned every document (GLD-053: 2 s → 20 ms).
const (
	caseScopeSQL = `  AND d.id IN (
        SELECT sr.target_subject_id FROM subject_relationship sr
        JOIN relationship_type rt ON rt.id = sr.relationship_type_id AND rt.code = 'CASE_HAS_DOCUMENT'
        WHERE sr.deleted_at IS NULL AND sr.valid_to IS NULL AND sr.source_subject_id = @case_id)`
	thingScopeSQL = `  AND d.id IN (
        SELECT sr.source_subject_id FROM subject_relationship sr
        WHERE sr.deleted_at IS NULL AND sr.valid_to IS NULL AND sr.target_subject_id = @thing_id)`
)

// searchDocumentsSQL holds the search of each scope and sort. The unscoped one
// counts within a window of the newest documents (sqlkit.WindowedPageSQL).
var searchDocumentsSQL = map[documentScope]map[sqlkit.Sort]string{
	scopeAll: sqlkit.SortedQueries(documentSortFields, func(f sqlkit.SortField, desc bool) string {
		return sqlkit.WindowedPageSQL(documentMatchSQL("", "document", f),
			documentMatchSQL("", "(SELECT * FROM document ORDER BY created_at DESC, id DESC LIMIT @scan_window)", f),
			"document", documentColumns, "document", "d", f.Order(desc))
	}),
	scopeCase:      scopedDocumentQueries(caseScopeSQL),
	scopeThing:     scopedDocumentQueries(thingScopeSQL),
	scopeCaseThing: scopedDocumentQueries(caseScopeSQL + "\n" + thingScopeSQL),
}

// scopedDocumentQueries builds the queries of every sort within scope.
func scopedDocumentQueries(scope string) map[sqlkit.Sort]string {
	return sqlkit.SortedQueries(documentSortFields, func(f sqlkit.SortField, desc bool) string {
		return sqlkit.CappedPageSQL(documentMatchSQL(scope, "document", f), documentColumns, "document", "d", f.Order(desc))
	})
}

// --- document_type administration (GLD-040) ---------------------------------------------

const insertDocumentTypeSQL = `
INSERT INTO document_type (code, label, description, category)
VALUES (@code, @label, @description, @category)
RETURNING ` + documentTypeColumns + `;`

const getDocumentTypeForUpdateSQL = `
SELECT ` + documentTypeColumns + `
FROM document_type
WHERE code = @code
FOR UPDATE;`

// updateDocumentTypeSQL replaces the fields given (NULL keeps the current value); the
// code is immutable.
const updateDocumentTypeSQL = `
UPDATE document_type
SET label = coalesce(@label::text, label),
    description = coalesce(@description::text, description),
    category = coalesce(@category::text, category),
    is_active = coalesce(@is_active::boolean, is_active)
WHERE code = @code
RETURNING ` + documentTypeColumns + `;`
