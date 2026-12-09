# go-cloud-k8s-poc-2026 (Goéland POC) — Agent Instructions

Read this before making changes. It captures the conventions, the layers that
must stay in sync, and the non-obvious gotchas discovered while building the POC.

## Security

- Never copy, print, log, or commit real credentials, passwords, tokens, keys,
  cookies, or connection strings from `.env`, local config, or command output.
- Use obvious placeholders in examples: `<db-password>`, `<jwt-secret>`,
  `<dev-token>`, `pat_<redacted>`.
- Do not read or display secret-bearing environment files unless the task
  requires inspecting their structure, and redact all values.
- `.env_sample` lists every variable the server reads (`make docs-assert` checks it): add a new
  variable there with its default and a pointer to its documentation.
- Values in `.env` must not be quoted: the Makefile includes and exports the
  file, so quotes become part of the value.
- `.env` and coverage files are Git-ignored, but that does not make their
  contents safe to expose.

## Documentation quality contract

`docs/DOCUMENTATION.md` is the normative documentation contract for human and
agent contributors. Read and follow it whenever a change affects Go or
Protobuf contracts, repository files, stable operational claims, roadmap state
or a release. Keep the detailed rules centralized there; references in this
file and the README are entry points, not competing copies. Run
`make docs-check` for documentation-sensitive changes and `make check` before
handoff; never bypass a failing documentation gate.

## What this project is

A proto-first POC rebuilding the conceptual core of **Goéland** (territorial
administrative case management) from the active spec
`requirements/goeland_poc_domain_model_agent_v2.md` (v2; v1 kept as history).
It is **not** a re-code of legacy Goéland — it is a clean, durable core:

> a graph of durable business **subjects**, linked by **typed relationships**,
> animated by chronological history, protected by rights, made trustworthy by
> **auditability**.

Stack: proto-first (buf) · ConnectRPC + Vanguard · pgx raw SQL with `db:"..."`
tags · bundleable `pkg/<domain>/module` pattern · embedded dbmate migrations ·
PostGIS-ready from migration 0001 · an embedded **Vue 3 + Vuetify 4 SPA**
(`cmd/goeland-server/goeland-front`, `//go:embed`) served at `/`.

**Progress tracking:** the **active spec is v2**
(`requirements/goeland_poc_domain_model_agent_v2.md`, cite as "v2 §N"); the original
`requirements/goeland_poc_domain_model_agent.md` is kept as **historical v1** (older
"spec §N" citations refer to it). Both are immutable statements of intent — do not rewrite
them to match reality; record reconciliations in `IMPLEMENTATION_STATUS.md` §3g.
The living state against the spec (built areas / decided enhancements / deviations) is
`requirements/IMPLEMENTATION_STATUS.md` — **update it (a few lines) at the end of
each slice**, and add automated tests as you land each new domain. Implementation
**order and task state** live only in `docs/ROADMAP.md` (`GLD-NNN` task IDs): update it
whenever a task starts, completes, changes scope or order.

### Implemented so far

- **core** (`pkg/core`) — transversal: `subject_ref` (+ optional `business_ref` in a
  namespace, allocated `YYYY-NNNNNN` by `business_ref_counter`), `record_metadata`,
  `audit_event`, `relationship_type`, `subject_relationship` → `CoreService`.
- **document** (`pkg/document`) — modern GED entity → `DocumentService`.
- **actor** (`pkg/actor`) — external persons & organizations → `ActorService`.
  Modelled from the real production `Acteur` schema (`actor_kind` PERSON/ORGANIZATION,
  typed `actor_contact`, seeded `organization_category`). Roles are NOT columns —
  actors attach via typed `CoreService` relationships (`CASE_HAS_ACTOR_*`,
  `DOCUMENT_*_ACTOR`); a person carries only a minimal identity (salutation, last and first
  name, GLD-039; display name derived as "<first> <last>" when blank) plus the register link
  — no birth date, AVS number or civil-registry data. Typed complements
  ("contacts": phone, e-mail, IDE, VAT, ...) are validated and stored normalized per type
  by `pkg/actor/contacts.go` (E.164 phones, IDE check digit, ...); the SPA mirrors the rules
  in `utils/contactRules.ts` — change both together (both test suites read the shared cases in
  `pkg/actor/testdata/contact_values.json`, so a one-sided change fails `make check`). Addresses (GLD-014) are `address` rows
  linked M:N by `actor_address` with a role (head office, branch, correspondence, billing,
  residence, other) and one principal. Replacing contacts or addresses is non-destructive (GLD-007): the
  rows that left the list are ended (`ended_at`, `ended_by`), identical ones are kept untouched, and the
  audit records only the counts (`contacts_ended`, `addresses_added`, ...). A branch acting as a
  distinct party or a contact person is another actor linked by `ACTOR_BRANCH_OF_ACTOR` /
  `ACTOR_CONTACT_PERSON_OF_ACTOR`.
- **case** (`pkg/casefile`) — the affaire: `case_type` (with a business-reference
  namespace) + `case_file` → `CaseService`. Status lifecycle OPEN / IN_PROGRESS /
  SUSPENDED / CLOSED (`casefile.transitions`; closing and reopening need a reason, a
  closed case is frozen → `core.ErrInvalidState` = FAILED_PRECONDITION), independent of
  any workflow. The reference is allocated in the type namespace by default
  (`2026-000123` in namespace `OPC`). Participants, documents and related cases are typed relationships.
- **thing** (`pkg/thing`) — business objects (parcel, building, street, tree...) →
  `ThingService`. Geometry is `geometry(Geometry, 2056)` (LV95) with a GIST index, exchanged
  as GeoJSON; it must be valid, inside Switzerland (rejects WGS84 degrees) and of a type
  fitting the thing type (polygonal parcel; point or polygonal building). Parcels carry commune
  OFS number + parcel number (unique) and EGRID, buildings EGID (unique), ECA number and RegBL
  status in 1:1 tables; land-rights roles are `THING_HAS_ACTOR_*` relationships.
- **timeline** (`pkg/timeline`) — the case "suivis": `case_timeline_entry` +
  `timeline_document_link` → `TimelineService`. Entries belong to the case (not subjects;
  audited on the CASE subject). Only a DRAFT changes; VALIDATED / LOCKED / WITHDRAWN are
  immutable (DB triggers too) and a correction is a new entry (`corrects_entry_id`). Citing a
  document links it to the case (`CASE_HAS_DOCUMENT`) and validation pins its current version.
  `casefile` calls `timeline.EnsureNoDraftsTx` before closing and `timeline.RecordSystemEntryTx`
  on every status change (timeline never imports casefile).
- **orgunit** (`pkg/orgunit`) — internal organizational units (never ACTORs): `org_unit_type`
  + `org_unit` → `OrgUnitService`, ORG_UNIT subjects in one tree without cycles (service check +
  trigger, tree mutations serialized by an advisory lock). No unique code: the abbreviation is
  inherited by sub-units; live siblings never share a label; `external_ref` keeps a source id.
  Dissolved, never deleted (only without live sub-units); a dissolved unit takes no child,
  owned subject (`record_metadata.owner_org_id`, a typed FK checked by
  `core.InsertRecordMetadataTx`) or relationship (`core.LinkSubjectsTx`). Mutations need
  `goeland:admin`. `cmd/goeland-import-orgunits` imports the real tree (structure only).
