# Goéland POC — Implementation Status

Living tracker of what is built vs. what the spec asks for. Update it at the end
of each slice (a few lines), and keep it honest.

- **Active spec (immutable):** [`goeland_poc_domain_model_agent_v2.md`](goeland_poc_domain_model_agent_v2.md) — spec v2, adopted 2026-09-23; cite it as "v2 §N". Do not rewrite it to match reality; record reconciliations in §3g.
- **Historical spec (immutable):** [`goeland_poc_domain_model_agent.md`](goeland_poc_domain_model_agent.md) — v1; §1–§2 below and older "spec §N" citations still refer to it.
- **This document (living):** maps the spec to the current state + records intentional deviations. Task order lives in [`docs/ROADMAP.md`](../docs/ROADMAP.md).
- **Snapshot:** as of **2026-12-17**, app version **0.37.0** (documentation contract enforced by `make release-check`; task order in [`docs/ROADMAP.md`](../docs/ROADMAP.md)). Build/vet/lint/tests green; migrations `0001–0052` applied; verified end-to-end against PostgreSQL. **Core + Document + Actor + Case + Thing + Timeline + ORG_UNIT + Task + Circulation** components live (plus internal users and reference data administration), each exercisable from the **embedded Vue 3 + Vuetify 4 web UI**; metadata-first file upload; repository SQL uses pgx **named parameters**. The Actor component was modelled from the real production `Acteur` schema (profiled read-only) — persons/organizations, typed contacts, 33 seeded org categories, roles kept as relationships.

Legend: ✅ done · 🟡 partial · ⬜ not started

---

## 0. V2 alignment (v2 §48 Phase 0, Definition of Done v2 §57)

| v2 DoD item | State | Notes |
|-------------|-------|-------|
| V2 is the active spec | ✅ | adopted 2026-09-23; v1 kept as history |
| IMPLEMENTATION_STATUS reflects V2 | 🟡 | this table + §3g; §1–§2 still map v1 sections |
| `business_ref` exists | ✅ | GLD-022: migration `0007`, `CoreService.AssignBusinessRef` / `LookupSubjects`, allocation at creation, SPA identity card (ships with the next release) |
| `content_blob` exists, SHA-256 UNIQUE on it | ✅ | GLD-023, migration `0008` |
| `document_version` exists, current Document migrated without loss | ✅ | GLD-023: `0008` backfill (verified on representative rows, reversible), `0009` drops the superseded columns |
| existing filestore still works | ✅ | `internal://` refs behind the `blobstore.Store` interface (GLD-024), with a conformance suite |
| APIs compatible or cleanly versioned | ✅ | `goeland.v1` evolved in place (§3g): `AddDocumentVersion`, `ListDocumentVersions`, `Document.current_version`; removed fields reserved |
| Document UI works | ✅ | migrated: versions panel, reuse notice, integrity on the current version |
| Actor / Document tests green | ✅ | unit + `internal/integration` |
| global deduplication tested | ✅ | `internal/integration/document_versions_test.go` (incl. concurrent uploads) |
| same Document linkable to several cases | ✅ | automatic reuse links the same document to each case; `GetDocument` lists the cases holding it with its own edges (GLD-006) |
| no regression audit / auth / security / CI | ✅ | enforced by `make release-check` |

---

## 1. Building blocks (schema + service)

