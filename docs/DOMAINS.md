# Domains

Level 2 of the [documentation index](README.md). What each domain owns and the rules it keeps, then the conventions shared by the lists, the searches and the relationship panels. The rules a change must respect are summarized in [`AGENTS.md`](../AGENTS.md); the state against the spec is [`requirements/IMPLEMENTATION_STATUS.md`](../requirements/IMPLEMENTATION_STATUS.md).

## Built domains

- **core** (`internal/core`) — transversal: `subject_ref` (+ optional `business_ref` in a
  namespace, allocated `YYYY-NNNNNN` by `business_ref_counter`), `record_metadata`,
  `audit_event`, `relationship_type`, `subject_relationship` → `CoreService`.
- **document** (`internal/document`) — modern GED entity → `DocumentService`.
- **actor** (`internal/actor`) — external persons & organizations → `ActorService`.
  Modelled from the real production `Acteur` schema (`actor_kind` PERSON/ORGANIZATION,
  typed `actor_contact`, seeded `organization_category`). Roles are NOT columns —
  actors attach via typed `CoreService` relationships (`CASE_HAS_ACTOR_*`,
  `DOCUMENT_*_ACTOR`); a person carries only a minimal identity (salutation, last and first
  name, GLD-039; display name derived as "<first> <last>" when blank) plus the register link
  — no birth date, AVS number or civil-registry data. Typed complements
  ("contacts": phone, e-mail, IDE, VAT, ...) are validated and stored normalized per type
  by `internal/actor/contacts.go` (E.164 phones, IDE check digit, ...); the SPA mirrors the rules
  in `utils/contactRules.ts` — change both together (both test suites read the shared cases in
  `internal/actor/testdata/contact_values.json`, so a one-sided change fails `make check`). Addresses (GLD-014) are `address` rows
  linked M:N by `actor_address` with a role (head office, branch, correspondence, billing,
  residence, other) and one principal. Replacing contacts or addresses is non-destructive (GLD-007): the
  rows that left the list are ended (`ended_at`, `ended_by`), identical ones are kept untouched, and the
  audit records only the counts (`contacts_ended`, `addresses_added`, ...). A branch acting as a
  distinct party or a contact person is another actor linked by `ACTOR_BRANCH_OF_ACTOR` /
  `ACTOR_CONTACT_PERSON_OF_ACTOR`.
- **case** (`internal/casefile`) — the affaire: `case_type` (with a business-reference
  namespace) + `case_file` → `CaseService`. Status lifecycle OPEN / IN_PROGRESS /
  SUSPENDED / CLOSED (`casefile.transitions`; closing and reopening need a reason, a
  closed case is frozen → `apperr.ErrInvalidState` = FAILED_PRECONDITION), independent of
  any workflow. The reference is allocated in the type namespace by default
  (`2026-000123` in namespace `OPC`). Participants, documents and related cases are typed relationships.
- **thing** (`internal/thing`) — business objects (parcel, building, street, tree...) →
  `ThingService`. Geometry is `geometry(Geometry, 2056)` (LV95) with a GIST index, exchanged
  as GeoJSON; it must be valid, inside Switzerland (rejects WGS84 degrees) and of a type
  fitting the thing type (polygonal parcel; point or polygonal building). Parcels carry commune
  OFS number + parcel number (unique) and EGRID, buildings EGID (unique), ECA number and RegBL
  status in 1:1 tables; land-rights roles are `THING_HAS_ACTOR_*` relationships.
- **timeline** (`internal/timeline`) — the case "suivis": `case_timeline_entry` +
  `timeline_document_link` → `TimelineService`. Entries belong to the case (not subjects;
  audited on the CASE subject). Only a DRAFT changes; VALIDATED / LOCKED / WITHDRAWN are
  immutable (DB triggers too) and a correction is a new entry (`corrects_entry_id`). Citing a
  document links it to the case (`CASE_HAS_DOCUMENT`) and validation pins its current version.
  `casefile` calls `timeline.EnsureNoDraftsTx` before closing and `timeline.RecordSystemEntryTx`
  on every status change (timeline never imports casefile).