- **task** (`pkg/task`) — case tasks: `task_type` + `case_task` + `case_task_assignment` →
  `TaskService`. Tasks belong to the case (not subjects; audited on the CASE subject; every
  mutation guarded by `core.EnsureOpenCaseTx`). OPEN → IN_PROGRESS → DONE | CANCELLED, reopen
  with a reason (`task.moves`); one assignee (app_user or live org unit) or none, history kept;
  `origin` MANUAL today. Completion / cancellation write SYSTEM timeline entries
  (`timeline.RecordSystemEntryTx`); `casefile` calls `task.EnsureNoOpenTasksTx` before closing.
  "My tasks" include the caller's units through `USER_MEMBER_OF_ORG_UNIT`.
- **circulation** (`pkg/circulation`) — `case_circulation` + `case_circulation_recipient` →
  `CirculationService`: a composition of tasks. Each recipient (user or live unit) gets a task
  (`task.CreateTx`, origin CIRCULATION) when its step opens; only the circulation completes or
  cancels it (`task.MoveTx` with `MoveOptions{ByOrigin}`). An answer writes a locked RESPONSE
  entry (`timeline.RecordSystemEntryTx` with a Type), a fully answered step opens the next one,
  the last answer completes the circulation with a SYSTEM summary. `casefile` calls
  `circulation.EnsureNoOpenCirculationsTx` before closing. Import order: casefile → proposal →
  circulation → task → timeline → core (never the reverse); likewise casefile → retention → core.
- **proposal** (`pkg/proposal`) — AI proposals with human validation (GLD-030, v2 §40) →
  `ProposalService`, stored in `ai_action` (`core.InsertAIActionTx`, `pkg/core/aiaction.go`). Only a
  request carrying `core.WithAgentOrigin` proposes (PERMISSION_DENIED otherwise): a task or a link
  (CONTRIBUTE on the open case, READ on the other end, checked with `task.CheckContentTx` /
  `core.CheckLinkTx`) or the answer of a circulation step addressed to its user
  (`circulation.AwaitingStepTx`). Accepting (possibly edited, `applied`) runs `task.CreateTx` (origin
  AI, a people-owned task like a manual one), `core.LinkSubjectsTx` or `circulation.RespondTx` as the
  person, with their rights, in the decision's transaction; an agent never decides. Rejecting needs a
  reason (the person it was made for, or MANAGE). An agent's timeline draft leaves a TIMELINE_ENTRY
  trace decided by `timeline` on validate / lock / withdraw (`core.DecideTimelineDraftTraceTx`);
  closing a case expires pending proposals (`core.ExpireCaseAIActionsTx`, AI_PROPOSALS_EXPIRED).
- **portal** (`pkg/portal`) — the citizen view (GLD-086) → `PortalService` (citizens) and
  `PortalStaffService` (employees). A token carrying `core.ScopePortal` (`goeland:portal`) is a
  citizen's: `core.RecordingVerifier` keeps that scope alone and never records it as an `app_user`;
  `portal_account` maps its id to a person ACTOR, whose open `CASE_HAS_ACTOR_REQUESTER` edges are
  its requests. It sees only what an employee with CONTRIBUTE shared in the append-only
  `requester_share` (a validated or locked entry of participant visibility, or one document
  version), plus status steps without reasons; never reuse an employee RPC with a filter for it.
  Its answer to a REQUEST entry is a locked RESPONSE (`timeline.RecordRequesterAnswerTx`, origin
  REQUESTER) with attachments deposited by `document.DepositTx`, shared back. Reads and downloads
  are logged with the source REQUESTER; the citizen's upload never reveals a digest or a reuse.
  It files a new request (GLD-101, `pkg/portal/filing.go`) of a case type open to the portal
  (`case_type.portal_open`, which needs a live `responsible_org_unit_id`): `casefile.CreateTx` with
  no creator grant, owned by that unit (MANAGE), a REQUESTER filing entry
  (`timeline.RecordRequesterFilingTx`), a shared acknowledgement and a triage task of origin PORTAL
  (people handle it like a manual one) for the unit; at most `GOELAND_PORTAL_MAX_FILINGS_PER_DAY`
  per day (`core.ErrResourceExhausted`). While that task is OPEN it may withdraw the request
  (`task.MoveTx` with `AsServer`, then `casefile.TransitionTx` to CLOSED). Import order: portal →
  casefile (never the reverse).
- **access** (`pkg/access`) — grants and security groups → `AccessService` (GLD-048). A grant gives
  READ < CONTRIBUTE < MANAGE < FULL_CONTROL on one subject to a user, a GROUP subject or an org
  unit (covering its sub-units); changes keep history, are audited on the subject, and the last
  FULL_CONTROL is kept. Membership is `USER_MEMBER_OF_GROUP`. Groups and their members are managed
  by administrators only (GLD-090: every group RPC that changes something requires `goeland:admin`).
  The effective level lives in `core` (see "Authorization" below).
- **caseexport** (`pkg/caseexport`) — the case export (GLD-029, v2 §51) → `CaseExportService`:
  `RequestCaseExport` (MANAGE on the case, recorded as EXPORT in `access_audit_event` whether
  granted or refused, any confidentiality) queues a `case_export` row; `Service.Run`, started by
  `serve` on every replica, claims jobs with `FOR UPDATE SKIP LOCKED`, rebuilds the requester's
  view (`core.ViewerTx`, the domain read services) and streams a ZIP into the blob store:
  `manifest.json` (a `CaseExportManifest`, protojson) and each blob once at `blobs/<sha256>`
  (digest checked while copying), plus EXPORT rows for the confidential documents included. Only
  the requester downloads (`GET /api/case-exports/{id}/content`, `cmd/goeland-server/export.go`)
  while it holds MANAGE, until `GOELAND_EXPORT_TTL_HOURS` (default 24) expires the bytes. It
  imports the domains; no domain imports it.
- **retention** (`pkg/retention`) — retention of closed cases (GLD-032 step A, v2 §35-36) →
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
  purpose TRANSFER (built with `core.SystemViewer`, no read filter, downloaded by records managers,
  kept 90 days), records EXPORT, locks the case and marks its retention ARCHIVED, and keeps the
  proof manifest (stored as exact text, so its SHA-256 can be recomputed); every download of a
  transfer package is logged as DOWNLOAD. Executing a DESTROY bordereau (GLD-077,
  `pkg/retention/elimination.go`) runs `SET LOCAL goeland.disposal = 'on'` and blanks what the audit,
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
  `//go:embed` and served at `/`. See "Frontend" below.

### Not yet built (same foundation)

search (Meilisearch), workflow; the outbox (GLD-028) exists but has no business
consumer yet. The Actor
domain continues too (the full production role vocabulary mapped onto
`relationship_type` with Case/Thing).
Design new domains as first-class subjects that reuse the core primitives.

