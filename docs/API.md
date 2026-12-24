# API

Level 2 of the [documentation index](README.md). How to call the server: the two surfaces every RPC has (REST/JSON and Connect/gRPC), the routes, and curl examples. The contract itself is `proto/goeland/v1/*.proto` and the generated [`api/openapi/goeland.swagger.yaml`](../api/openapi/goeland.swagger.yaml).

## Calling the API

Every RPC is reachable two ways via the Vanguard transcoder:

1. **REST/JSON** (from `google.api.http` annotations) — plain HTTP, documented in
   `api/openapi/goeland.swagger.yaml`. **No special header needed.**
2. **Connect / gRPC / gRPC-Web** on `/<fully-qualified-service>/<Method>`.

Services:

- `goeland.v1.CoreService` — `CreateSubjectRef`, `GetSubjectRef`, `LinkSubjects`,
  `UnlinkSubjects`, `ListRelationships`, `ListRelationshipTypes`, `ListAuditEvents`
- `goeland.v1.DocumentService` — `CreateDocument`, `GetDocument`,
  `UpdateDocumentMetadata`, `FinalizeDocument`, `VerifyDocumentIntegrity`, `VerifyDocumentContent`,
  `SearchDocuments`, `LinkDocument`, `DeleteDocument`, `ListDocumentTypes`
- `goeland.v1.ActorService` — `CreateActor`, `GetActor`, `UpdateActor`,
  `SearchActors`, `DeleteActor`, `ListOrganizationCategories`
- `goeland.v1.AccessService` — `GetMyAccess`, `ListGrants`, `SetGrant`, `RevokeGrant`, and the
  security groups (`ListGroups`, `GetGroup`, `CreateGroup`, `UpdateGroup`, `ArchiveGroup`,
  `AddGroupMember`, `RemoveGroupMember`)
- and `CaseService`, `ThingService`, `TimelineService`, `TaskService`, `CirculationService`,
  `OrgUnitService` (see the OpenAPI file for every RPC)

Access is checked per subject (GLD-048): a refused call answers 403 `PERMISSION_DENIED`
(see [SECURITY_MODEL.md](SECURITY_MODEL.md)).

### REST (recommended for curl / browsers)

Every service is annotated (see `api/openapi/goeland.swagger.yaml` for the full contract).

DocumentService: `GET /api/document-types` · `POST /api/documents` · `GET /api/documents/{id}` ·
`PATCH /api/documents/{id}` · `POST /api/documents/{id}/finalize` ·
`GET /api/documents/{id}/integrity` · `POST /api/documents/{id}/verify-content` ·
`GET /api/documents/search` ·
`POST /api/documents/{id}/links` · `DELETE /api/documents/{id}` ·
`POST /api/documents/{documentId}/versions` · `GET /api/documents/{documentId}/versions`. Plus two
**out-of-proto** binary endpoints (see [FRONTEND.md](FRONTEND.md)):
`POST /api/documents/upload` and `GET /api/documents/{id}/content`; the PDF of a Word document,
`GET /api/documents/{id}/pdf`, is served by the letter templates module.

ActorService: `GET /api/organization-categories` · `POST /api/actors` ·
`GET /api/actors/{id}` · `PATCH /api/actors/{id}` · `GET /api/actors/search` ·
`DELETE /api/actors/{id}`.

CoreService: `POST /api/subjects` · `GET /api/subjects/{id}` · `POST /api/relationships` ·
`DELETE /api/relationships/{relationshipId}` · `GET /api/subjects/{subjectId}/relationships` ·
`GET /api/relationship-types` · `GET /api/subjects/{subjectId}/audit` ·
`POST /api/subjects/{subjectId}/business-ref` · `GET /api/subjects:lookup?businessRef=…&namespace=…` ·
`GET /api/subjects:search?query=…` (global search, GLD-064) ·
`GET /api/outbox` · `POST /api/outbox:replay` (transactional outbox, administrators, GLD-028).

```bash
BASE=http://127.0.0.1:8088
AUTH='Authorization: Bearer devtoken'

# List seeded document types
curl -s -H "$AUTH" "$BASE/api/document-types?onlyActive=true"

# Upload the bytes (server computes SHA-256, deduplicates, returns contentBlobId)
BLOB=$(curl -s -H "$AUTH" -F file=@plan-1234.pdf "$BASE/api/documents/upload" | jq -r .contentBlobId)

# Create a document with version 1 (subject_ref + record_metadata + version + audit atomically)
curl -s -H "$AUTH" -H 'Content-Type: application/json' -d '{
  "documentTypeCode":"PLAN","title":"Plan de masse v1","contentBlobId":"'"$BLOB"'",
  "initialGovernance":{"confidentialityLevel":1,"ownerOrgId":"<org-unit-uuid>"}
}' "$BASE/api/documents"

# Full-text search + finalize
curl -s -H "$AUTH" "$BASE/api/documents/search?query=masse"
curl -s -H "$AUTH" -H 'Content-Type: application/json' -d '{"reason":"signed","alsoLockGovernance":true}' \
  "$BASE/api/documents/<DOC_ID>/finalize"
```

### Connect / gRPC (RPC path)

> **Connect over curl:** unary Connect JSON requests on the RPC path must send the
> `Connect-Protocol-Version: 1` header (this is a Connect-protocol requirement, and
> only applies to the `/goeland.v1.*` RPC path — the REST `/api/*` paths above do not
> need it).

```bash
curl -s -H 'Authorization: Bearer devtoken' -H 'Content-Type: application/json' \
  -H 'Connect-Protocol-Version: 1' \
  -d '{"onlyActive":true}' $BASE/goeland.v1.DocumentService/ListDocumentTypes
```

## Routing: two surfaces (REST + RPC)