- **orgunit** (`internal/orgunit`) — internal organizational units (never ACTORs): `org_unit_type`
  + `org_unit` → `OrgUnitService`, ORG_UNIT subjects in one tree without cycles (service check +
  trigger, tree mutations serialized by an advisory lock). No unique code: the abbreviation is
  inherited by sub-units; live siblings never share a label; `external_ref` keeps a source id.
  Dissolved, never deleted (only without live sub-units); a dissolved unit takes no child,
  owned subject (`record_metadata.owner_org_id`, a typed FK checked by
  `core.InsertRecordMetadataTx`) or relationship (`core.LinkSubjectsTx`). Mutations need
  `goeland:admin`. `cmd/goeland-import-orgunits` imports the real tree (structure only).
- **task** (`internal/task`) — case tasks: `task_type` + `case_task` + `case_task_assignment` →
  `TaskService`. Tasks belong to the case (not subjects; audited on the CASE subject; every
  mutation guarded by `guard.EnsureOpenCaseTx`). OPEN → IN_PROGRESS → DONE | CANCELLED, reopen
  with a reason (`task.moves`); one assignee (app_user or live org unit) or none, history kept;
  `origin` MANUAL, CIRCULATION, AI or PORTAL (WORKFLOW reserved; `Origin.PeopleOwned`: only a
  circulation's or a workflow's task belongs to its component). Completion / cancellation write SYSTEM timeline entries
  (`timeline.RecordSystemEntryTx`); `casefile` calls `task.EnsureNoOpenTasksTx` before closing.
  "My tasks" include the caller's units through `USER_MEMBER_OF_ORG_UNIT`.
- **circulation** (`internal/circulation`) — `case_circulation` + `case_circulation_recipient` →
  `CirculationService`: a composition of tasks. Each recipient (user or live unit) gets a task
  (`task.CreateTx`, origin CIRCULATION) when its step opens; only the circulation completes or
  cancels it (`task.MoveTx` with `MoveOptions{ByOrigin}`). An answer writes a locked RESPONSE
  entry (`timeline.RecordSystemEntryTx` with a Type), a fully answered step opens the next one,
  the last answer completes the circulation with a SYSTEM summary. `casefile` calls
  `circulation.EnsureNoOpenCirculationsTx` before closing. Import order: casefile → proposal →
  circulation → task → timeline → core (never the reverse); likewise casefile → retention → core.
- **proposal** (`internal/proposal`) — AI proposals with human validation (GLD-030, v2 §40) →
  `ProposalService`, stored in `ai_action` (`aiaction.InsertTx`, `internal/aiaction`). Only a
  request carrying `agentctx.WithOrigin` proposes (PERMISSION_DENIED otherwise): a task or a link
  (CONTRIBUTE on the open case, READ on the other end, checked with `task.CheckContentTx` /
  `core.CheckLinkTx`) or the answer of a circulation step addressed to its user
  (`circulation.AwaitingStepTx`). Accepting (possibly edited, `applied`) runs `task.CreateTx` (origin
  AI, a people-owned task like a manual one), `core.LinkSubjectsTx` or `circulation.RespondTx` as the
  person, with their rights, in the decision's transaction; an agent never decides. Rejecting needs a
  reason (the person it was made for, or MANAGE). An agent's timeline draft leaves a TIMELINE_ENTRY
  trace decided by `timeline` on validate / lock / withdraw (`aiaction.DecideTimelineDraftTraceTx`);
  closing a case expires pending proposals (`aiaction.ExpireCaseTx`, AI_PROPOSALS_EXPIRED).
- **portal** (`internal/portal`) — the citizen view (GLD-086) → `PortalService` (citizens) and
  `PortalStaffService` (employees). A token carrying `rights.ScopePortal` (`goeland:portal`) is a
  citizen's: `core.RecordingVerifier` keeps that scope alone and never records it as an `app_user`;
  `portal_account` maps its id to a person ACTOR, whose open `CASE_HAS_ACTOR_REQUESTER` edges are
  its requests. It sees only what an employee with CONTRIBUTE shared in the append-only
  `requester_share` (a validated or locked entry of participant visibility, or one document
  version), plus status steps without reasons; never reuse an employee RPC with a filter for it.
  Its answer to a REQUEST entry is a locked RESPONSE (`timeline.RecordRequesterAnswerTx`, origin
  REQUESTER) with attachments deposited by `document.DepositTx`, shared back. Reads and downloads
  are logged with the source REQUESTER (`ACCESS_SOURCE_REQUESTER` in the access log); the citizen's upload never reveals a digest or a reuse.
  It files a new request (GLD-101, `internal/portal/filing.go`) of a case type open to the portal
  (`case_type.portal_open`, which needs a live `responsible_org_unit_id`): `casefile.CreateTx` with
  no creator grant, owned by that unit (MANAGE), a REQUESTER filing entry
  (`timeline.RecordRequesterFilingTx`), a shared acknowledgement and a triage task of origin PORTAL
  (people handle it like a manual one) for the unit; at most `GOELAND_PORTAL_MAX_FILINGS_PER_DAY`
  per day (`apperr.ErrResourceExhausted`). While that task is OPEN it may withdraw the request
  (`task.MoveTx` with `AsServer`, then `casefile.TransitionTx` to CLOSED). Import order: portal →
  casefile (never the reverse).