**Volume (GLD-053):** a search or list over a growing table uses `core.CappedPageSQL` (matches
in index order up to 10 001, the page taken from them, `TotalCapped` reported) with the governance
joined by `core.MetadataLateralSQL` (a plain join let the planner hash-join every subject), and an
index on its sort key; detail pages page their relationships (`usePagedRelationships`) instead of
`includeRelationships`. Measure on the imported data before calling a list fast. A list is
sortable (GLD-055): a paged one takes `order_by` (a `core.SortField` whitelist built with
`core.SortedQueries`, NOT NULL keys indexed; mark nullable keys `Nullable`), a short one sorts in
the browser (`utils/listSort.ts`); its headers are `SortableHeader`. A sort key read from another
table is a scalar subquery, not a join (GLD-056: joined, the planner sorted all of `subject_ref`
to find the first labels of one subject's relationships).

**Legacy data import (GLD-051, GLD-052):** `cmd/goeland-import` (`pkg/legacyimport`) loads a
brand-new local database from the read-only legacy replica in one transaction (dry run = full run
rolled back), set-based with COPY, deterministic UUIDv5 ids, a `subject_provenance` row per
subject and one `import_batch` marker instead of per-row audit; it bypasses the domain services on
purpose, so it must keep their invariants by construction (one open edge per type, live units and
groups, CHECK rules, `actor.NormalizeContactValue` for contacts). Real data never leaves the
machine: print counts only, never values, and keep screenshots of imported data out of the
conversation. Rules and runbook: `docs/IMPORT_MAPPING.md`; rebuild with `scripts/import_rebuild.sh`.

## Key paths

```text
proto/goeland/v1/            core.proto, document.proto, actor.proto, case.proto, thing.proto, timeline.proto, orgunit.proto, task.proto, circulation.proto, access.proto, export.proto, retention.proto, proposal.proto, portal.proto  (API contract, source of truth)
gen/goeland/v1/              generated Go + ConnectRPC          (never hand-edit)
api/openapi/                 generated OpenAPI (goeland.swagger.yaml, from google.api.http; never hand-edit)
pkg/version/                 build/version metadata
pkg/authadapter/             JWT + PAT + dev token verification (shared, ecosystem-wide)
pkg/core/                    transversal domain
  ├── tx.go                  exported tx-scoped helpers reused by sibling domains
  ├── module/                bundleable module + OWNS the full schema bootstrap
  │   └── db/migrations/     0001..0048 (dbmate format)
pkg/document/                document domain (reuses core primitives)
  └── module/                bundleable module (NO migrations; core owns schema)
pkg/blobstore/               content-bytes contract (Put/Get/Delete, spec v2 §23), domain-neutral; Chain
  ├── filestore/             local-filesystem implementation (internal:// refs)
  ├── s3store/               S3-compatible implementation, tested on Garage (s3:// refs, GLD-020)
  └── blobstoretest/         conformance suite every implementation must pass
pkg/actor/                   actor domain: persons & organizations (reuses core primitives)
  └── module/                bundleable module (NO migrations; core owns schema)
pkg/casefile/                case (affaire) domain: types, status lifecycle (reuses core primitives)
  └── module/                bundleable module (NO migrations; core owns schema)
pkg/thing/                   thing (objet) domain: parcels, buildings, LV95 PostGIS geometry
  └── module/                bundleable module (NO migrations; core owns schema)
pkg/orgunit/                 organizational units (ORG_UNIT subjects in one tree, dissolution)
  └── module/                bundleable module (NO migrations; core owns schema)
pkg/access/                  grants and security groups (AccessService; the effective level is in core)
  └── module/                bundleable module (NO migrations; core owns schema)
pkg/caseexport/              case export jobs: ZIP archive builder, worker, expiry (CaseExportService)
  └── module/                bundleable module (NO migrations; core owns schema) + worker
pkg/retention/               retention of closed cases: policies, snapshot at closing, holds, due list (RetentionService)
  └── module/                bundleable module (NO migrations; core owns schema)
pkg/circulation/             case circulations (recipients by step, answers in the timeline)
  └── module/                bundleable module (NO migrations; core owns schema)
pkg/proposal/                AI proposals decided by a person (ai_action; accept runs the domain helpers)
  └── module/                bundleable module (NO migrations; core owns schema)
pkg/portal/                  citizen view: requests, shares with the requester, answers, portal accounts
  └── module/                bundleable module (NO migrations; core owns schema)
pkg/task/                    case tasks (assignment history, lifecycle, "my tasks")
  └── module/                bundleable module (NO migrations; core owns schema)
pkg/timeline/                case timeline (suivis): entries, corrections, cited documents
  └── module/                bundleable module (NO migrations; core owns schema)
pkg/demodata/                synthetic demo generator (GLD-079): catalogue, org chart, demo users, hero cases, through the API
pkg/integration/             env-gated DB integration tests (migrations + document/actor lifecycles)
cmd/goeland-server/          server: pool → migrate → wire the modules → one shared transcoder
  ├── server.go              routes; embeds + serves the SPA (SPA fallback to index.html)
  ├── upload.go              out-of-proto POST /upload + GET /{id}/content (own bearer check)
  ├── export.go              out-of-proto GET /api/case-exports/{id}/content (archive download)
  ├── config.go              server config incl. GOELAND_DOCUMENT_PATH / _MAX_UPLOAD_BYTES / GET /config
  └── goeland-front/         Vue 3 + Vuetify 4 SPA (bun/Vite); dist/ is //go:embed'd (gitignored)
cmd/doccheck/                documentation checker (GoDoc coverage + exact atlas inventory)
cmd/goeland-import-orgunits/ optional import of the legacy org unit tree from a read-only replica (structure only)
cmd/goeland-import/          one-shot legacy data import (pkg/legacyimport) into a brand-new local database
.github/workflows/           CI: ci (make release-check), cve-trivy-scan, docker-publish, release
docs/                        DOCUMENTATION.md (normative doc contract), ROADMAP.md (GLD-NNN tasks), atlas.md, PRODUCTION_READINESS.md, RETENTION.md
```

## Commands

- `make run` — `buf generate` + run the server from source (default `127.0.0.1:8080`).
- `make build` — test + build `bin/goeland-server`.
- `make test` — all Go tests with the race detector + `coverage.out`. Package discovery
  excludes the frontend `node_modules` tree, so it is stable after `bun install`.
- `make lint` — `go vet` and `staticcheck` (same filtered package set) + `buf lint`.
- `make docs-check` — `godoc-check` + `atlas-check` (both `cmd/doccheck`) + `docs-assert`
  (`scripts/check_documentation_claims.sh`). See `docs/DOCUMENTATION.md`.
- `make check` — the full local gate: `front-check` (frozen bun install, type-check,
  ESLint, build) + `fmt-check` + `lint` + `cognitive-check` + `build-inputs-check` + `test` +
  `docs-check` + `git diff --check`.
- `make release-check` — `check` + `vuln-check` (govulncheck: reachable vulnerabilities fail) +
  `generated-check` (`gen/` and `api/openapi/` must equal a fresh `buf generate`; needs network) +
  `api-breaking-check` (`buf breaking` against the previous release tag; needs the tags) +
  version/changelog/scripts consistency + roadmap and
  bidirectional roadmap↔changelog traceability + binary build whose `--version` must report
  `Version`. This is exactly what CI (`ci.yml`) runs on every push and PR, and what the
  `release` / `docker-publish` workflows run (after checking tag = `v` + `Version`); they
  publish only once CI passed on the same commit (`scripts/wait_for_ci.sh`, GLD-103), since only
  CI runs the PostGIS and Garage tests.
- **Release:** bump `Version` in `pkg/version/version.go`, the README / roadmap / atlas
  banners and a dated `CHANGELOG.md` section, mark released `GLD-*` tasks `[x]`, run
  `make release-check`, commit on `main`, then `CONFIRM_RELEASE=vX.Y.Z make release`
  (guarded annotated tag + atomic push of `main` and the tag). Never push a tag by hand.
- **DB integration tests** (`pkg/integration`) are gated on `GOELAND_TEST_DATABASE_URL`
  and skip when unset. Run them against a disposable PostGIS database (needs PostGIS/
  pgcrypto/pg_trgm/unaccent):
  `GOELAND_TEST_DATABASE_URL='postgres://…?sslmode=disable' go test ./pkg/integration/...`.
  Do not point them at a working database — they migrate and write test rows.
  The same variable enables the **end-to-end scenario** `cmd/goeland-server/scenario_test.go`
  (spec v2 §50 over HTTP against the real handler) and the **API surface test**
  `cmd/goeland-server/api_surface_test.go` (every RPC the scenario does not reach, once, with
  its not-found mapping) and the **authorization matrix** `cmd/goeland-server/authz_matrix_test.go`
  (GLD-107: `rpcMatrix` classifies every RPC as read, create, contribute, manage, full_control,
  admin, records, own, agent or citizen; each refused one runs as an employee holding only READ and
  must answer PERMISSION_DENIED): run them with
  `go test ./cmd/goeland-server -run 'TestScenarioV2|TestAPISurface|TestRPCMatrix'` after every
  slice that changes an API, add each new RPC to the scenario or the surface test, and classify it
  in `rpcMatrix` (`TestRPCMatrixIsComplete` fails otherwise, without a database). CI runs all of them against a PostGIS
  service with `GOELAND_REQUIRE_DB_TESTS=true`, which turns a missing database into a failure
  (`coretest.TestDatabaseURL`); use that helper in any new database test.
- **S3 blob store tests** (`pkg/blobstore/s3store`, GLD-020) are gated on `GOELAND_TEST_S3_*`
  (`s3storetest.Require`): start a disposable Garage with
  `scripts/garage_test_server.sh start <env-file>` (docker or podman, image pinned by digest, key
  generated for the container and written to the file, never printed), load the file, run, then
  `stop`. Never point them at the developer's own Garage or a shared bucket. With those variables
  set, the scenario and API surface servers use the `s3` backend; CI sets
  `GOELAND_REQUIRE_S3_TESTS=true`.
- **Synthetic demo (GLD-079):** `scripts/demo_seed.sh [-r | -s] [-e <env-file>] [<database>] [fr|en|de]`
  (creates the database if missing, owner from `.env`; `-e` adds Git-ignored demo settings,
  `.env_demo.sample`; `-r` drops a previous demo first, only one carrying the `demo_dataset` marker;
  `-s` serves the existing demo instead) runs `goeland-server demo-seed -profile small|demo -lang fr|en|de` (`GOELAND_DEMO_PROFILE`; `demo` adds
  the background of DEMO_SCRIPT §5, `pkg/demodata/background.go`, about two minutes)
  (`cmd/goeland-server/demo.go`, `pkg/demodata`) writes docs/DEMO_SCRIPT.md into a brand-new
  database through the in-process API, each request as a demo user (tokens drawn per run, never
  a listener). Every value is invented: never sample, copy or anonymize real data into it. Every
  text lives in `texts_<lang>.go` (`TestTextsAreComplete`); `TestDemoSeed` runs it per language in
  a fresh database as the runtime role (`TestDemoSeedBackground` runs profile `demo` capped by
  `Options.BackgroundLimit`), so an API change that breaks the demo fails `make check`.
- `make fmt` — `gofmt -w .` (repo-wide; prefer `gofmt -w` on touched files only).
- `make generate` — lint protos, update buf deps, regenerate Go + ConnectRPC + OpenAPI.
  OpenAPI paths come from the `google.api.http` annotations; when you add an RPC,
  annotate it (see `document.proto`) so it gets a REST binding + OpenAPI entry.
- `make db-status | db-up | db-down` — dbmate against `.env`.
- `make db-new name=add_case` — scaffold a new migration.
- `make front-build` — `bun install && bun run build` in `goeland-front/` to
  produce `dist/`. It is a prerequisite of both `make run` and `make build`
  because `//go:embed all:goeland-front/dist` fails if `dist/` is absent (it is
  gitignored). On a clean checkout, build the frontend before `go build`/`go test`.
  The **Docker image** is self-contained: it builds the frontend in a dedicated `bun`
  stage before the Go build, so `docker build` works from a clean checkout.

Helper scripts live in `scripts/` (all run from the repo root; documented in the
README's Scripts table). Notable ones: `createLocalDBAndUser.sh` (creates the
role/db and enables pgcrypto/pg_trgm/unaccent/postgis as admin so the app role's
`CREATE EXTENSION IF NOT EXISTS` is a privilege-free no-op),
`install_go_protobuf_tools.sh`, `getAppInfo.sh` (sourced by build/release scripts
to read `pkg/version/version.go`), `GoRunWithEnv.sh` / `GoTestWithEnv.sh` /
`execWithEnv.sh` (dotenv-loading wrappers), `get_jwt_token.sh`,
`01_build_image_locally.sh`, `02_tag_new_release_github.sh`. Keep scripts POSIX-
bash, `set -euo pipefail` where practical, and never echo secret values.

## Authentication

Reuses `pkg/authadapter`. `GOELAND_AUTH_MODE`:

- `jwt` (default): non-`pat_` bearer tokens verified locally by `authadapter.JWTVerifier` (HS512,
  expiry required, issuer checked; needs `JWT_SECRET` and `JWT_ISSUER_ID`, at least 16 characters,
  the same values as the auth service; `JWT_AUDIENCE`, when set, must be in the token's `aud`,
  GLD-108; GLD-078 removed the Echo-based checker of
  `go-cloud-k8s-common-libs`); `pat_` tokens introspected against
  `<AUTH_SERVER_URL>/goapi/v1/auth/introspect` (cached ~60s).
- `dev`: accepts `GOELAND_DEV_TOKEN` (required in dev mode) for one user
  (`GOELAND_DEV_USER_ID` / `_EMAIL` / `_NAME`; `GOELAND_DEV_USER_ADMIN=true` bootstraps it as
  administrator).
- `demo` (GLD-085): the public tokens of the demo users (`demodata.PublicSession`), listed by
  `GET /config` for the SPA's user picker; `newApplication` refuses to start unless the database
  holds the `demo_dataset` row `demo-seed` writes (`requireDemoDataset`). Never weaken that guard:
  it is what keeps real data out of a password-less mode.

**Authorization (GLD-048, model GLD-017):** the effective level of a user on a subject is the
most specific grant — personal, then its groups (highest), then the nearest of its units or their
ancestors, then a kind-wide application role (ADMIN covers every kind), then the baseline READ;
a confidential subject (`confidentiality_level` >= 2) gets neither roles nor the baseline
(`core.EffectiveAccessTx`, one SQL query). Where it is checked:

- RPCs addressing a subject: `core.Authorizer.Caller(ctx, scope, id, level)` in the Connect
  adapter (READ for reads, MANAGE for edits and lifecycle, FULL_CONTROL for deletion and grants);
- case-owned entities: `core.EnsureAccessTx` on the case inside their transaction (timeline:
  CONTRIBUTE, lock/withdraw MANAGE; tasks: MANAGE, start/complete by the assignee or CONTRIBUTE,
  content also by its creator with CONTRIBUTE (GLD-099);
  circulations: MANAGE, an answer by the recipient or MANAGE) — `core.EnsureAssigneeOrAccessTx`;
- relationships: `core.LinkSubjectsTx` / `EndRelationshipTx` / unlink require MANAGE on the source
  (CONTRIBUTE to attach a document to a case) and READ on the target; a membership needs MANAGE on
  the group or unit, never one's own subject, and its RPCs (`LinkSubjects`, `EndRelationship`,
  `UnlinkSubjects`) also require `goeland:admin` (GLD-090: org units and groups are administered
  by administrators only, `core.requireMembershipAdmin`).