The shared Vanguard transcoder is mounted on **explicit prefixes** — `/api/` and
each fully-qualified RPC service path (`/goeland.v1.<Service>/`) — so the embedded
SPA can own the `/` catch-all. The specific `/health`, `/readiness`, `/goAppInfo`,
`/config` routes win by ServeMux specificity. The transcoder serves every RPC two ways:

1. **REST/JSON** from `google.api.http` annotations, e.g. `GET /api/documents/{id}`,
   `POST /api/documents`. Plain HTTP — **no special header**. Documented in the
   generated OpenAPI. When you add an RPC, add an annotation (see `document.proto`)
   or it will have no REST binding / OpenAPI entry.
2. **Connect / gRPC / gRPC-Web** on `/<fully-qualified-service>/<Method>`
   (`/goeland.v1.DocumentService/...`).

⚠️ **Connect-over-curl gotcha (RPC path only):** a unary Connect JSON request on the
`/goeland.v1.*` RPC path MUST send `Connect-Protocol-Version: 1`; otherwise Vanguard
treats the `application/json` POST as REST, finds no matching REST route on that path,
and returns 404. This is a Connect-protocol requirement — real Connect clients send it
automatically. The REST `/api/*` paths do **not** need it.

```bash
# REST (no header):
curl -s -H 'Authorization: Bearer <dev-token>' \
  'http://127.0.0.1:8088/api/document-types?onlyActive=true'

# Connect on the RPC path (header required):
curl -s -H 'Authorization: Bearer <dev-token>' -H 'Content-Type: application/json' \
  -H 'Connect-Protocol-Version: 1' \
  -d '{"onlyActive":true}' \
  http://127.0.0.1:8088/goeland.v1.DocumentService/ListDocumentTypes
```

`CoreService`, `DocumentService`, `ActorService` and `CaseService` are all annotated, so each has REST
bindings (CoreService: `/api/subjects`, `/api/relationships`, `/api/relationship-types`,
`/api/subjects/{id}/relationships`, `/api/subjects/{id}/audit`, `/api/subjects/{id}/business-ref`,
`/api/subjects:lookup`, `/api/subjects:search`, `/api/relationships/{id}/end`, `/api/me`, `/api/users:batchGet`, `/api/reference-changes`,
`/api/access-audit-events`, `/api/subjects/{subject_id}/relationship-summary`, `/api/outbox`,
`/api/outbox:replay`; ActorService:
`/api/actors`, `/api/actors/{id}`, `/api/actors/search`, `/api/organization-categories`;
CaseService: `/api/cases`, `/api/cases/{id}`, `/api/cases/{id}/transition`,
`/api/cases/search`, `/api/case-types`; ThingService: `/api/things`, `/api/things/{id}`,
`/api/things/search` (text, type, `bbox=e_min,n_min,e_max,n_max` in LV95), `/api/thing-types`;
CirculationService: `/api/cases/{case_id}/circulations`, `/api/circulations/{id}` (+ `/cancel`),
`/api/circulation-recipients/{recipient_id}/respond`;
TaskService: `/api/cases/{case_id}/tasks`, `/api/tasks/mine`, `/api/tasks/{id}` with `/assign`,
`/start`, `/complete`, `/cancel`, `/reopen`, `/api/task-types`; CoreService also `/api/users/search`;
AccessService: `/api/subjects/{subject_id}/access`, `/api/subjects/{subject_id}/grants`,
`/api/grants/{grant_id}/revoke`, `/api/groups` with `/{id}`, `/{id}/archive` and
`/{group_id}/members[/{user_id}/remove]`;
OrgUnitService: `/api/org-units` (flat tree), `/api/org-units/search`, `/api/org-units/{id}`,
`/api/org-units/{id}/dissolve`, `/api/org-unit-types`;
CaseExportService: `/api/cases/{case_id}/exports` (request, list), `/api/case-exports/{id}`;
LetterTemplateService: `/api/letter-fields`, `/api/letter-outlines`, `/api/letter-previews`, `/api/letter-templates` with
`/{id}` and `/{id}/versions`, `/api/cases/{case_id}/letters` (produce a letter), and outside the
transcoder `GET /api/letter-templates/{id}/versions/{version_no}/content` (`?source=true`: the letter
as uploaded) and `GET /api/documents/{id}/pdf` (`?versionId=`; 501 without a converter);
RetentionService: `/api/retention-policies` (+ `/{code}`), `/api/cases/{case_id}/retention`,
`/api/cases/{case_id}/retention-hold` (+ `/release`), `/api/retentions/due`,
`/api/case-types/{case_type_code}/apply-retention`, `/api/disposition-bordereaux` (+ `/{id}`, `/execute`,
`/simulate`, `/cancel`), `/api/disposition-items/mine`, `/api/disposition-items/{id}/decide`;
PortalService: `/api/portal/me`, `/api/portal/case-types`, `/api/portal/requests` (list, file; +
`/{case_id}`, `/{case_id}/answers`, `/{case_id}/withdraw`), `/api/portal/notifications` (+
`:read`), `/api/portal/notification-preferences`, plus
the plain `POST /api/portal/uploads` and `GET /api/portal/documents/{version_id}/content`;
PortalStaffService: `/api/cases/{case_id}/requester-shares`, `/api/portal-accounts` (+ `/{id}/disable`),
`/api/actors/{actor_id}/portal-accounts`;
NotificationService: `/api/notifications` (+ `:read`, `/failed`), `/api/notification-preferences`,
`/api/notification-subscriptions` (+ `/{id}`, GLD-111), `/api/notification-digest`;
TimelineService: `/api/cases/{case_id}/timeline`, `/api/timeline-entries/{id}` with
`/validate`, `/lock`, `/withdraw` and `/documents[/{document_id}]`).