| Spec area | Schema | Service / API | State | Notes |
|-----------|--------|---------------|-------|-------|
| §5.2–5.3 `subject_kind`, `subject_ref` | ✅ `0001` | ✅ `CoreService.CreateSubjectRef/GetSubjectRef` | ✅ | canonical identity, composite `(id,kind)` FK used to pin document kind |
| §5.4 `record_metadata` (governance) | ✅ `0001` | ✅ via Core (create/lock/soft-delete helpers) | ✅ | ownership/confidentiality/locking/versioning; non-destructive |
| §5.5 `audit_event` (append-only) | ✅ `0001` (+ `0021`) | ✅ `CoreService.ListAuditEvents` + written on every mutation | ✅ | every mutation writes an event in the same tx; the database refuses UPDATE, DELETE and TRUNCATE (`0021`, also on `reference_change`) |
| §7 `relationship_type` + `subject_relationship` | ✅ `0002` (+ `0011`, `0029`, `0031`) | ✅ `CoreService.LinkSubjects/EndRelationship/UnlinkSubjects/ListRelationships/SummarizeRelationships/ListRelationshipTypes` | ✅ | kind-compat validated (service, and a trigger since GLD-060); one open edge per (source, target, type); ended edges kept as history (GLD-034); unlink = soft delete of a mistake; types name the role one end plays, groups counted per type and direction (GLD-063) |
| §6.2 / v2 §15-22 `document_type` + `document` + `document_version` + `content_blob` | ✅ `0003` (+ `0005`, `0008`, `0009`) | ✅ `DocumentService.*` (12 RPCs) | ✅ | modern-GED slice; accent-insensitive FTS; finalize+lock; integrity |
| §14 seed: subject kinds, relationship types (10 + 4 case roles/links in `0010`), document types (7) | ✅ `0004`, `0010` | — | ✅ | |
| §13 delivery surface: REST/JSON + **embedded web UI** | — | ✅ Vanguard REST `/api/*` + Vue 3 / Vuetify 4 SPA at `/` | ✅ | every domain as a full slice in the browser (documents, actors, cases with timeline, tasks and circulations, things with geometry preview, org units, my tasks, reference data administration); core panels read-only |
| §6.2 document binary upload (metadata-first) | — | ✅ out-of-proto `POST /api/documents/upload` + `GET /api/documents/{id}/content` (`internal/blobstore/filestore`) | ✅ | proto stays `storage_ref`-only; local blob store or an S3-compatible bucket (`internal/blobstore/s3store`, Garage, GLD-020) |
| §6.1 / v2 §24 `case_type` + `case_file` | ✅ `0010` | ✅ `CaseService.*` (7 RPCs) | ✅ | GLD-011: status lifecycle OPEN/IN_PROGRESS/SUSPENDED/CLOSED with reasons, closed case frozen, reference allocated in the type namespace, accent-insensitive search (also by exact reference) |
| §8 / v2 §26-27 `case_timeline_entry` + `timeline_document_link` | ✅ `0017` | ✅ `TimelineService.*` (9 RPCs) | ✅ | GLD-012: DRAFT → VALIDATED / LOCKED / WITHDRAWN, immutable once out of draft (DB trigger too), corrections as new entries, documents cited by logical id with the version pinned on validation, case status changes as SYSTEM entries, audited on the CASE subject; SPA "Suivis" panel in the case detail |
| §9 / v2 §29 `case_circulation` + `case_circulation_recipient` | ✅ `0020` | ✅ `CirculationService.*` (5 RPCs) | ✅ | GLD-013: a composition of tasks (one per recipient, user or unit, origin CIRCULATION, managed by the circulation), ordered steps, answers as locked RESPONSE timeline entries, completion with a SYSTEM summary, cancellation of open tasks, no closure with an open circulation; overdue computed; SPA case panel + answer from "Mes tâches" |
| §6.3 / v2 §25 `thing` + `thing_type` (+ `thing_parcel`, `thing_building`) | ✅ `0016` | ✅ `ThingService.*` (8 RPCs) | ✅ | GLD-016: EPSG:2056 geometry (GIST, validity, Swiss extent, type per specialization) as GeoJSON with computed area; EGRID / EGID unique; bbox search; land-rights roles `THING_HAS_ACTOR_*`; SPA list / create / detail with SVG preview |
| v2 §8 `subject_ref.business_ref` + namespace + allocator | ✅ `0007` | ✅ `CoreService.CreateSubjectRef{businessRef}` / `AssignBusinessRef` / `LookupSubjects` | ✅ | unique per namespace; free references without namespace; `YYYY-NNNNNN` per namespace and Europe/Zurich year |
| Reference data administration (case types, relationship types, organization categories, document types) | ✅ `0015` | ✅ `Create*/Update*` per catalogue + `CoreService.ListReferenceChanges` | ✅ | GLD-040: `goeland:admin` only; immutable codes, deactivation instead of deletion; every change in the append-only `reference_change` log; SPA administration page |
| v2 §5.7 / §28 internal USER (`app_user`) | ✅ `0012` | ✅ `CoreService.GetCurrentUser/BatchGetUsers` | ✅ | GLD-025: recorded from verified tokens by a verifier decorator (USER subject, audited profile changes); names shown in governance and audit; admin flag and scopes visible in the SPA; ORG_UNIT split to GLD-041 |
| v2 §32 application roles (`app_role`, `app_user_role`) | ✅ `0022` | ✅ `CoreService.ListAppRoles/ListRoleHolders/ListUserRoles/GrantUserRole/RevokeUserRole` | ✅ | GLD-047: `goeland:admin` from the ADMIN role, never the token; bootstrap by `GOELAND_BOOTSTRAP_ADMINS`; reasons, audit on the USER subject, history kept, last administrator protected; SPA Administration → Rôles |
| §6.4 `actor` + `actor_contact` + `organization_category` + v2 addresses | ✅ `0006` (+ `0013`, `0014`, `0029`) | ✅ `ActorService.*` (6 RPCs) | ✅ | PERSON / ORGANIZATION; typed complements (IDE/TVA/ABACUS/RC, phones, e-mail...) validated and normalized per type (GLD-038); 33 seeded categories; roles kept as relationships; persons carry a minimal identity (salutation, last and first name; `0013`, GLD-039) plus the register link; typed M:N addresses with one principal; replacing contacts or addresses ends the rows that left the list and keeps identical ones (GLD-007); details of the other kind are an invalid argument (GLD-004); branches and contact persons as linked actors (GLD-014) |
| v2 §5.7 / §31 ORG_UNIT (`org_unit_type` + `org_unit`) | ✅ `0018` | ✅ `OrgUnitService.*` (9 RPCs) | ✅ | GLD-041: one tree without cycles (service + trigger, serialized mutations), labels unique among live siblings, non-unique abbreviation, immutable `external_ref`, dissolution instead of deletion; typed `record_metadata.owner_org_id`; `CASE_HAS_ORG_UNIT_LEADER` / `_MANAGER` / `_PARTICIPANT`; optional import of the real tree (`cmd/goeland-import-orgunits`); SPA tree + detail |
| §4.1 / v2 §28 `case_task` (+ `task_type`, `case_task_assignment`) | ✅ `0019` | ✅ `TaskService.*` (13 RPCs) + `CoreService.SearchUsers` | ✅ | GLD-026: OPEN → IN_PROGRESS → DONE / CANCELLED, reopen with a reason, one assignee (user or unit) with history, `origin` for circulation / workflow / AI, "my tasks" (mine and my units' via `USER_MEMBER_OF_ORG_UNIT`), SYSTEM timeline entries on completion and cancellation, a case cannot close with open tasks; SPA case panel + "Mes tâches" + unit members |
| v2 §34 `access_audit_event` (access log, append-only; every read since GLD-089) | ✅ `0028`, `0041` | ✅ `CoreService.ListAccessAuditEvents` + written by `Authorizer.AuditedRead` and the governed download | ✅ | GLD-033: reads (`Get*`, a confidential case's timeline) and downloads of confidential subjects, granted or denied, written before the answer (fail closed); read whole by administrators and per subject by anyone with READ on it (GLD-089), labels only when readable |
| v2 §51 ExportCase (JSON + blobs in a ZIP) | ✅ `0030` | ✅ `CaseExportService.*` (3 RPCs) + `GET /api/case-exports/{id}/content` | ✅ | GLD-029: background job (`case_export`, worker on every replica, `SKIP LOCKED`); MANAGE to request, contents filtered to what the requester may read with withheld counts, every version's bytes once per digest, EXPORT recorded for every request and each confidential document; requester-only download until expiry (24 h) |
| v2 §35-36 retention (`retention_policy`, `subject_retention`, `retention_hold`) | ✅ `0035` | ✅ `RetentionService.*` (8 RPCs) + `CaseType.default_retention_policy_code` | ✅ | GLD-076 (formerly GLD-032 steps A and B1; reference `docs/RETENTION.md`): a policy per case type, the retention snapshotted at closing (Europe/Zurich days) and ended at reopening, legal holds, due list for the RECORDS_MANAGER role (`goeland:records`), application to already closed cases in audited batches; `retention_until` / `sort_final` kept as V1 fields, no longer written. Step B1 (`0036`, 7 more RPCs): bordereaux, approval per case by MANAGE on the owning unit (or the case), never by the preparer; ARCHIVE execution = complete TRANSFER export (`rights.SystemViewer`), EXPORT recorded, case locked, retention ARCHIVED, SHA-256 proof. GLD-077 (`0037`): elimination (notice kept, texts and audit states erased through the `goeland.disposal` guard exception, documents only the case held eliminated, unreferenced files destroyed), off unless `GOELAND_DISPOSAL_ENABLED=true` (otherwise only `SimulateElimination`, a rolled-back run reporting counts), and rebuilding a failed transfer package |
| §10 `access_grant` + confidentiality enforcement | ✅ `0023` | ✅ `AccessService.*` (11 RPCs) | ✅ | GLD-048: grants to users, groups and units, most specific wins, confidentiality without bypass, enforced on mutations and single reads of every kind and on case-owned entities; GLD-049: searches and lists filtered in SQL (`rights.ReadableSQL`, exact pagination), downloads through the document (`GET /api/documents/{id}/content`), timeline visibility by level, document reuse only among readable documents; GLD-050: a case type's minimum confidentiality and default grants (CREATOR_UNITS) copied once at creation |
| §14.5/§14.6 seed: test users, org units, case types, thing types | 🟡 `0010`, `0016`, `0018` | — | 🟡 | case types `OPC_DEMANDE_PC` (OPC), `GENERIC_REQUEST` (GEN); thing types PARCEL, BUILDING, STREET, TREE, INFRASTRUCTURE, ADVERTISEMENT, SPORT_ZONE; org unit types (7); users are recorded from tokens; org units come from the optional import, not from seed data |

---

## 2. Minimal end-to-end scenario (spec §3.1)

The v2 §50 scenario is now played end to end over HTTP by `internal/app/scenario_test.go`
(steps 1–25 and 28–31; 26–27, an AI proposal accepted by a person, need an agent and are played by `TestDemoSeed` through the MCP endpoint since GLD-030). The v1 16-step demo is complete too; in addition **Actor, Case and Thing are now done** (persons/organizations creatable and
linkable as relationship targets). Document- and actor-side steps are done and verified
via ConnectRPC **and exercisable from the embedded web UI** (create → detail → verify/
lifecycle → edit blocked when locked → audit):

- ✅ (7) add a document of type PLAN — `CreateDocument`
- ✅ (8) link the document to a case — `link_to_case_id` on create / `LinkDocument` (works once a CASE subject exists)
- ✅ (9) link document to a thing (`DOCUMENT_REPRESENTS_THING`) — via `LinkDocument` (relationship type seeded; needs a THING subject)
- ✅ (16) consult the audit — `GetDocument{includeAudit}` / `GetActor{includeAudit}` / `CoreService.ListAuditEvents`
- ✅ (1) create an `OPC_DEMANDE_PC` case — `CreateCase` (reference `YYYY-NNNNNN` allocated in namespace `OPC`)
- ✅ (4–5) create an actor and link it as requester/mandatee — `CreateActor` + `LinkSubjects(CASE_HAS_ACTOR_*)`
- ✅ (2–3) create a parcel and a building as THING — `CreateThing` (with LV95 geometry, EGRID / EGID)
- ✅ (6) link the case to the parcel — `LinkSubjects(CASE_CONCERNS_THING)`; (9) `DOCUMENT_REPRESENTS_THING` now has THING targets
- ✅ (10–12) add a follow-up, cite a document, validate it → immutable — `CreateTimelineEntry{documentIds}` + `ValidateTimelineEntry` (v2 §50 steps 19–21)
- ✅ (13–14) create tasks and reassign one with history — `CreateTask` + `AssignTask` (v2 §50 steps 22–23)
- ✅ (15–16) send a circulation to two units / users and record the answers in the timeline — `CreateCirculation` + `RespondToCirculation` (v2 §50 steps 24–25)

---

## 3. Decided enhancements 🚀 (do not regress)

> **Guiding principle.** The spec is a *starting point, not a ceiling.* Where we
> deliberately went further than the original requirements, the spec's silence is
> **not** a reason to regress: do not remove capability or degrade UX just because
> an item is "not in the spec". The bar is **the best user experience, never at the
> expense of security, readability, or maintainability.** If a spec item and that
> bar ever conflict, reconcile it explicitly (note it here) rather than silently
> dropping to the lesser option.

These are deliberate betterments beyond the spec — keep them:

- 🚀 **Proto-first ConnectRPC + Vanguard + protovalidate**, instead of REST-first
  (spec §13 offered REST now, "connect-rpc later"). Gains: a typed contract,
  generated clients, edge validation, and Connect/gRPC/gRPC-Web from one handler.
  RPC paths are `/goeland.v1.<Service>/<Method>`; REST can still be added later via
  `google.api.http` annotations without breaking anything.
- 🚀 **Bundleable module architecture** (`internal/<domain>/module`, one shared
  transcoder / pool / auth verifier). Each domain runs standalone or composes into
  a single server — a real capability the spec's flat layout didn't offer.
- 🚀 **Richer, modern-GED Document** than spec §6.2: `external_system/id/url` (no
  duplication / interop), `sha256` + `sha256_verified_at` (probative integrity),
  `is_record`, `status`, `language`, `page_count`, versioning (since v2: real
  `document_version` rows replace `previous_version_id`),
  governance locking. These serve real GED UX and must not be trimmed back.
- 🚀 **Accent-insensitive full-text search** (migration `0005`, `immutable_unaccent`):
  "chateau" finds "château". Pulled forward from the "future search" idea (spec §19.3)
  because it materially improves search UX at negligible cost.
- 🚀 **Global search, start-of-word matching (GLD-064)**: one app bar field over cases, actors,
  documents and things, grouped with counts, readable only, "/" to focus; every search matches the
  start of each word ("ave rhod" finds "avenue de Rhodanie"). Built on `subject_ref` (one index,
  migration `0032`) rather than a copied search table: no sync code, new kinds included; labels and
  references only, descriptions stay in the domain lists (Meilisearch later, fed by the outbox).
- 🚀 **Outbox for every audit event, with an administration view (GLD-028)**: written by the one
  audit helper, so no mutation can forget it; delivered by a worker per replica woken by
  `pg_notify`; an administrator sees what waits or failed and replays it. Kafka / NATS stay a
  later consumer, not a prerequisite.
- 🚀 **Notifications to dispatchers, not to whole units (GLD-102)**: the first
  business consumer of the outbox. A task given to a unit reaches its dispatchers (« aiguilleurs »,
  a typed relationship set by an administrator), or the members of a unit of at most 3 people
  without one, never a whole service; the mail carries the case's reference, title and stable link
  (an id only for a case without reference, which a demo reset changes), filtered by READ; in demo mode only to a local catcher.
  A bell for employees and citizens, mail preferences per category, the failed e-mails for
  administrators.
- 🚀 **Mail sender apart (GLD-112)**: `goeland-server notify` (a binary of its own until GLD-114), run apart, can be the only
  process that holds the SMTP credentials and reaches the relay (`GOELAND_NOTIFY_SENDER=worker`,
  the servers then refuse any `GOELAND_SMTP_*`); one pass for cron or a timer, or `-watch` for
  Kubernetes, the queue watched in the server's metrics: a secret and an egress kept to one
  workload, beyond the spec.
- 🚀 **Subscriptions with digests (GLD-111)**: an employee follows, for itself only, a case or every
  case of a type, for the events it chooses; the bell is immediate and the mails come as one
  digest per period (1 h to a week), so following many cases never floods a mailbox, while the
  notifications by role stay immediate. Beyond the spec.
- 🚀 **Letter templates made by business users (GLD-119, API 2026-12-23)**: an existing Word letter
  becomes a template without a developer and stays editable in Word; the letters are drafts filled
  with the case's typed data, the PDF optional. Beyond the spec, asked by the user. The screens
  (GLD-120) prepare a template and produce a letter, and the demo holds an invented one; the trial by
  a business user is GLD-121. The dates of a letter are written in French whatever its language.
- 🚀 **List filters by period and creator (GLD-074)**: the results page shows each kind's full list
  with its filters in tabs; every list filters on creation day and creator, cases on opening day,
  documents on official date, and the filters live in the URL (shareable, back button). Asked by the
  user to narrow the global search results without leaving it.
- 🚀 **Non-destructive + fully audited by construction**: every mutation writes an
  audit event in the same transaction, soft-delete everywhere. Spec asks for this
  (§17); we treat it as a hard invariant, not an aspiration.
- 🚀 **Embedded Vue 3 + Vuetify 4 web UI** (`cmd/goeland-server/goeland-front`,
  `//go:embed`, served at `/`): the Document module is usable end-to-end in the
  browser (list/create+upload/detail/edit/finalize/verify/link/delete + read-only
  governance & audit), bilingual fr-CH/en, dynamic `dev`/`jwt` auth via `GET /config`.
  The spec (§13) offered "REST now, UI later"; a real embedded SPA over the typed
  REST surface is a betterment — keep it.
- 🚀 **Metadata-first file upload** kept **out of the proto contract**: binary bytes flow
  through `POST /api/documents/upload` → deduplicated `content_blob` → `contentBlobId` →
  `CreateDocument` / `AddDocumentVersion` (server computes sha256/size/mime;
  `internal/blobstore/filestore` behind `blobstore.Store`, path-traversal guarded). Preserves proto validation /
  governance / audit while still supporting real file upload; the S3 backend
  (`GOELAND_BLOB_STORE=s3`, GLD-020, tested on Garage) replaced the local store without touching
  the contract, and a `blobstore.Chain` keeps the earlier local bytes readable.

- 🚀 **Timeline beyond v2 §26-27 (GLD-012)**: a business date `occurred_at` distinct from
  the recording time (the timeline is ordered on it — a call from yesterday is recorded
  today); explicit corrections (`corrects_entry_id`, shown both ways); withdrawal of a draft
  with a reason instead of deletion; the cited document version pinned on validation (the
  "future need" of §27, cheap and probative); case status changes recorded as SYSTEM entries
  with structured metadata so the SPA renders them in the user's language; `draft_count` so
  the SPA explains why a case cannot be closed yet.

- 🚀 **Enforced documentation contract** (2026-09-23, beyond the spec): the
  [`docs/DOCUMENTATION.md`](../docs/DOCUMENTATION.md) contract ported from `go-pdf-forge`
  — GoDoc + Protobuf `COMMENTS` coverage, an exact file-by-file atlas, executable claims
  and one gate (`make release-check`) shared by local runs and CI. Rationale: agents work
  without memory, and the hand-synced layers (proto ↔ SQL ↔ model ↔ `types.ts`) are the
  known drift risk. Adoption runs in five slices (status table in the contract).

- 🚀 **Synthetic public demo and demo mode** (2026-11-26, GLD-079, GLD-085, beyond the spec):
  `goeland-server demo-seed` generates a fictional municipality through the API as its demo users
  (docs/DEMO_SCRIPT.md), and `GOELAND_AUTH_MODE=demo` lets a visitor pick a demo user, guarded by
  the `demo_dataset` marker so it can never serve real data. Rationale: show the POC, and later
  an MCP server, without any real data reaching an audience or an online model. Profile `demo`
  (2026-11-27, GLD-094) adds a reproducible background of about 400 cases, so lists and counts
  look like a municipality's.

### 3b. Neutral architectural choices (vs the spec's suggestions)

Not betterments, just a different-but-equivalent option chosen for consistency:

- **Go layout** `internal/<domain>` (moved from `pkg/` on 2026-12-16, GLD-113: nothing imports the
  packages from outside the monolith) with layers enforced by `TestImportLayers`, rather than
  `internal/domain|app|infra` CQRS (spec §11). The domain-free toolkits sit in the foundation,
  `internal/platform` (GLD-114..117: sentinel errors, SQL and RPC kits, outbox delivery, agent
  context), so `core` keeps the subject kernel; the evaluation of rights is `internal/rights`, a rank
  below core, and a domain's rule that lower domains apply sits at a guard rank
  (`internal/casefile/guard`, `internal/aiaction`), GLD-117.
- **One migrations dir** owned by the core module (`0001–…`) rather than a per-domain
  `/migrations` split — document tables FK into core, so core owns the bootstrap; splittable later.
- **`record_metadata` actor/owner columns are `TEXT`, not `uuid`** (spec §5.4) — auth
  identities arrive as strings (`"system"`, app user id).
- **`confidentiality_level` range 0–5** (spec text says 0–3 in one place) — matches proto validation, leaves headroom.

### 3c. Known gaps (LESS than the spec — backlog, not enhancements)

- **Authorization follow-ups** — per-subject grants, confidentiality and filtered lists are
  enforced (GLD-048, GLD-049), case types carry default access (GLD-050) and reads of
  confidential subjects are audited (GLD-033; its legal retention period is still to set). Since
  GLD-070 the labels of the documents cited by a timeline entry and of an org unit's ancestors are
  blanked for a caller who may not read them, and unreadable children are left out.

### 3d. Review quick-wins applied (2026-07-07, from `reports/report_20260707_codex.md`)

Hardened after the technical review (all verified end-to-end):

- 🔒 **Trustworthy attribution** — the operator is always the authenticated principal
  (`rights.OperatorID`); the forgeable request `actor_user_id` field was removed. Operator ≠
  domain ACTOR (see AGENTS.md).
- 🔒 **Honest integrity** — `VerifyDocumentIntegrity` is now non-mutating and non-probative
  (stored-hash comparison; blank expected ≠ verified; reads no bytes). The probative check is
  `VerifyDocumentContent` (GLD-021, 2026-11-25): it rereads the bytes and audits the result.
- 🔒 **Lifecycle invariants** — update/finalize/delete/link reject locked/soft-deleted
  records atomically (`EnsureMutableTx`, `SELECT … FOR UPDATE`).
- 🔎 **Audit correlation** — `X-Request-ID` is propagated into every `audit_event.request_id`;
  access logs capture status + bytes.
- 🔗 **Consistency** — title updates sync `subject_ref.display_label`; `previous_version_id`
  now also creates the `DOCUMENT_PREVIOUS_VERSION` edge; inactive document/relationship types
  are rejected. (Also fixed a latent ambiguous-`id` bug in the relationships JOIN query.)
- 🌐 **REST surface** — `CoreService` and `DocumentService` RPCs carry `google.api.http`
  annotations (spec §13.3/§13.6), so Vanguard serves them as REST/JSON (`/api/documents/...`,
  `/api/subjects/...`, `/api/relationships/...`) alongside Connect/gRPC, and the generated
  OpenAPI documents real paths.
- 🧱 **Ops** — Dockerfile ships CA roots + version ldflags + pinned builder; the ConfigMap
  helper no longer emits secrets.
- ✅ **Tests** — added unit tests for operator identity, error mapping, request-id context,
  document validation, lock propagation, and hash comparison.

Still open from the review (bigger than quick-wins): a real authorization/confidentiality
policy, streamed probative hashing, metrics/tracing (authorization since GLD-047..050; Prometheus
metrics and OpenTelemetry traces since GLD-010, 2026-10-28).

### 3e. Review quick-wins applied (2026-07-09, from `reports/report_20260709_gpt-5.md`)

- 🧪 **DB integration tests** — new `internal/integration` package (see §4), env-gated on
  `GOELAND_TEST_DATABASE_URL`; migrations idempotency/seed + full document lifecycle.
- 🏗️ **CI** — three GitHub Actions workflows added (`cve-trivy-scan`, `docker-publish`,
  `release`), with Go version sourced from `go.mod` and third-party actions SHA-pinned.
- 📦 **Self-contained Docker build** — the image now builds the embedded frontend in a
  dedicated `bun` stage before the Go build, so it is reproducible from a clean checkout
  (previously `//go:embed dist/*` required a pre-built, git-ignored `dist/`).
- 🧹 **Deterministic package discovery** — `make test`/`make lint` exclude Go packages under
  the frontend `node_modules` tree, so `bun install` no longer pollutes `go list ./...`.
- 🔐 **Admin scope naming** — the wildcard admin scope is now `goeland:admin` (was the stale
  cross-project `notes:admin`).
- ⏱️ **Token remint** — the SPA now re-mints JWTs at ~80% of lifetime and never schedules a
  remint past expiry (previously a 30s floor could fire after short-lived tokens expired).
- 📄 **Production-readiness doc** — [docs/PRODUCTION_READINESS.md](../docs/PRODUCTION_READINESS.md).

Still open (kept for later): Prometheus/OpenTelemetry instrumentation (#6).

### 3f. Actor slice (2026-07-10) — modelled from real production data

The Actor component (spec §6.4) was designed against the **real production Goéland
`Acteur` schema**, profiled read-only on a local replica (aggregates only — no PII pulled):

- 🧭 **Reality-checked model** — `Acteur.IsPhysique` → `actor_kind` PERSON/ORGANIZATION;
  `ActMoral` → organization fields + a 33-term `organization_category` seeded from the real
  `DicoActMoralCategory`; `ActeurComplement` → typed `actor_contact` (contact channels +
  business identifiers IDE/TVA/ABACUS/registre du commerce, kept first-class/queryable).
- 🔗 **Roles are relationships, not attributes** — production's 1.5M-row polymorphic
  `ActeurRole` table is the legacy form of our typed `subject_relationship`. The actor entity
  carries **zero** role columns; actors attach to cases/documents/things via `relationship_type`
  edges, so the real 46-role vocabulary maps in with the Case/Thing slices (nothing blocks it).
- 🔒 **Minimal personal data** — the PERSON specialization stores only the minimal identity
  (salutation, last and first name, GLD-039, which superseded the initial register-link-only
  rule; see §3g) plus `is_ch_register` + an opaque `ch_register_ref`; no civil-registry data.
- 🖥️ **Full vertical slice** — proto-first `ActorService` (6 RPCs) + `0006_actor.sql` +
  atomic create (subject_ref + record_metadata + contacts + audit) + embedded Vue/Vuetify panel
  (bilingual) + `internal/integration` lifecycle/specialization tests, all green against real PostGIS.
- ⬜ Deferred to later actor slices: addresses (`lien_acteur_adresse`), the CH-register person
  detail beyond the link flag, and seeding the full production role vocabulary.

### 3g. V2 reconciliation decisions (2026-09-23)

Decisions taken when adopting v2; they complete or adjust the spec without rewriting it.

- **Citizen view (v2 §31, GLD-086 step 1, 2026-12-04)** — the requester reads its cases through a
  separate `PortalService` (`/api/portal/*`), never an employee RPC with a filter: a token carrying
  `goeland:portal` keeps that scope alone and is never recorded as an `app_user`; a
  `portal_account` (migration `0045`) maps it to the person ACTOR holding the open
  `CASE_HAS_ACTOR_REQUESTER` edge. Nothing is visible by default: an employee with CONTRIBUTE
  shares a validated or locked entry of participant visibility, or one document version, in the
  append-only `requester_share` (audited `SHARED_WITH_REQUESTER`). Status steps are shown without
  their reason. The citizen's answer to a REQUEST entry is a RESPONSE entry born LOCKED (not merely
  validated: nobody may edit what a citizen sent) with `metadata.origin = REQUESTER`; its
  attachments are INCOMING_LETTER documents deposited on the server's authority
  (`document.DepositTx`, no creator grant) and shared back. Reads and downloads are logged with the
  source REQUESTER; the upload answer reveals no digest, storage reference or reuse.
- **Filing from the portal (v2 §31, GLD-101 steps 1-3, 2026-12-08)** — a case type is offered to
  citizens when an administrator opens it (`portal_open`, migration `0046`) and names a live
  responsible unit; the seeded `GENERIC_REQUEST` is the catch-all, listed last. A filing creates an
  OPEN case (no « received » state) owned by that unit with no grant for the citizen (no
  `app_user`), the requester edge, the attachments, a locked COMMENT entry of origin REQUESTER, a
  SYSTEM acknowledgement (reference and date) shared with the citizen and a PORTAL_TRIAGE task
  (origin PORTAL, handled by people like a manual task) assigned to the unit. A citizen files at
  most `GOELAND_PORTAL_MAX_FILINGS_PER_DAY` (default 5) requests per Zurich day, counted under a
  lock of its account. It withdraws a request it filed while the triage task is still OPEN: the
  task is cancelled and the case closed with its reason, which stays internal (the citizen sees
  the CLOSED step). The case description is the start of the text (500 characters). The portal
  offers « Nouvelle demande » and « Retirer ma demande » and renders the acknowledgement in the
  citizen's language from `PortalEntry.acknowledgement`.

- **AI proposals (v2 §40, GLD-030, 2026-12-03)** — the reserved AI_PROPOSAL timeline entry type is
  retired: a proposal is an `ai_action` row (migration `0044`) of kind TASK, RELATIONSHIP,
  CIRCULATION_ANSWER or TIMELINE_ENTRY (the trace of an agent's draft, decided by validating or
  withdrawing the draft). The spec's `validated_by` / `rejected_by` are one `decided_by` with the
  status (PROPOSED → ACCEPTED | REJECTED | EXPIRED); `model` is what the agent declares
  (`declared_model`, unverified) next to the client it connected with; the spec's prompt template
  and raw inputs are not stored: the rationale is the agent's own text, and inputs are the case
  data it read through the API, already in the access log. Only an agent proposes
  (`agentctx.WithOrigin`); the elimination of a case blanks its proposals' texts.

- **Automatic document reuse on identical content (v2 §5.4, §20)** — kept as specified: an
  upload whose SHA-256 matches an existing `content_blob` reuses the blob *and* the existing
  document, and the new context is expressed by relationships. ⚠️ Accepted risk: until real
  authorization exists (GLD-017), this can link or reveal a document of a confidential case
  from another case, and an upload response can act as an existence oracle. GLD-017 must
  revisit reuse against confidentiality and read rights. **Revisited in GLD-049:** reuse only
  picks a document the caller may read (otherwise a new document is created on the same blob),
  so it neither reveals nor attaches an unreadable document; the upload's `reused` flag on the
  blob remains the accepted existence oracle. **GLD-104:** attaching a blob needs to have uploaded
  those bytes or to read a live document holding them, and the upload answer no longer gives the
  storage reference.
- **API stays in `goeland.v1` (v2 §21)** — no `goeland.v2` package: nothing runs in
  production, so the Document/Version/Blob split evolves `goeland.v1` directly and obsolete
  `Document` fields may be removed once the SPA is migrated, without a deprecation period.
- **Order: Document alignment before Case (v2 §48)** — business_ref + content_blob +
  document_version first, while no Case/Timeline code depends on the old document model.
- **Current version is explicit** — `document.current_version_id` (set in the same
  transaction as a new version) rather than `max(version_no)`; `is_final` / `is_record` move to
  `document_version`, `record_metadata.is_locked` stays subject-level.
- **Lifecycle mapping (v2 §35)** — CLOSED in `case_file.status`, LOGICALLY_DELETED in
  `record_metadata.deleted_at`, ARCHIVED / DISPOSED in the future retention tables. DISPOSED
  needs a governed destruction path with proof, distinct from domain services. Since GLD-032
  step A (2026-10-28) the retention tables exist (`subject_retention`, `retention_hold`); the case
  is the unit and its documents follow it. Reconciled with v2 §36: `retention_until` /
  `sort_final` stay in `record_metadata` as V1 preparation fields, read-only and no longer
  written; the retention is a snapshot of the policy taken at closing (a policy edit applies to
  cases closed afterwards), and the records manager is an application role (RECORDS_MANAGER →
  `goeland:records`) like the administrator.
- **Outbox only from v2 Phase 7** — the v2 §54 criterion "mutation + audit + outbox" applies
  once the outbox exists; until then "mutation + audit". Since GLD-028 (2026-10-27) it applies:
  every audit event writes its outbox event. Reconciled with v2 §38: the event types are the audit
  types (`CASE_CREATED`, `RELATIONSHIP_ENDED`, `DOCUMENT_VERSION_ADDED`...) rather than new names
  (`CaseCreated`...), which already cover the §38 list and more; the payload is a reference only
  (consumers read the current state, nothing confidential copied); the table adds delivery columns
  (attempts, next attempt, lease, published / failed, last error, failed consumers).
- **Minimal USER / ORG_UNIT reference before Task (v2 §28, §50)** — task assignees need real
  targets; full security stays in Phase 6. USER shipped first (GLD-025, 2026-09-24): the auth
  service owns accounts, `app_user` only mirrors what verified tokens say, and the audit log
  records name and admin changes but not e-mail addresses. ORG_UNIT follows as GLD-041.
- **business_ref allocation** — a transactional per-namespace (and per-year when relevant)
  counter plus a partial unique index on `(namespace, business_ref)`.
- **Thing geometry** — explicit SRID (EPSG:2056, Swiss LV95), geometry type and GIST index.
- **End vs undo a relationship** — "ended" sets `valid_to`; "unlinked" (soft delete) means the
  edge was a mistake. Two operations, two audit events. Implemented by GLD-034:
  `EndRelationship` (`RELATIONSHIP_ENDED`, default end = server time, a future end is a
  scheduled end, never before `valid_from`); uniqueness applies to open edges only (`0011`),
  so an ended role can be given again, and ended edges stay listed as history.
- **Document split details (GLD-023)** — a version may have no content (metadata-only
  document or external reference) and a blob may be digest-only (empty storage ref: bytes
  held elsewhere) so the backfill is lossless; declaring a record makes the version final;
  `external_*` stay document-level (decided enhancement §3); content identity is the
  server-registered `content_blob_id`, never a client-supplied digest (otherwise reuse would
  let a client attach any document by quoting its hash); the upload endpoint now requires
  `goeland:write` (download `goeland:read`); unregistered duplicate bytes are removed at once,
  orphan blobs of abandoned uploads are left for a later GC.
- **Case lifecycle (GLD-011, v2 §24, §35)** — `case_file.status` is OPEN / IN_PROGRESS /
  SUSPENDED / CLOSED with an explicit transition table (no self transitions; a closed case can
  only be reopened); closing and reopening require a reason, recorded in the
  `CASE_STATUS_CHANGED` audit event and, on close, in the closure stamps; a closed case
  rejects edits (FAILED_PRECONDITION) until reopened. Soft deletion stays in
  `record_metadata`. The type's `business_ref_namespace` drives default reference allocation;
  an explicit reference request overrides it.
- **Person minimal identity (2026-09-24, GLD-039)** — supersedes "persons carry no PII":
  a PERSON actor stores salutation, last name and first name, the minimum to identify and
  address a person; no birth date, AVS number or civil-registry data. The real-data import
  stays aggregates-only for profiling (GLD-018/019 decide what enters the POC).
- **Branches (2026-09-24, GLD-014)** — addresses are M:N and typed (head office, branch,
  correspondence, billing) with one principal; a branch acting as a distinct party (its own
  complements and cases) is a separate ORGANIZATION linked by `ACTOR_BRANCH_OF_ACTOR`.
- **Timeline (GLD-012, v2 §26-27, 2026-09-29)** — an entry belongs to its case and is not a
  subject: no `subject_ref`, its audit events go to the CASE subject with the entry id in
  metadata. `timeline_document_link` has its own id and a removal stamp instead of the v2
  composite primary key, so a document removed from a draft stays as history and can be cited
  again. VALIDATED (endorsed) and LOCKED (frozen as is) are both immutable; a correction is a
  new entry (`corrects_entry_id`, same case, at most one live correction). A case cannot close
  while drafts remain (validate, lock or withdraw them) and a closed case accepts no timeline
  change. Authors may validate their own entries and `visibility` was stored but not enforced
  until GLD-017 (enforced since GLD-049: participants READ, internal CONTRIBUTE, restricted MANAGE); SYSTEM entries are server-written only; the AI_PROPOSAL entry type is retired by GLD-030 (see §3g).
- **ORG_UNIT (GLD-041, v2 §5.7, §31, 2026-09-29)** — modelled from the production structure
  (aggregates only). There is no natural unique code: the abbreviation names the service a unit
  belongs to and is inherited by most sub-units (111 values for 738 units) and labels repeat
  across services, so identity is the subject id, live siblings never share a label, and
  `external_ref` keeps the source id. A unit is dissolved, never deleted, and only without live
  sub-units; a dissolved unit takes no child, owned subject or relationship. `owner_org_id`
  became a typed foreign key (no unit existed before, so earlier free-text values were dropped).
  User ↔ unit membership was deferred to GLD-026, where tasks need it (built there).
- **Task (GLD-026, v2 §28, 2026-09-29)** — the legacy system has no task entity, so the model is
  new. A task belongs to its case (not a subject; audited on the CASE subject), like a timeline
  entry. One assignee at a time (an `app_user` or a live org unit) or none; every (re)assignment
  is a `case_task_assignment` row. A done or cancelled task may be reopened with a reason (its
  completion stamps are cleared, the audit keeps them). A case cannot close with open tasks.
  Only completion and cancellation write SYSTEM timeline entries (creation and reassignment stay
  in the history and the audit). Unit membership is the `USER_MEMBER_OF_ORG_UNIT` relationship;
  the SPA offers it to administrators; since GLD-048 a membership needs MANAGE on the unit, and
  since GLD-090 (2026-11-26, product owner) its RPCs need `goeland:admin` too, like every change of
  a security group (GLD-048 had let anyone create a group and manage it).
- **Circulation (GLD-013, v2 §29, spec v1 §9, 2026-09-29)** — modelled from the production
  structure (aggregates only: 134k circulations, 3.1 recipients on average, 60% with several
  ordered steps). A circulation is a composition of tasks: each recipient (one user or one live
  unit) gets a task (origin CIRCULATION) when its step opens; such a task can only be started
  directly, its completion and cancellation belong to the circulation. Every answer (even
  NOT_CONCERNED) is a locked RESPONSE timeline entry authored by the operator who records it
  (since GLD-048 the recipient or a MANAGE holder on the case records it, e.g. one received by mail). Deviation from v1 §9:
  no EXPIRED status — overdue is computed and late answers are accepted; automatic expiry with its
  audit event comes with the scheduler of GLD-028. "For information" recipients (a copy on almost
  every production circulation) are deferred; they could reuse the notifications (GLD-102) or the subscriptions (GLD-111).
- **v2 SQL snippets are illustrative** — implementations follow repo conventions
  (`NOT NULL DEFAULT ''` strings, enum-backed `SMALLINT` statuses, alias-prefixed projections).

### 3h. Review quick-wins applied (2026-09-30, from `reports/report_20260929_opus-5.5.md`, GLD-042)

- 🔐 **Browser security headers** on every response (`internal/platform/httpserver/headers.go`): CSP
  limited to the own origin (inline styles for Vuetify, the auth server in `connect-src` in jwt
  mode), nosniff, no framing, referrer, opener and permissions policies; checked in Chrome on
  every SPA page without a violation. HSTS stays with the TLS terminator.
- 🧹 **Shared database plumbing** — `sqlkit.InTx` and a `sqlkit.MapDBError` base (SQLSTATE
  constants, `PgErrorWithCode`) replace the per-domain copies; each domain keeps its messages.
- ⚡ **Batched search hydration** — case, actor, document, thing and org unit searches load a
  page's related rows in a fixed number of queries (`sqlkit.CollectIndexedTx` /
  `CollectGroupedTx` batch loaders and `core.GetSubjectHeadersTx`), guarded by a
  query-counting integration test (was three to five queries per row).
- 🧪 **API surface test** — every RPC the §50 scenario does not reach is called once over REST;
  Connect adapters 72-79 % covered (were 13-56 %), 74.8 % overall. It found GLD-043 (an unknown
  query parameter answers 500).
- 🧪 **SPA unit tests** — Vitest on the pure `utils/` modules in `make front-check`; the contact
  rules run against the server's own cases (`internal/actor/testdata/contact_values.json`).
- 🛡️ **Unknown REST query parameters answer 400** (GLD-043, `internal/platform/httpserver/restroutes.go`):
  checked against the request message of the matched binding instead of the transcoder's 500.

Deferred: rate limiting (ingress, see PRODUCTION_READINESS) and the k8s smoke test in CI.

### 3i. Review quick-wins applied (2026-09-30, from `reports/report_20260930_gpt-5.md`, GLD-044)

- 🧪 **Database tests in CI** — a PostGIS service runs the integration tests, the §50 scenario and
  the API surface test in the same `make release-check`; `GOELAND_REQUIRE_DB_TESTS=true` makes a
  missing database a failure, so a green CI can no longer mean "skipped".
- 🔐 **Append-only logs in the database** (`0021`): `audit_event` and `reference_change` refuse
  UPDATE, DELETE and TRUNCATE; separating the DDL role from the runtime is GLD-046.
- 🔐 **Auth hardening** — bounded PAT cache; HTTPS required for `AUTH_SERVER_URL` outside
  loopback (opt-in for mesh-encrypted clusters); bounded, validated `X-Request-ID`.
- 🧹 **Developer experience** — `make test` / `make lint` work on a clean checkout; configuration
  tests; stale documentation corrected. CI pinning rule reworded (third-party actions by SHA,
  GitHub's own on their major tag).

Planned from the same review: governed downloads and a server-side confidentiality ceiling
(GLD-017), orphan upload collection (GLD-045, done 2026-11-25: `document.OrphanCollector`, delay
`GOELAND_ORPHAN_UPLOAD_TTL_HOURS`), migration/runtime separation (GLD-046).

### 3j. Authorization model (decided 2026-09-30, GLD-017, from the legacy rights profile)

The legacy grants rights per case to an employee, an org unit or a security group (2.4M rows on
512k cases: 78% to units, 22% to employees, median 3 per case), on the scale Contrôle total /
Edition / Ajout suivis-documents / Consultation / Aucun accès; non-confidential cases are readable
by every employee; about 120 security groups act as application roles; documents use a separate
0-6 confidentiality level relative to the poster's unit and 436k per-document group grants.
Decisions for the POC (v2 §32):

- 🚀 **One model for every subject** (CASE, DOCUMENT, ACTOR, THING, ORG_UNIT) — the legacy could not
  protect actors or things, a known pain point.
- **Levels** READ < CONTRIBUTE < MANAGE < FULL_CONTROL; **no deny level** (63 legacy rows): a
  restriction is a more specific, lower grant.
- **Most specific grant wins**: personal, then the caller's groups (highest among them), then the
  nearest org unit (a unit grant covers its sub-units), then a kind-wide application role, then
  the baseline — READ when `confidentiality_level` < 2, nothing otherwise, and no administrator
  bypass on confidential subjects. The legacy's first-match order is dropped.
- **Groups** are GROUP subjects (named sets of users, not nested at first) — needed for the
  cross-unit audiences of sensitive documents.
- **No live inheritance** between a case and its documents: linking never changes a document's
  confidentiality or widens its readers (READ on the document and CONTRIBUTE on the case are
  required); depositing a document from a case copies the case's grants and level once.
- 🚀 **Grants carry grantor, date and reason and keep their history** (the legacy overwrites in
  place); application roles live in Goéland (`goeland:admin` from the ADMIN role, not the token);
  first administrators from `GOELAND_BOOTSTRAP_ADMINS`.
- **Default access per case type (GLD-050)** — a minimum confidentiality and a template of grants
  (users, groups, units and CREATOR_UNITS, the creator's direct units at creation), copied once
  onto each new case next to the creator's FULL_CONTROL and the owning unit's MANAGE (the highest
  level kept per grantee); changing a template leaves existing cases unchanged (no live
  inheritance), and template changes are logged in `reference_change`. The legacy gives most
  cases grants to the creator's unit (78% of its grants go to units), which CREATOR_UNITS covers.
- **Strict JSON bodies (GLD-050)** — a request body naming an unknown field answers 400
  INVALID_ARGUMENT on REST and Connect: a misspelt field (inside `initialGovernance`, say) was
  otherwise dropped in silence and the request applied without it. The SPA ships with the server,
  so there is no client of another version to stay lenient for (unknown query parameters: GLD-043).
- **Identity provider (go-cloud-k8s-auth, GLD-050)** — a login is linked to an existing account by
  e-mail only when the provider asserts the e-mail verified (Google `verified_email`, a verified
  GitHub address; Microsoft Graph never), otherwise it is refused instead of taking that account
  (and its Goéland identity) over; the user directory is for administrators.

- **Legacy data import (GLD-051, GLD-052, decided 2026-10-01)** — a one-shot, repeatable load of a
  brand-new local database from the legacy replica, to show and test the POC on production data
  and volume (~610k subjects, ~2.4M grants, ~2.8M relationships). A transform, not a copy: set-based
  in one transaction, deterministic ids, `subject_provenance` + one `import_batch` per run (GLD-027
  pulled forward) instead of per-row audit, legacy dates and creators kept. The legacy employee id
  is the POC user id (a shared environment needs the identity provider or the production F5 JWT
  service to issue it). Real data stays on the machine; the rules live in `docs/IMPORT_MAPPING.md`.

- **Sensitive read audit (GLD-033, decided 2026-10-14)** — `access_audit_event`, distinct from
  the mutation audit: only confidential subjects (level >= 2) are logged — their detail read, a
  confidential case's timeline and a confidential document's download (with the version served),
  plus the refusals (DENIED), which show probing. Lists and searches are not logged row by row,
  and ordinary reads not at all (the legacy logged every case opened: 18.7M rows). The row is
  written before the answer and the read fails without it (no trace, no read); the table is
  append-only and kept without limit in the POC. Administrators read the whole log, a holder of
  FULL_CONTROL its subject's; a label is shown only to who may read the subject; reading the log is
  not logged; the legacy access logs are not imported. `EXPORT` is reserved for the export task.
  **Superseded 2026-11-26 by GLD-089 (product owner's decision):** like the legacy
  `AffaireLogAcces` / `DocumentLogAcces`, every detail read and download is logged (READ, whatever
  the confidentiality; READ_SENSITIVE kept for older rows), refused changes too (WRITE_DENIED), a
  repeated access once per 15 minutes; anyone who may read a subject reads its log (« Consultations »
  on each detail page), since in the legacy this transparency answered « who saw this case » and
  deterred browsing. Migration `0041`.
- **Case export (decided 2026-10-14, GLD-029; the user picked MANAGE with filtered contents, every
  export audited, all versions, and a background job):** exporting a case needs MANAGE (a full
  offline copy is more than reading it); the archive holds only what the requester may read, and
  the manifest counts the withheld relationships and timeline entries, never which. Every request
  is recorded as EXPORT on the case, granted or refused, whatever its confidentiality (exports are
  rare and "who took a copy" matters for any case), and each confidential document placed in an
  archive gets its own EXPORT row. The bytes of every version are included, each digest once. The
  archive is built by a background worker (claimed with `FOR UPDATE SKIP LOCKED`, retried when a
  worker dies, requeued on shutdown) as the requester, who must still hold MANAGE then and at
  download; only the requester downloads it, until it expires (`GOELAND_EXPORT_TTL_HOURS`). The
  manifest is the typed `CaseExportManifest` message reusing the API messages; internal storage
  references are blanked and each blob's digest is checked while it is copied.

- 🚀 **Case and object pages on the same model (GLD-068, GLD-069, 2026-10-15)** — the case page
  separates its progress (timeline, tasks, circulations), its parties and documents (roles panel,
  titles read from the case: "Intervenants", "Pièces du dossier") and the technical side; the object
  page shows the object on the City of Lausanne's own maps (plan, cadastre, orthophotos, LV95) rather
  than only an outline, since that is the map the city's staff know. Since GLD-080 (2026-12-02) the
  map source is a deployment setting (`GOELAND_MAP_SOURCE`): Lausanne by default, or swisstopo's open
  national maps, aerial images and cadastre for a deployment outside the City (the public demo).
- 🚀 **AI proposals decided by a person (GLD-030, 2026-12-03)** — beyond v2 §40: an agent proposes
  a task, a link or the answer of a circulation step addressed to its user, checked with the real
  action's rules; a person accepts it after editing if needed, which runs the action in their name
  and with their rights, or rejects it with a reason. The trace keeps the agent's client and declared
  model, its rationale, what was proposed and what was applied; pending proposals expire when the
  case closes, and an agent's timeline drafts leave the same trace.
- 🚀 **Stable case address by business reference (GLD-100, 2026-12-03)** — `/cases/ref/OPC/2026-000087`
  opens the readable case carrying that reference: a link written from a reference alone, or kept
  across the demo's nightly reset, still works; the agent links cases this way.
- 🚀 **An AI agent in the demo through MCP (GLD-097, 2026-12-02)** — beyond the spec's AI
  proposals (v2, GLD-030): an agent connected over the Model Context Protocol works as a demo user,
  through the same API, rights, access log and audit, on synthetic data only (demo mode); it writes
  drafts a person validates, marked as the agent's in the entry and the audit, so an AI-written
  record is never mistaken for a person's; its drafts are INTERNAL unless asked otherwise (GLD-098),
  so an agent's text reaches outside parties only by a person's choice.
- 🚀 **Document page on the same model (GLD-075, 2026-10-27)** — the last detail page to follow:
  the download is the main action, the cases, actors and objects come grouped by role beside the
  versions, and integrity, governance and audit move to the technical tab.
- 🚀 **User administration (GLD-093, 2026-11-26)** — beyond the spec's users mirrored from the token:
  an administrator pre-registers a new employee (the directory's id, name, e-mail) and gives them
  units, groups and roles on their page before the first sign-in, which then completes the user;
  the identity stays the directory's, so it is never edited in Goéland.
- 🚀 **« Mon tableau de bord » (GLD-088, 2026-11-26)** — the home page is the caller's own: their tasks,
  then per kind what they changed (audit) or consulted (access log, GLD-089), latest first, in the
  kind's usual list with all its filters (`my_activity` on the four searches, through
  `core.RecordFilter`), so a case worked on every day appears once, at its last activity.
- 🚀 **Document preview (GLD-087, 2026-11-26)** — the document page shows the content itself (image,
  PDF, text) through the governed download, so reading a letter or a photo no longer means a
  download; a confidential document waits for the viewer to ask, since every content read is audited.
- 🚀 **Information hierarchy (GLD-063, decided 2026-10-15 from the user's UI feedback)** — a detail
  page shows the essentials first and unfolds the rest, instead of one flat table where every link
  and every technical panel weighs the same (the legacy Goéland, ugly as it is, grouped by category
  with counts). A relationship group is titled from the subject on screen: the role it plays and
  the other kind ("Client des affaires suivantes", "Client de l'affaire suivante") or, from the other
  end, the role itself ("Clients"); groups are sorted alphabetically, counted before opening (only
  what the viewer may read), cases filter by state and, past 10, by type and period; document groups
  unfold by family. The technical side (access, governance, audit, the raw relationship table with
  end and unlink) sits in its own tab. The header links the registers the city uses (UID register,
  ABACUS debtor, Swiss phone directory) and the app bar shows the server version for reports.
  Piloted on the actor page; the other detail pages follow once judged on the real data.
- 🚀 **Sortable tables (GLD-055, GLD-056, GLD-057, 2026-10-02/08)** — every list and detail table sorts by a
  click on its headers (the spec asks for none): paged lists on the server through a whitelisted
  `order_by`, short ones in the browser. A subject's relationships became one list in both
  directions (`both_directions`), so a sort orders the whole table rather than each direction.
  The type pickers list their catalogue by label and the long ones filter as you type, accents
  aside (GLD-057): the imported catalogues hold hundreds of `LEG_<id>` codes.

### 3k. Five assessments of v0.25.0 (checked 2026-12-09 against v0.31.1, GLD-103 to GLD-108)

`reports/Goeland_POC_2026_v0.25_Independent_Technical_Assessment_*.pdf` (ChatGPT, Claude, Gemini,
Grok, Kimi). Findings that held became GLD-103 to GLD-108; the outbox claim fencing goes with its
first consumer (GLD-102). Not retained, with the reason:

- **No tests for `internal/access` or `internal/caseexport`** — they live in `internal/integration`
  (`access_test`, `access_enforcement_test`, `read_filter_test`, the export tests), run in CI
  against PostGIS.
- **Kubernetes without non-root, limits or SKIP LOCKED workers** — all present (`securityContext`,
  `resources`, `readOnlyRootFilesystem`; workers claim with `FOR UPDATE SKIP LOCKED`).
- **`.trivyignore` without expiry** — every entry carries `exp:`.
- **Demo code in the production binary as a blocker** — demo mode refuses to start without the
  `demo_dataset` row and the MCP endpoint without demo mode; a build tag would add nothing decisive.
- **Generated code out of Git, Connect-ES in the SPA** — the committed generation is a checked
  reproducibility gate (GLD-008) and the SPA deliberately uses plain REST with checked types (GLD-072).
- **No shared blob store, no AI proposals** — outdated: S3 since v0.23.0 (GLD-020), proposals since
  v0.29.0 (GLD-030).
- **Reuse of a document by content leaks it** — the reuse only picks a document the caller may read
  (GLD-049); the upload existence oracle stays the accepted risk recorded in §3g.
- **GitHub's own actions on their major tag** — decided 2026-09-30 (§3i).
- **Documentation too heavy** — kept; its restructuring into a short first read with detailed
  documents per subject, without losing information, is to be discussed separately.
- Deferred: splitting `internal/core` (since done: GLD-116, GLD-117), idempotency keys for creations, moving the adapters' access
  checks into the transactions (a window of milliseconds), a demo build tag.

### 3l. Document templates (decided 2026-12-23, GLD-118) 🚀

Beyond the spec: business users turn an existing Word letter into a template and produce letters
from a case, without a developer. A separate trial on invented data led to these decisions:

- **The original DOCX is the only source of the layout** — targeted XML edits left everything
  outside the fields identical byte for byte. DocxGo (2.16.0 and 2.19.0) is not retained: it lost
  explicit non-bold runs and damaged the header.
- **Fields are Word content controls (`w:sdt`)** — they survived an edit of the template in Word,
  where positions stored apart were lost as soon as the sentence changed.
- **The PDF is converted from the filled DOCX** by Gotenberg 9.16.0 (LibreOffice). The page layout
  depends on the LibreOffice version, so after an upgrade the PDF of a few letters is looked at again (no automated layout test here). A style named
  « Heading » is renamed in the copy sent for conversion only, else its bold is lost.
- **A web editor producing HTML (TipTap) is not retained** — it gives no editable DOCX, and its Word
  import lost the header, the alignments and the styles of the letter.
- **Accepted for a first version** — the trial was completed by the product owner only, on one
  letter; the trial by a business user is GLD-121. The warning about
  example values left in a template was not built in the trial; GLD-120 added it.

---

## 4. Tests

- ✅ Pure unit tests: pagination, subject-kind validation, dbmate migration parser, authadapter.
- ✅ Automated DB integration tests (`internal/integration`): migrations idempotency + seed data,
  the full document lifecycle (create → search → metadata update → link → finalize+lock →
  locked-update rejected → soft delete → deleted-mutation rejected → audit trail), and the
  **actor lifecycle** (org create with contacts+category → search → update/label-sync →
  case→actor link → soft-delete+rejection → audit; person minimal identity (derived display name, search by names, required last name);
  organization `legal_name` required; 33 categories seeded), and the **case lifecycle**
  (seeded types → create with allocated reference → actor roles + document links →
  transitions with reasons → closed-case freeze → reopen → explicit reference → soft delete),
  and the **timeline** (draft citing a document → auto case link → edit → validate with
  pinned version → immutability through the service and the DB triggers → corrections rules
  → drafts block closure → SYSTEM entry on close → closed case rejects entries → case audit),
  the **circulations** (two steps with user and unit recipients, managed tasks, answers opening
  the next step, completion summary, closure refused while open, cancellation),
  the **tasks** (creation, reassignment history, assignee checks, state machine, SYSTEM entries,
  "my tasks" through unit membership, closure refused with open tasks, closed case frozen),
  and the **org units** (seeded types → tree path → sibling labels and external references →
  no cycle through the service and the trigger → dissolution order → owning unit and case roles
  refused for a dissolved unit).
  Env-gated on
  `GOELAND_TEST_DATABASE_URL` (needs PostGIS/pgcrypto/pg_trgm/unaccent); skipped when unset so
  `go test ./...` stays green without a database.
- ✅ **End-to-end scenario** (`internal/app/scenario_test.go`, 2026-09-29): v2 §50 over HTTP
  against the real handler (REST JSON through Vanguard, dev tokens), covering authentication (401),
  scopes (403 without `goeland:admin`), protovalidate (400), error mapping (FAILED_PRECONDITION on
  a closed case) and the module wiring. The **API surface test** (`api_surface_test.go`,
  2026-09-30) calls every other RPC once. Combined coverage with the integration tests: 74.8%.
- ✅ DB integration coverage beyond the lifecycles (spec §16): relationships (end, unlink,
  sorting), timeline, circulations, tasks, org units, append-only logs, business references,
  reference administration, roles, grants and their enforcement, the read filter, default access
  per case type and batched searches — one `internal/integration` file per area; add one with each
  new domain.
- 🟡 Frontend: Vitest unit tests of the pure `utils/` modules (contact rules shared with the
  server, list sort, picker search, ...) in `make front-check`, beside type-check, lint and
  build; component tests are still to come (GLD-009).
- ✅ CI (`.github/workflows`): `make release-check` on push/PR to `main`; Trivy image CVE scan on
  push/PR to `main` and weekly; on version tags, `make release-check`, then the image
  build/scan/publish and the cross-compiled binary release once CI passed on the commit.

---

## 5. Next slices

Implementation order and task state now live in [`docs/ROADMAP.md`](../docs/ROADMAP.md)
(`GLD-NNN` task IDs, 2026-09-23): Case spine (Case, Timeline, Circulation), Actor
follow-ups, Thing, real authorization, real-data import, plus the contract-honesty
fixes surfaced while documenting the API. This section no longer duplicates that order.

Keep honouring the design rules (spec §17): explicit model, no EAV, JSONB only for
secondary data, non-destructive deletes, every mutation audited, every relationship
typed & validated.