Every new subject gets its creator's FULL_CONTROL and its owning unit's MANAGE
(`core.InsertRecordMetadataTx`); a document deposited from a case copies the case's grants and
confidentiality once (`core.CopyGrantsTx`), and attaching an existing document copies nothing.
New RPCs must add their check, and their class in `rpcMatrix` (GLD-107).

**Access log (GLD-033, GLD-089):** the detail read of a subject goes through
`core.Authorizer.AuditedRead` (not `Caller`): whatever the confidentiality, it writes an
`access_audit_event` (READ, GRANTED or DENIED) before answering and fails the read when it cannot.
A case's timeline is logged the same way, the governed download records DOWNLOAD with the version
served (`core.RequireAuditedTx` / `core.RecordGrantedAccessTx`), a case export EXPORT (GLD-029),
and `Authorizer.Require` records a change refused in the adapter (need above READ) as
WRITE_DENIED. A repeated access within `core.AccessLogWindow` (15 min; exports excepted) is
recorded once; refusals inside a domain transaction roll back with it and are not logged. Lists,
searches and secondary reads are not logged; READ_SENSITIVE is the former action, kept in the
history. `ListAccessAuditEvents` (`GET /api/access-audit-events`) needs `goeland:admin` for the
whole log, or READ on its `subject_id` (the « Consultations » card of every detail page, open to
every reader as in the legacy Goéland), and shows a label only for a readable subject. A new
primary read of a subject uses `AuditedRead`.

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
configured source's origin only (`mapTileOrigins` in `headers.go`): a new source changes both.