- **access** (`internal/access`) — grants and security groups → `AccessService` (GLD-048). A grant gives
  READ < CONTRIBUTE < MANAGE < FULL_CONTROL on one subject to a user, a GROUP subject or an org
  unit (covering its sub-units); changes keep history, are audited on the subject, and the last
  FULL_CONTROL is kept. Membership is `USER_MEMBER_OF_GROUP`. Groups and their members are managed
  by administrators only (GLD-090: every group RPC that changes something requires `goeland:admin`).
  The effective level lives in `internal/rights` (see [SECURITY_MODEL.md](SECURITY_MODEL.md#authorization-access-log-and-read-filtering)).
- **caseexport** (`internal/caseexport`) — the case export (GLD-029, v2 §51) → `CaseExportService`:
  `RequestCaseExport` (MANAGE on the case, recorded as EXPORT in `access_audit_event` whether
  granted or refused, any confidentiality) queues a `case_export` row; `Service.Run`, started by
  `serve` on every replica, claims jobs with `FOR UPDATE SKIP LOCKED`, rebuilds the requester's
  view (`rights.ViewerTx`, the domain read services) and streams a ZIP into the blob store:
  `manifest.json` (a `CaseExportManifest`, protojson) and each blob once at `blobs/<sha256>`
  (digest checked while copying), plus EXPORT rows for the confidential documents included. Only
  the requester downloads a copy (`GET /api/case-exports/{id}/content`, `internal/caseexport/module/http.go`)
  while it holds MANAGE, and a transfer package (GLD-032) goes to a records manager, until `GOELAND_EXPORT_TTL_HOURS` (default 24) expires the bytes. It
  imports the domains; no domain imports it.
- **lettertemplate** (`internal/lettertemplate`) — letter templates (GLD-119) → `LetterTemplateService`.
  A template is reference data, not a subject: an existing Word letter whose changing values became
  fields, for the cases of one type. A holder of TEMPLATE_MANAGER (`goeland:templates`) uploads the
  letter, reads its outline (`OutlineLetter`: text and positions) and places fields of the server's
  catalogue (`catalogue.go`: case, requester, owner, managing unit, things). Each version keeps two
  blobs, the letter as uploaded and a working copy where every field is a Word content control
  (`w:sdt`) tagged with its code; the placements are not stored, they are read back from the
  controls, so a working copy edited in Word and uploaded again keeps its fields. Versions are
  numbered and immutable (trigger), a new one names the version it was prepared from
  (`apperr.ErrStaleVersion`), changes are logged in `reference_change`, and neither the orphan
  collection nor an elimination destroys these blobs. A column of a list (`trees[].name`) sits on
  one table row, repeated per element; the rows below that look like it are examples, removed from
  the letter. `GenerateLetter` needs CONTRIBUTE on an open case of the template's type, reads as
  the caller (what it may not read is missing; each subject read is logged), refuses a missing
  required value naming every such field, and deposits the DOCX as a draft document of the case,
  its template version in the metadata of `DOCUMENT_CREATED`. `PreviewLetter` fills a letter not saved
  yet with the catalogue's invented values (ordinary or long), as DOCX or PDF, and stores nothing. A
  field inserted against a word gets a space (`ooxml.InsertControl`). Notices report what to check: an
  optional field or a list left empty, or the first of several requesters, owners or managers.
  A letter that loads outside content (an image by URL, an OLE link) is refused: the PDF converter
  would fetch it. Edits go through `internal/platform/ooxml`, which rewrites only the bytes it
  targets, so the layout Word gave the letter stays. Trees have no typed girth, work, opinion or
  compensation, so such columns stay fixed text, repeated as they are and completed in Word.
- **retention** (`internal/retention`) — retention of closed cases (GLD-032 step A, v2 §35-36) →
  `RetentionService`: the `retention_policy` catalogue (duration, final disposition ARCHIVE /
  DESTROY / REVIEW, legal basis; `goeland:admin`, logged in `reference_change`), the case type's
  `default_retention_policy_code`, `subject_retention` (a snapshot of the policy taken at closing:
  `casefile` calls `retention.StartCaseRetentionTx` when closing and `EndCaseRetentionTx` when
  reopening, in its transition transaction; days in Europe/Zurich), `retention_hold` (legal hold,
  one active per case) and the due list. Holds and the due list need `goeland:records` (role
  RECORDS_MANAGER, given by `core.RecordingVerifier` like ADMIN → `goeland:admin`); reading a
  case's retention needs READ or that scope. Changes are audited on the CASE subject
  (`RETENTION_STARTED`, `RETENTION_ENDED`, `RETENTION_HOLD_PLACED` / `_RELEASED`). The case is the
  unit, its documents follow it. Step B1: a RECORDS_MANAGER gathers due cases (no hold, one open
  bordereau at a time) of one disposition in a `disposition_bordereau`; each `disposition_item` is
  approved by a holder of MANAGE on the case's live owning unit, or on the case without one, never
  by the preparer ("my tasks" lists them); executing an ARCHIVE bordereau queues a `case_export` of
  purpose TRANSFER (built with `rights.SystemViewer`, no read filter, downloaded by records managers,
  kept 90 days), records EXPORT, locks the case and marks its retention ARCHIVED, and keeps the
  proof manifest (stored as exact text, so its SHA-256 can be recomputed); every download of a
  transfer package is logged as DOWNLOAD. Executing a DESTROY bordereau (GLD-077,
  `internal/retention/elimination.go`) runs `SET LOCAL goeland.disposal = 'on'` and blanks what the audit,
  timeline and document version guards protect only through `eliminate_case_records`, a
  `SECURITY DEFINER` function of the schema owner (migrations `0037`, `0048`, GLD-105): the guards
  accept the blanking from the schema owner alone, and the function only for a case of an approved
  item of an open DESTROY bordereau and its linked documents. The
  case becomes a notice, its texts and audit states are erased, the documents only it held are
  blanked and logically deleted, and files no other version references are destroyed after the
  commit (`content_blob.disposed_at`; an identical upload stores them again). Never set that
  setting anywhere else. The execution of an elimination is refused unless the deployment set
  `GOELAND_DISPOSAL_ENABLED=true` (exactly; another value stops the server; `Deps.DisposalEnabled`,
  `PostgresRepository.EnableDisposal`); `SimulateElimination` runs it in a rolled-back transaction
  and reports the counts, whatever the flag. A failed or expired transfer package is rebuilt. The reference for this
  domain is `docs/RETENTION.md`: keep it true when the retention rules change. `record_metadata.retention_until` /
  `sort_final` are V1 fields, no longer written.
- **frontend** (`cmd/goeland-server/goeland-front`) — Vue 3 + Vuetify 4 SPA, vertical
  slices of the Document module (list/create+upload/detail/edit/finalize/verify/link/
  delete), the Actor module (list/create/detail/edit/activate/delete, addresses), the Case
  module (list/create/detail/edit/transition/link/delete, with its timeline, tasks and
  circulations panels), the Thing module (list/create/detail with SVG geometry preview/edit/
  link/delete), "my tasks", the org unit tree (edited by admins) and the admin page
  (reference data), plus read-only governance/audit and core panels. Embedded via
  `//go:embed` and served at `/`. See [FRONTEND.md](FRONTEND.md).

## Not yet built

search (Meilisearch), workflow; the outbox (GLD-028) exists but has no business
consumer yet. The Actor
domain continues too (the full production role vocabulary mapped onto
`relationship_type` with Case/Thing).
Design new domains as first-class subjects that reuse the core primitives.

## Lists, searches and relationship panels

**Volume (GLD-053):** a search or list over a growing table uses `sqlkit.CappedPageSQL` (matches
in index order up to 10 001, the page taken from them, `TotalCapped` reported) with the governance
joined by `core.MetadataLateralSQL` (a plain join let the planner hash-join every subject), and an
index on its sort key; detail pages page their relationships (`usePagedRelationships`) instead of
`includeRelationships`. Measure on the imported data before calling a list fast. A list is
sortable (GLD-055): a paged one takes `order_by` (a `sqlkit.SortField` whitelist built with
`sqlkit.SortedQueries`, NOT NULL keys indexed; mark nullable keys `Nullable`), a short one sorts in
the browser (`utils/listSort.ts`); its headers are `SortableHeader`. A sort key read from another
table is a scalar subquery, not a join (GLD-056: joined, the planner sorted all of `subject_ref`
to find the first labels of one subject's relationships).

**Relationship groups (GLD-063):** a detail page reads its links through
`CoreService.SummarizeRelationships` (groups per type and direction, counted as the viewer may read
them, open cases, split by case or document type) and opens a group with `ListRelationships`
(`relationship_type_code`, direction, `include_details`, `other_*` filters: case state, case /
document / thing type, years, `other_query` text); the SPA titles a group
with `utils/roleHeadings.ts` from the type's role (`role_label`, `role_label_plural`, `role_end`,
`role_preposition`, migration `0031`) and renders it with `SubjectRolesPanel` / `RoleGroup`. A new
relationship type names its role (the legacy import sets it from the legacy role name). Used by the
actor, case (GLD-068), thing (GLD-069) and document (GLD-075) pages, which share `styles/detail-page.css`; a page passes its
`subject-kind` so section titles read from it (`relGroups.by.<kind>` in the locales). The thing page's
map (`components/thing/ThingMap.vue`) loads the tiles of the deployment's map source (GLD-080,
`GOELAND_MAP_SOURCE`, announced by `GET /config`): the City of Lausanne's WMTS (`utils/lausanneMap.ts`,
default) or swisstopo's (`utils/swisstopoMap.ts`), behind `utils/mapSources.ts`. The CSP allows the
configured source's origin only (`mapTileOrigins` in `internal/app/headers.go`): a new source changes both.