**Global search (GLD-064):** `CoreService.SearchSubjects` (`GET /api/subjects:search`) searches
`subject_ref` itself (label + business reference, kept current by `core.UpdateSubjectLabelTx`), so a
new kind is searchable without code; `idx_subject_ref_search` (migration `0032`) indexes it per kind
and `core.subjectSearchVectorSQL` must stay identical to its expression. Every text search matches the
start of each word through `core.PrefixTSQuery` / `core.TextMatchSQL` (`@text_query`): use them in a
new search instead of `plainto_tsquery`. The SPA field is `components/GlobalSearch.vue`; the results
page shows one tab per kind holding that kind's list.

**List filters (GLD-074):** the case, document, actor and thing lists are components
(`components/<kind>/<Kind>SearchList.vue`) shared by the module page and the `/search` tabs. They run
on `usePagedSearch`, which keeps the filters in the URL (`utils/routeFilters.ts`, text as `q`, each
search a history entry), and lay out their filters in `SearchFilterCard` (secondary ones behind
« Plus de filtres »). Every list filters on the creation day and creator (`core.RecordFilter`,
`RecordFilterFields.vue`; `created_by` is indexed, migration `0033`), cases also on their opening day
and documents on their official date (`core.DateRange`, days in Europe/Zurich). A new list reuses them.
With `my_activity` (GLD-088, « Mon tableau de bord » at `/home`) a list keeps what the caller changed
(audit) or consulted (access log): `RecordFilter.ActivityOf` is set by the adapter from the caller
(`MyActivityRequest`, default order `my_activity desc`, `core.MyActivitySortField`), and the response
carries each row's dates (`Authorizer.MyActivity`); the SPA list takes the `my-activity` prop.

**Transactional outbox (GLD-028):** `core.InsertAuditEventTx` also writes an `outbox_event` (one per
audit event, same transaction, reference-only payload, `pg_notify` on `core.OutboxChannel`), so a new
mutation announces itself as long as it writes its audit — never insert into `audit_event` another
way. `core.OutboxWorker` (started by `serve` on every replica, built in `cmd/goeland-server/outbox.go`)
delivers to the registered `core.OutboxConsumer`s at least once and in no guaranteed order: a consumer
reads the current state of `SubjectID` and must be idempotent. Failures retry with a growing delay and
are given up after `core.OutboxMaxAttempts`; administrators see and replay them (Administration ›
Outbox, `GetOutboxStatus` / `ReplayOutboxEvents`). New consumers (search indexer, notifiers, a
NATS/Kafka bridge) register in `buildOutboxWorker`.

**Agent endpoint (GLD-097):** `cmd/goeland-server/mcp.go` serves the Model Context Protocol at
`/mcp/{user}` (official Go SDK, stateless JSON) when `GOELAND_MCP_ENABLED=true`, which `loadConfig`
refuses outside demo mode: an agent never reaches real data. Its tools (`mcp_tools.go`) call the
REST API in-process with the demo user's token (no SQL, no business rule) and compact the answers
for an agent. Every such request carries `core.WithAgentOrigin`, which no HTTP client can set:
`core.InsertAuditEventTx` adds `"via": "MCP"` to the audit metadata, the timeline marks the entry
(`metadata.origin = AGENT`, chip in the SPA), refuses an agent's change to a person's draft and
keeps validating and locking to a person. The proposal tools (`propose_task`, `propose_link`,
`propose_circulation_answer`, GLD-030) record the client the agent connected with (`mcpClient`:
initialize parameters, else its User-Agent; `core.WithAgentClient`). A new tool reuses the API and
stays read-only, writes drafts or makes proposals a person decides; `TestDemoSeed` drives the
endpoint (`checkMCP`, `checkMCPProposals`).

**Metrics (GLD-010):** `cmd/goeland-server/metrics.go` serves Prometheus metrics on their own
listener (`GOELAND_METRICS_ADDRESS`, off when empty, never the public port). Requests are labelled
by RPC (`restRoute.procedure`, REST and Connect alike) or mux pattern — never a URL, id or user;
the middleware wraps the mux directly (it reads `request.Pattern`) and keeps the path read before
serving (the transcoder rewrites it). Backlogs (outbox, case exports) are read at scrape time. A
new metric keeps bounded labels. Traces (`cmd/goeland-server/tracing.go`) are off unless an OTLP
endpoint is set (`OTEL_EXPORTER_OTLP_ENDPOINT`): the request span is renamed by the metrics
middleware after the RPC, SQL queries are child spans (statement only, never arguments), and the
`traceLogHandler` adds `trace_id` to logs written with a context (`log.InfoContext`). Spans never
carry a URL, a query string or a request body.

**Filtering (GLD-049):** a search or list returns only what the caller may read, inside the SQL
query so pagination and totals stay exact: the adapter resolves `core.Viewer` (user id plus its
groups, units and their ancestors) with `Authorizer.Reader` / `ViewerOf`, the filter carries it,
and the query adds `core.ReadableSQL(idExpr, rmAlias)` with `viewer.AddTo(args)` (a zero Viewer
sees public subjects only). Relationship lists drop edges whose other end is unreadable; the label
of another subject shown inside an answer (a cited document, an org unit's ancestors and children)
is blanked or left out through `core.Authorizer.Unreadable` (GLD-070). A
timeline entry's visibility needs READ (participants), CONTRIBUTE (internal) or MANAGE
(restricted) on the case, except for its author, to read or to write. Document bytes are
downloaded through `GET /api/documents/{id}/content[?versionId=]` (READ on the document), and the
automatic reuse of identical content only picks a document the caller may read. New lists must
apply the predicate.

**Default access per case type (GLD-050):** `case_type.default_confidentiality_level` is a minimum
for new cases and `case_type_default_grant` a template (users, groups, units, `CREATOR_UNITS`)
copied once by `core.ApplyDefaultGrantsTx` in the case creation transaction (highest level kept
per grantee; archived groups and dissolved units skipped); `SetCaseTypeDefaultGrants` replaces a
template and logs it in `reference_change`. Existing cases never follow a template change.

**Strict JSON (GLD-050, GLD-065):** request bodies with an unknown field answer 400 on both surfaces
(REST routes with path parameters too: the strict REST codec reports its errors as INVALID_ARGUMENT): every
module adds `core.StrictJSONOption()` to its Connect handler options and every transcoder is built
with `vanguard.WithCodec(core.NewStrictJSONCodec)` (the bundle in `server.go` too). Keep both when
adding a module; the SPA must send only fields of the request message.

**Application roles (GLD-047):** administrators are decided in Goéland, never by the token.
`core.RecordingVerifier` strips `goeland:admin` from what the token says and adds it back for a
holder of the ADMIN role (`app_role` / `app_user_role`, cached 30 s, forgotten at once on a change
made through the core service). `GOELAND_BOOTSTRAP_ADMINS` lists user ids granted ADMIN on their
next request (`system:bootstrap`); the last administrator cannot be revoked. Grants and
revocations need a reason and are audited on the user's USER subject (`USER_ROLE_GRANTED` /
`USER_ROLE_REVOKED`); a revocation keeps the row as history. The same mechanism gives
`goeland:records` to a holder of RECORDS_MANAGER (GLD-032, `core.roleScopes`); a token claiming it
is ignored. `goeland:admin` satisfies every scope check, so administrators pass records checks too.

**Reference data administration (GLD-040):** each domain administers its catalogue with
`Create*` / `Update*` RPCs that require `goeland:admin` (case types, relationship types,
organization categories, document types). Codes are immutable, entries are never deleted
(deactivate them), and every change is logged in `reference_change` (catalogues are not
subjects, so not in `audit_event`) through `core.MutateReference` in the same transaction.

**Internal users (GLD-025):** `server.go` wraps the verifier in `core.RecordingVerifier`, so
every verified caller is recorded in `app_user` (a USER subject; created on first sight,
`USER_PROFILE_UPDATED` on change, otherwise at most one `last_seen_at` write per 15 min;
best effort, never fails authentication). Governance/audit keep storing the operator id;
the SPA resolves ids to names through `BatchGetUsers` (`stores/users.ts`, `UserLabel.vue`)
and reads the caller, its effective scopes, roles and admin flag from `GetCurrentUser` (`GET /api/me`).
An administrator may pre-register an employee before their first sign-in (`RegisterUser`, GLD-093:
the directory's numeric id, `first_seen_at` NULL until the first sign-in completes the user, migration
`0043`) and manages a user's units, groups and roles on `/admin/users/:id`; the identity itself stays
the directory's (the next sign-in overwrites the name and e-mail).

Scopes: `goeland:read` (read RPCs), `goeland:write` (mutations). Env vars are
`GOELAND_*`; DB vars are `DB_*` / `DATABASE_URL`.

### Operator vs domain ACTOR — do not conflate

Two distinct identities; keep them separate:

- **Operator** = the authenticated system user (employee) performing a mutation.
  ALWAYS derived server-side via `core.OperatorID(user)` — never from the request
  (requests carry no `actor_user_id`; the field was removed to prevent forgery).
  Recorded in `audit_event.actor_user_id`, `record_metadata.created_by`/`owner_user_id`,
  `subject_relationship.created_by`.
- **Domain ACTOR** = an external person/organization (subject kind `ACTOR`), e.g. a
  document's author. Never authenticated; managed by `ActorService` (`pkg/actor`) and
  recorded as an `ACTOR` subject linked by a typed relationship
  (`DOCUMENT_AUTHORED_BY_ACTOR`, `CASE_HAS_ACTOR_REQUESTER`, ...). Authors go here —
  never through the operator identity.

## API routing — two surfaces (REST + RPC)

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
RetentionService: `/api/retention-policies` (+ `/{code}`), `/api/cases/{case_id}/retention`,
`/api/cases/{case_id}/retention-hold` (+ `/release`), `/api/retentions/due`,
`/api/case-types/{case_type_code}/apply-retention`, `/api/disposition-bordereaux` (+ `/{id}`, `/execute`,
`/simulate`, `/cancel`), `/api/disposition-items/mine`, `/api/disposition-items/{id}/decide`;
PortalService: `/api/portal/me`, `/api/portal/requests` (+ `/{case_id}`, `/{case_id}/answers`), plus
the plain `POST /api/portal/uploads` and `GET /api/portal/documents/{version_id}/content`;
PortalStaffService: `/api/cases/{case_id}/requester-shares`, `/api/portal-accounts` (+ `/{id}/disable`),
`/api/actors/{actor_id}/portal-accounts`;
TimelineService: `/api/cases/{case_id}/timeline`, `/api/timeline-entries/{id}` with
`/validate`, `/lock`, `/withdraw` and `/documents[/{document_id}]`).

## Frontend (embedded SPA)