**Global search (GLD-064):** `CoreService.SearchSubjects` (`GET /api/subjects:search`) searches
`subject_ref` itself (label + business reference, kept current by `core.UpdateSubjectLabelTx`), so a
new kind is searchable without code; `idx_subject_ref_search` (migration `0032`) indexes it per kind
and `core.subjectSearchVectorSQL` must stay identical to its expression. Every text search matches the
start of each word through `sqlkit.PrefixTSQuery` / `sqlkit.TextMatchSQL` (`@text_query`): use them in a
new search instead of `plainto_tsquery`. The SPA field is `components/GlobalSearch.vue`; the results
page shows one tab per kind holding that kind's list.

**List filters (GLD-074):** the case, document, actor and thing lists are components
(`components/<kind>/<Kind>SearchList.vue`) shared by the module page and the `/search` tabs. They run
on `usePagedSearch`, which keeps the filters in the URL (`utils/routeFilters.ts`, text as `q`, each
search a history entry), and lay out their filters in `SearchFilterCard` (secondary ones behind
« Plus de filtres »). Every list filters on the creation day and creator (`core.RecordFilter`,
`RecordFilterFields.vue`; `created_by` is indexed, migration `0033`), cases also on their opening day
and documents on their official date (`sqlkit.DateRange`, days in Europe/Zurich). A new list reuses them.
With `my_activity` (GLD-088, « Mon tableau de bord » at `/home`) a list keeps what the caller changed
(audit) or consulted (access log): `RecordFilter.ActivityOf` is set by the adapter from the caller
(`MyActivityRequest`, default order `my_activity desc`, `core.MyActivitySortField`), and the response
carries each row's dates (`Authorizer.MyActivity`); the SPA list takes the `my-activity` prop.

## Legacy data import

**Legacy data import (GLD-051, GLD-052):** `cmd/goeland-import` (`internal/legacyimport`) loads a
brand-new local database from the read-only legacy replica in one transaction (dry run = full run
rolled back), set-based with COPY, deterministic UUIDv5 ids, a `subject_provenance` row per
subject and one `import_batch` marker instead of per-row audit; it bypasses the domain services on
purpose, so it must keep their invariants by construction (one open edge per type, live units and
groups, CHECK rules, `actor.NormalizeContactValue` for contacts). Real data never leaves the
machine: print counts only, never values, and keep screenshots of imported data out of the
conversation. Rules and runbook: [`IMPORT_MAPPING.md`](IMPORT_MAPPING.md); rebuild with `scripts/import_rebuild.sh`.