`cmd/goeland-server/goeland-front` is a **Vue 3 + Vuetify 4** SPA (Vite, bun,
Pinia, vue-router, vue-i18n; fr-CH default, de-CH, en: every key in every locale, checked by
`utils/__tests__/locales.test.ts`). `make front-build` produces
`dist/`, which the server embeds with `//go:embed all:goeland-front/dist` (`all:` keeps the
chunks whose names start with `_`, such as Vite's `_plugin-vue_export-helper`) and serves
at `/` with an SPA fallback to `index.html` (client-side routing). `dist/` is a
**gitignored build artifact** — never hand-edit it; edit `src/` and rebuild.

- **API layer:** plain REST `fetch` against the Vanguard `/api/...` bindings — **no**
  connect-es at runtime. Types are hand-maintained in `src/api/types.ts`; `src/api/typesContract.ts`
  checks them at compile time against the proto3-JSON types `buf generate` writes into
  `src/api/gen/` (GLD-072, never hand-edited, type-only): a field renamed or retyped or an enum
  value added in a proto fails `bun run type-check` until the SPA follows. A new exported type
  gets a contract line (or an `UNCHECKED_TYPES` reason). Mind the proto3-JSON quirks: `int64`
  fields serialize as **strings** (e.g. `fileSizeBytes:"38"`), enums as string names,
  timestamps as RFC3339, `Struct` as `JsonObject`.
- **Auth (dynamic):** the SPA calls `GET /config` → `{authMode, authBaseUrl}` and
  branches — `dev` uses a manual static token; `jwt` silently mints from
  `${authBaseUrl}/auth/token` (SSO cookie) and re-mints at ~80% of token lifetime.
  The token is held **in memory only** and mirrored into the fetch client.
- **Upload is metadata-first (out-of-proto).** The `DocumentService` proto contract
  deliberately has **no upload RPC**. Binary bytes go through two plain-HTTP endpoints
  that **bypass the Connect interceptor** and carry their own bearer + scope check
  (`httpAuthMiddleware`): `POST /api/documents/upload` (multipart, field `file`,
  `goeland:write`) calls `document.Service.IngestContent`, which stores the bytes via
  the configured `blobstore.Store` (`pkg/blobstore/filestore` today), computes SHA-256/size
  server-side and registers a globally
  deduplicated `content_blob` (identical content → existing blob, new bytes removed); it
  returns a `contentBlobId` that the SPA passes to `CreateDocument` / `AddDocumentVersion`
  (so validation/governance/audit still flow through the proto path). Never accept a
  client-supplied digest as content identity: automatic document reuse keys on the
  server-registered blob. Bytes never attached are destroyed after
  `GOELAND_ORPHAN_UPLOAD_TTL_HOURS` (default 24) by `document.OrphanCollector` (GLD-045, run by
  `serve`); a new version locks its blob `FOR SHARE` (`lockBlobForVersion`) so the collector skips
  it, and a destroyed blob is refused: keep that lock in any new code attaching a blob. It also
  refuses (as not found) a blob its operator neither uploaded (`content_upload`, one row per
  uploader, written with the blob, migration `0047`) nor may read in a live document (GLD-104):
  a blob id alone never gives content. The upload body is read as a stream
  (`uploadPart`, never `r.FormFile`): the image has no temporary directory.
  `VerifyDocumentContent` (GLD-021, `pkg/document/verification.go`) rereads a version's bytes
  through the `blobstore.Store`, sets or clears `content_blob.verified_at` and audits the outcome on
  the document; a new store implementation must stream `Get` so this never loads a file in memory.
  `GOELAND_BLOB_STORE` picks the backend (`file` default, `s3`: `pkg/blobstore/s3store`, GLD-020,
  built in `cmd/goeland-server/blobstore.go`); the `s3` backend sits in a `blobstore.Chain` in front
  of the filestore, so `internal://` bytes stored before the move stay readable. A store owns its
  reference scheme and answers `ErrInvalidRef` for any other: the chain routes on it.
  `GET /api/documents/{id}/content[?versionId=]` (`goeland:read` + READ on the document) streams a version's bytes back (GLD-049).
- **Document model (spec v2):** `document` (logical object) → `document_version`
  (append-only; `document.current_version_id` is explicit; final/record versions are
  immutable and versions are never deleted — DB trigger) → `content_blob` (unique SHA-256).
- Config: `GOELAND_DOCUMENT_PATH` (blob dir, default `./go_documents`, gitignored)
  and `GOELAND_MAX_UPLOAD_BYTES` (default 100 MiB).

When you add or change an RPC the SPA uses, update `src/api/types.ts` and the
relevant `src/api/*` client + component, then `bun run type-check && bun run lint && bun run test`
(Vitest unit tests of the pure modules live in `src/utils/__tests__/`).

## Generated code and protobuf

- `proto/` is the source of truth. Never hand-edit `gen/`, `api/openapi/` or the SPA's `src/api/gen/`.
- After changing protos, run `make generate` then `make lint`.
- `make generate` may change `buf.lock`, `gen/` and `api/openapi/` — review and
  commit intended generated changes together.
- Requires `buf` (1.70.0, like CI); `protoc-gen-go` and `protoc-gen-connect-go` run as
  `go.mod` tools (`go tool …`) and the remote OpenAPI plugin is pinned by version in
  `buf.gen.yaml`, so the output is reproducible: `make generated-check` (in `release-check`)
  fails when the committed `gen/` or `api/openapi/` differ from a fresh generation (GLD-008).
- protovalidate's `ignore` enum in the pinned buf schema is
  **`IGNORE_IF_ZERO_VALUE`** (not `IGNORE_IF_UNPOPULATED`). It is used on
  `RecordMetadata.subject_id` so that message doubles as an input (initial
  governance, server-assigned id) without tripping the `uuid` rule. Request
  validation runs via `connectvalidate.NewInterceptor()`; responses are not
  validated.

## Keeping layers in sync

The proto generates client/server types only. These layers are **not**
generated and must be updated by hand when the contract changes:

- DB schema: `pkg/core/module/db/migrations/*.sql` (add a new migration; never
  rewrite an applied one).
- Raw SQL + column projections: `pkg/<domain>/sql.go` (the `db.`-prefixed
  projections; see the INSERT-alias note below).
- Domain model: `pkg/<domain>/model.go` — the `db:"..."` tags drive pgx named
  scanning (`RowTo*ByNameLax`). Nullable columns use pointer fields.
- Mappers: `pkg/<domain>/mappers.go` (domain ↔ proto).
- Business rules/normalization: `pkg/<domain>/service.go`.
- Wire adapters: `pkg/<domain>/connect_server.go`.

### Checklist: adding a field to Document (or similar)

1. Edit `proto/goeland/v1/document.proto` (message + validation).
2. `make generate` + `make lint`.
3. Add a new migration under `pkg/core/module/db/migrations/`.
4. Update the column projection + affected DML in `pkg/document/sql.go`.
5. Add the field + `db` tag to the struct in `pkg/document/model.go`
   (and to `CreateInput`/`UpdateInput` if user-supplied).
6. Update `DomainToProto` (and any input parsing) in `mappers.go`.
7. Update normalization/defaults in `service.go`.
8. Wire it in `connect_server.go`.
9. Add/adjust tests; run `go test ./pkg/... -count=1` then `make lint`.

Named scanning means you usually do **not** touch individual `Scan(...)` calls —
only the struct + SQL projection.

## SQL conventions (learned the hard way)

- Column projections are `d.`/table-alias-prefixed so they can be shared between
  single-table queries and JOINs. Because of this, **`INSERT` statements must
  alias the target** (`INSERT INTO document AS d (...) ... RETURNING <d.cols>`),
  otherwise `RETURNING d.col` fails with `missing FROM-clause entry for table "d"`.
- Non-destructive by rule: never physically delete domain records — use
  `record_metadata.deleted_at` / soft-delete relationships. Every mutation must
  write an `audit_event` (in the same transaction as the mutation). An `*_UPDATED` event records
  the fields that changed, before and after (`core.ChangedStates` over the domain's full state,
  GLD-105); a new editable field gets a key in that state (`coretest.AssertStateCovers` fails
  otherwise). An edit of a subject's fields goes through `core.EnsureEditableTx` (GLD-106): it
  increases `record_metadata.version` and, given the request's `expected_version`, refuses a stale
  edit with `core.ErrStaleVersion` (ABORTED, 409); the SPA edits with `useConcurrentEdit`.
- Relationships are typed and validated: source/target kinds must match the
  `relationship_type` (checked by `core.LinkSubjectsTx` and, for writers that bypass it such as
  the legacy import, by the `trg_subject_relationship_kinds` trigger, GLD-060); a partial unique index allows one *open* edge (not unlinked,
  no `valid_to`) per (source, target, type). Two distinct operations: `EndRelationship`
  sets `valid_to` (the relationship ended; kept as history, `RELATIONSHIP_ENDED`) and
  `UnlinkSubjects` soft-deletes a mistaken edge (`RELATIONSHIP_UNLINKED`).
- `document.search_vector` is a Postgres **`GENERATED ALWAYS AS (...) STORED`**
  column — the app must NOT insert/scan it; Postgres computes it on every
  write. It is accent-folded via `immutable_unaccent()` (migration 0005), an
  IMMUTABLE wrapper around `unaccent()` (the raw `unaccent()` is only STABLE and
  cannot be used in a generated column/index). `searchDocumentsSQL` folds the
  query term through the same wrapper so search is accent-insensitive.

## Database migrations

- All migration SQL lives in **one** place: `pkg/core/module/db/migrations/`,
  embedded in the core module and applied at startup via `coremodule.Migrate`
  under a PG advisory lock keyed to `'go-cloud-k8s-poc-2026:migrations'`.
- **The core module owns the full schema bootstrap** (core *and* document
  tables + seed) because document tables have foreign keys into core tables.
  The document module has no migrations. As the POC grows this can be split.
- dbmate and the embedded migrator share the same `schema_migrations` version
  keys (`0001`…, the prefix before the first `_`), so the two paths are
  interchangeable. `make db-up` is optional; the server self-migrates.
- Zero-padded sequential names with `-- migrate:up` / `-- migrate:down`.
  Wrap PL/pgSQL (functions/triggers) in `-- migrate:statementbegin/end`.
- Never rewrite an applied migration — add a new one.
- `make db-down` rolls back the latest migration; the `0004` seed-down `DELETE`
  will fail if documents still reference a `document_type`, so a clean rollback
  assumes no domain data — expected for a reset, not a bug.
- Requires PostGIS, pgcrypto, pg_trgm, unaccent available on the server.
- **Two roles (GLD-046):** in production the schema owner runs `goeland-server migrate`
  (migrations, then `coremodule.GrantRuntimeRole` for `GOELAND_DB_APP_ROLE`) and the server runs
  with `GOELAND_DB_MIGRATE=verify` as a role limited to rows: `SELECT, INSERT, UPDATE` everywhere
  but the logs of `coremodule.RuntimeAppendOnlyTables` (read and insert only, GLD-105),
  `DELETE` only on `coremodule.RuntimeDeletableTables`. A new `DELETE FROM` in the application
  code must be added to that list (`TestRuntimeDeletesAreGranted` scans the sources); the
  end-to-end tests run their servers as such a role (`coretest.RuntimeRoleURL`), so a statement
  the runtime role may not run fails there. `auto` (default) migrates at startup for local work.
- **Never** run migrations or a migrating server startup against an unknown,
  shared, staging, or production database without explicit approval and verified
  config.

## Module & bundle architecture

Each `pkg/<domain>/module` is an importable Go package with two modes:

- **Standalone**: `RegisterRoutes(mux)` builds a transcoder for that module.
- **Bundle** (what `cmd/goeland-server` does): collect `VanguardServices()` from
  every module, build **one** shared `vanguard.NewTranscoder`, mount per service
  name. Modules share one `*pgxpool.Pool`, `TokenVerifier`, and `*slog.Logger`.

Rules:

- `New` validates deps at construction (`Pool`, `Verifier` required; the document
  module also requires `CoreService`; a nil `Logger` falls back to `slog.Default`).
- The interceptor chain (timeout → auth → protovalidate) is assembled once in
  `connectOption()`. Do not duplicate or reorder it.
- The document domain composes atomic transactions using the exported core
  helpers in `pkg/core/tx.go` (`InsertSubjectRefTx`, `InsertRecordMetadataTx`,
  `InsertAuditEventTx`, `LinkSubjectsTx`, …) so identity + governance + entity +
  audit are created in one tx.
- Dependency flow is one-way: `cmd` → `pkg`. Never import `cmd` from `pkg`.

## Code quality rules (SonarQube parity)

SonarCloud analyses `main` (settings in `.sonarcloud.properties`). Its recurring findings are
enforced locally so they fail `make check` instead of reappearing on the dashboard:

- **Cognitive complexity <= 15** for production Go functions (`make cognitive-check`,
  `gocognit` pinned as a `go.mod` tool) and for SPA functions (`sonarjs/cognitive-complexity`).
  Split long functions into named helpers rather than raising the threshold.
- **Accessible SPA markup:** every `<th>` has `scope="col"` (or `scope="row"`); a clickable
  element or table row also has `tabindex="0"` and `@keydown.enter` (ESLint
  `vuejs-accessibility/*` + a clickable-`<tr>` rule). No deprecated CSS keywords
  (e.g. use `overflow-wrap: anywhere`, not `word-break: break-word`).
- **No implicit object stringification:** never `String(v)` on `unknown`; narrow the type first.
- **Shell scripts:** errors go to stderr (`>&2`), positional parameters are copied into named
  `local` variables in functions, repeated literals become a function or variable, and
  credentials are never sent over plain HTTP except to the loopback interface.
- **Trivy suppressions** (`.trivyignore`) document why the advisory does not apply (with the
  `govulncheck` evidence) and carry an `exp:YYYY-MM-DD` date so they lapse and get re-reviewed.
- **CI actions:** third-party actions are pinned by commit SHA (a mutable tag of an outside
  maintainer is a supply-chain risk); GitHub's own actions (`actions/*`, `github/*`) may use
  their major tag, since they come from the platform that runs the workflow (decided
  2026-09-30). Downloaded tools are verified by checksum (e.g. `bufbuild/buf-action` with
  `checksum`), never `go install tool@version` in a workflow. Container images (Dockerfile, CI
  services, k8s manifests) are pinned by digest (GLD-059); `make build-inputs-check` enforces both
  pins and a Go builder image at least at the `go.mod` version.
- **Contexts:** never replace an available `ctx` by `context.Background()`; to outlive a
  cancelled context keep its values with `context.WithoutCancel(ctx)`.
- A genuine false positive is fixed at the source (`.sonarcloud.properties`) or, for one line,
  annotated `// NOSONAR <rule>` with a one-line justification — never silenced without a reason.

## Testing & change discipline

- Keep changes scoped; follow existing package boundaries and patterns.
- Add/update tests for behavioral changes; prefer focused `go test ./path/...`.
  Pure unit tests cover pagination, kind validation, the migration parser, and
  authadapter. DB-touching behavior is covered by the env-gated integration tests in
  `pkg/integration` (see Commands) — extend those (or add a sibling package following
  the same pattern) when you touch SQL, migrations, or transaction invariants.
- Run `make lint` for Go or protobuf changes, and `make check` before handoff.
- Do not hand-edit generated files to make tests pass.
- Do not revert unrelated work in a dirty worktree.

## Design rules (from the domain spec §17 — keep honouring them)

Explicit domain model (no generic EAV); JSONB only for secondary data; critical
fields as typed columns; non-destructive deletes; every mutation audited; every
relationship typed and validated; boring, explicit, testable API; prefer clear
domain names over technical abstractions.

## Guiding principle — the spec is a floor, not a ceiling

The spec (active v2, `requirements/goeland_poc_domain_model_agent_v2.md`) is a starting
point, not a maximum. Several features intentionally go **beyond** it (typed proto
API, richer GED document, accent-insensitive search — see
`requirements/IMPLEMENTATION_STATUS.md` §3 "Decided enhancements 🚀").

- **Do not regress** capability or degrade UX just because something is "not in the
  spec". If you're tempted to remove/simplify a feature that isn't in the spec,
  check §3 first — if it's a decided enhancement, keep it.
- The bar is **the best user experience, never at the expense of security,
  readability, or maintainability.** When a spec item conflicts with that bar,
  reconcile it explicitly (record it in IMPLEMENTATION_STATUS.md §3) rather than
  silently dropping to the lesser option.
- When you add a betterment beyond the spec, record it under §3 with a 🚀 and a
  one-line rationale so the next agent knows it is deliberate.
