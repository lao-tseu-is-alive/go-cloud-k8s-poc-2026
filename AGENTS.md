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
tags · bundleable `internal/<domain>/module` pattern · embedded dbmate migrations ·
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
**order and task state** live only in `docs/ROADMAP.md` (`GLD-NNN` task IDs; closed tasks in
`docs/ROADMAP_ARCHIVE.md`): update it whenever a task starts, completes, changes scope or order.

**Find your way with the atlas:** [`docs/atlas.md`](docs/atlas.md) gives every file of the
repository one line saying what it is responsible for. Search it first (`grep -i <topic>
docs/atlas.md`) to find which file owns a behavior, its test and its migration, instead of
walking the tree; it is exact, `make atlas-check` failing on a missing, stale or duplicated
entry. Add, remove or rename a file → change its atlas line in the same change, and keep the
description true when the file's role changes (the check sees paths, not meaning).


## Where the detail lives (read before changing)

This file keeps the rules, the commands and the conventions. The detail moved to one page per
subject, listed in [`docs/README.md`](docs/README.md) (GLD-109); read the page of what you touch
before changing it, and keep it true in the same change:

| Before touching | Read |
| --- | --- |
| a domain (`internal/<domain>`), a list, a search, a relationship panel, the legacy import | [`docs/DOMAINS.md`](docs/DOMAINS.md) |
| authentication, rights, the access log, read filtering, roles, internal users | [`docs/SECURITY_MODEL.md`](docs/SECURITY_MODEL.md) |
| an RPC, a REST route, the transcoder | [`docs/API.md`](docs/API.md) |
| the letter templates (`internal/lettertemplate`, `internal/platform/ooxml`) | [`docs/DOMAINS.md`](docs/DOMAINS.md), [`docs/PRODUCTION_READINESS.md`](docs/PRODUCTION_READINESS.md) §12 (PDF) |
| the SPA (`cmd/goeland-server/goeland-front`), the upload, the blob stores | [`docs/FRONTEND.md`](docs/FRONTEND.md) |
| the outbox, the MCP endpoint, metrics and traces, the core data model | [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) |
| local setup, migrations list, make targets, CI, scripts | [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) |
| the demo, its languages, its server, the agent in it | [`docs/DEMO.md`](docs/DEMO.md), [`docs/DEMO_SCRIPT.md`](docs/DEMO_SCRIPT.md) |
| retention, transfer, elimination | [`docs/RETENTION.md`](docs/RETENTION.md) |
| deployment, secrets, TLS, the two database roles | [`docs/PRODUCTION_READINESS.md`](docs/PRODUCTION_READINESS.md) |
| the legacy data | [`docs/IMPORT_MAPPING.md`](docs/IMPORT_MAPPING.md) |

## Rules for new code (summary of the subject pages)

- **Domains:** a new domain is a first-class subject reusing the core primitives; keep the import
  order (casefile → proposal → circulation → task → timeline → core, casefile → retention → core,
  portal → casefile, lettertemplate → casefile/guard, document; never the reverse); contact rules change in `internal/actor/contacts.go` and
  `utils/contactRules.ts` together; never set `goeland.disposal` outside the elimination; a citizen
  never reaches an employee RPC with a filter (`internal/portal`).
- **Lists and searches:** use `sqlkit.CappedPageSQL` + `core.MetadataLateralSQL` and index the sort key;
  sort through a `sqlkit.SortField` whitelist; text search through `sqlkit.PrefixTSQuery` /
  `sqlkit.TextMatchSQL`; reuse `core.RecordFilter` and `RecordFilterFields.vue`; a new relationship
  type names its role.
- **Rights:** a new RPC adds its check and its class in `rpcMatrix` (GLD-107); a new primary read
  uses `Authorizer.AuditedRead`; a new list applies `rights.ReadableSQL`; a new module keeps
  `rpckit.StrictJSONOption()` and the strict codec; never weaken the demo-mode guard
  (`demodata.RequireDataset`); administrators are decided in Goéland, never by the token.
- **Events and side services:** never insert into `audit_event` other than through
  `core.InsertAuditEventTx`; an outbox consumer is idempotent and registers in `buildOutboxWorker`;
  an MCP tool calls the REST API and stays read-only, writes drafts or makes proposals; metrics keep
  bounded labels and spans never carry a URL, a query string or a body.
- **Frontend and content:** update `src/api/types.ts` and `typesContract.ts` with the RPC; never
  accept a client digest as content identity; keep the `FOR SHARE` lock when attaching a blob; a
  blob store streams `Get`; a new map source changes the CSP too.

## Key paths

```text
proto/goeland/v1/            core.proto, document.proto, actor.proto, case.proto, thing.proto, timeline.proto, orgunit.proto, task.proto, circulation.proto, access.proto, export.proto, retention.proto, proposal.proto, portal.proto, notification.proto, lettertemplate.proto  (API contract, source of truth)
gen/goeland/v1/              generated Go + ConnectRPC          (never hand-edit)
api/openapi/                 generated OpenAPI (goeland.swagger.yaml, from google.api.http; never hand-edit)
internal/version/                 build/version metadata
internal/authadapter/             JWT + PAT + dev token verification (tokens of go-cloud-k8s-auth)
internal/rights/                  evaluation of rights (GLD-117): levels, effective access, Viewer/ReadableSQL, Authorizer,
                             scopes and OperatorID, access log, default grants; a rank below core, never imports core
internal/core/                    transversal domain
  ├── tx.go                  exported tx-scoped helpers reused by sibling domains
  ├── module/                bundleable module + OWNS the full schema bootstrap
  │   └── db/migrations/     0001..0052 (dbmate format)
internal/document/                document domain (reuses core primitives)
  └── module/                bundleable module (NO migrations; core owns schema)
internal/blobstore/               content-bytes contract (Put/Get/Delete, spec v2 §23), domain-neutral; Chain
  ├── filestore/             local-filesystem implementation (internal:// refs)
  ├── s3store/               S3-compatible implementation, tested on Garage (s3:// refs, GLD-020)
  └── blobstoretest/         conformance suite every implementation must pass
internal/actor/                   actor domain: persons & organizations (reuses core primitives)
  └── module/                bundleable module (NO migrations; core owns schema)
internal/casefile/                case (affaire) domain: types, status lifecycle (reuses core primitives)
  ├── guard/                 EnsureOpenCaseTx, the closed-case rule the lower domains apply (guard rank, GLD-117)
  └── module/                bundleable module (NO migrations; core owns schema)
internal/thing/                   thing (objet) domain: parcels, buildings, LV95 PostGIS geometry
  └── module/                bundleable module (NO migrations; core owns schema)
internal/orgunit/                 organizational units (ORG_UNIT subjects in one tree, dissolution)
  └── module/                bundleable module (NO migrations; core owns schema)
internal/access/                  grants and security groups (AccessService; the effective level is internal/rights)
  └── module/                bundleable module (NO migrations; core owns schema)
internal/caseexport/              case export jobs: ZIP archive builder, worker, expiry (CaseExportService)
  └── module/                bundleable module (NO migrations; core owns schema) + worker
internal/lettertemplate/          letter templates (GLD-119): Word letters with fields, versions, letters produced on a case
  └── module/                bundleable module (NO migrations; core owns schema) + letter and PDF routes
internal/retention/               retention of closed cases: policies, snapshot at closing, holds, due list (RetentionService)
  └── module/                bundleable module (NO migrations; core owns schema)
internal/circulation/             case circulations (recipients by step, answers in the timeline)
  └── module/                bundleable module (NO migrations; core owns schema)
internal/aiaction/                the ai_action records of the AI proposals (guard rank, GLD-117): insert, decide, trace, expire
internal/proposal/                AI proposals decided by a person (ai_action; accept runs the domain helpers)
  └── module/                bundleable module (NO migrations; core owns schema)
internal/notification/            notifications (GLD-102): outbox consumer → notification rows, SMTP sender, NotificationService
  └── module/                bundleable module (NO migrations; core owns schema) + sender loop
internal/portal/                  citizen view: requests, shares with the requester, answers, portal accounts
  └── module/                bundleable module (NO migrations; core owns schema)
internal/task/                    case tasks (assignment history, lifecycle, "my tasks")
  └── module/                bundleable module (NO migrations; core owns schema)
internal/timeline/                case timeline (suivis): entries, corrections, cited documents
  └── module/                bundleable module (NO migrations; core owns schema)
internal/demodata/                synthetic demo generator (GLD-079): catalogue, org chart, demo users, hero cases, through the API;
                             the demo marker and story clock
internal/mcpserver/          MCP endpoint of the demo (GLD-097): tools calling the REST API in-process as a demo user
internal/integration/             env-gated DB integration tests (every domain, rights, read filter, migrations)
internal/app/                the server application (GLD-115): pool → migrate → wire the modules → one shared
                             transcoder; the commands Serve, Migrate, DemoSeed, Notify; the end-to-end tests
  ├── server.go              routes; the out-of-proto routes are mounted by their modules (document,
  │                          portal, caseexport and lettertemplate `MountHTTP`, GLD-115); serves the SPA it is given
  ├── frontend_config.go     GET /config for the SPA
  ├── notify_cmd.go          `goeland-server notify [-watch]`: the mail sender run apart (GLD-112, GLD-114)
  └── config.go              server configuration by subject (HTTP, DB, Auth, Storage, …), e.g.
                             GOELAND_DOCUMENT_PATH, GOELAND_MAX_UPLOAD_BYTES
cmd/goeland-server/          the command line only (main.go) and the SPA embed, handed to internal/app
  └── goeland-front/         Vue 3 + Vuetify 4 SPA (bun/Vite); dist/ is //go:embed'd (gitignored)
cmd/doccheck/                documentation checker (GoDoc coverage + exact atlas inventory + links)
cmd/goeland-import-orgunits/ optional import of the legacy org unit tree from a read-only replica (structure only)
cmd/goeland-import/          one-shot legacy data import (internal/legacyimport) into a brand-new local database
internal/platform/           foundation, no domain (GLD-114..117): envconf (settings readers), dbrun (pool, DB wait,
                             verified transport), observability (probes, process metrics, traces), httpserver
                             (middlewares, security headers, SPA, bearer check, REST routes, request metrics and span,
                             in-process transport), requestid (X-Request-ID in the context), apperr (the sentinel
                             errors), sqlkit (Querier, InTx, capped pages, sorting, text search, page tokens, batches),
                             rpckit (strict JSON codecs, error mapping, timeout interceptor, wire helpers), outbox
                             (delivery of the transactional outbox: worker, status, replay), agentctx (the agent
                             behind a request), ooxml (Word documents edited at the byte level), gotenberg
                             (DOCX to PDF)
.github/workflows/           CI: ci (make release-check), cve-trivy-scan, docker-publish, release
docs/                        README.md (index by subject), DOCUMENTATION.md (normative doc contract), ROADMAP.md (GLD-NNN tasks), atlas.md, one page per subject
```

## Commands

- `make run` — `buf generate` + run the server from source (default `127.0.0.1:8080`).
- `make build` — test + build `bin/goeland-server`.
- `make test` — all Go tests with the race detector + `coverage.out`. Package discovery
  excludes the frontend `node_modules` tree, so it is stable after `bun install`.
- `make lint` — `go vet` and `staticcheck` (same filtered package set) + `buf lint`.
- `make docs-check` — `godoc-check` + `atlas-check` + `links-check` (all `cmd/doccheck`) + `docs-assert`
  (`scripts/check_documentation_claims.sh`). See `docs/DOCUMENTATION.md`.
- `make check` — the full local gate: `front-check` (frozen bun install, type-check,
  ESLint, Vitest, build) + `fmt-check` + `lint` + `cognitive-check` + `build-inputs-check` + `test` +
  `docs-check` + `git diff --check`.
- `make release-check` — `check` + `vuln-check` (govulncheck: reachable vulnerabilities fail) +
  `generated-check` (`gen/` and `api/openapi/` must equal a fresh `buf generate`; needs network) +
  `api-breaking-check` (`buf breaking` against the previous release tag; needs the tags) +
  version/changelog/scripts consistency + roadmap and
  bidirectional roadmap↔changelog traceability + binary build whose `--version` must report
  `Version`. This is exactly what CI (`ci.yml`) runs on every push to `main` and every PR, and what the
  `release` / `docker-publish` workflows run (after checking tag = `v` + `Version`); they
  publish only once CI passed on the same commit (`scripts/wait_for_ci.sh`, GLD-103), since only
  CI runs the PostGIS and Garage tests.
- **Before a release,** run the `doc-drift-audit` skill (`.claude/skills/doc-drift-audit/`,
  GLD-110) on the changes since the last tag: it reports where atlas lines, comments and docs no
  longer say what the code does. Fix the text, or the code when the text was the intent.
- **Release:** bump `Version` in `internal/version/version.go`, the README / roadmap / atlas
  banners and a dated `CHANGELOG.md` section, mark released `GLD-*` tasks `[x]` and move them to
  `docs/ROADMAP_ARCHIVE.md` (`make roadmap-check`), run
  `make release-check`, commit on `main`, then `CONFIRM_RELEASE=vX.Y.Z make release`
  (guarded annotated tag + atomic push of `main` and the tag). Never push a tag by hand.
- **DB integration tests** (`internal/integration`) are gated on `GOELAND_TEST_DATABASE_URL`
  and skip when unset. Run them against a disposable PostGIS database (needs PostGIS/
  pgcrypto/pg_trgm/unaccent):
  `GOELAND_TEST_DATABASE_URL='postgres://…?sslmode=disable' go test ./internal/integration/...`.
  Do not point them at a working database — they migrate and write test rows.
  The same variable enables the **end-to-end scenario** `internal/app/scenario_test.go`
  (spec v2 §50 over HTTP against the real handler) and the **API surface test**
  `internal/app/api_surface_test.go` (every RPC the scenario does not reach, once, with
  its not-found mapping) and the **authorization matrix** `internal/app/authz_matrix_test.go`
  (GLD-107: `rpcMatrix` classifies every RPC as read, create, contribute, manage, full_control,
  admin, records, templates, own, agent or citizen; each refused one runs as an employee holding only READ and
  must answer PERMISSION_DENIED, except the few exempt with their reason, covered in
  `internal/integration`): run them with
  `go test ./internal/app -run 'TestScenarioV2|TestAPISurface|TestRPCMatrix'` after every
  slice that changes an API, add each new RPC to the scenario or the surface test, and classify it
  in `rpcMatrix` (`TestRPCMatrixIsComplete` fails otherwise, without a database). CI runs all of them against a PostGIS
  service with `GOELAND_REQUIRE_DB_TESTS=true`, which turns a missing database into a failure
  (`coretest.TestDatabaseURL`); use that helper in any new database test.
- **S3 blob store tests** (`internal/blobstore/s3store`, GLD-020) are gated on `GOELAND_TEST_S3_*`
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
  the background of DEMO_SCRIPT §5, `internal/demodata/background.go`, about two minutes)
  (`internal/app/demo.go`, `internal/demodata`) writes docs/DEMO_SCRIPT.md into a brand-new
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
Scripts table of [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md)). Notable ones: `createLocalDBAndUser.sh` (creates the
role/db and enables pgcrypto/pg_trgm/unaccent/postgis as admin so the app role's
`CREATE EXTENSION IF NOT EXISTS` is a privilege-free no-op),
`install_go_protobuf_tools.sh`, `getAppInfo.sh` (sourced by build/release scripts
to read `internal/version/version.go`), `GoRunWithEnv.sh` / `GoTestWithEnv.sh` /
`execWithEnv.sh` (dotenv-loading wrappers), `get_jwt_token.sh`,
`01_build_image_locally.sh`, `02_tag_new_release_github.sh`. Keep scripts POSIX-
bash, `set -euo pipefail` where practical, and never echo secret values.

## Authentication

`GOELAND_AUTH_MODE` is `jwt` (default), `dev` or `demo`; the modes, the authorization model, the
access log and the read filter are in [`docs/SECURITY_MODEL.md`](docs/SECURITY_MODEL.md).

### Operator vs domain ACTOR — do not conflate

Two distinct identities; keep them separate:

- **Operator** = the authenticated system user (employee) performing a mutation.
  ALWAYS derived server-side via `rights.OperatorID(user)` — never from the request
  (requests carry no `actor_user_id`; the field was removed to prevent forgery).
  Recorded in `audit_event.actor_user_id`, `record_metadata.created_by`/`owner_user_id`,
  `subject_relationship.created_by`.
- **Domain ACTOR** = an external person/organization (subject kind `ACTOR`), e.g. a
  document's author. Never authenticated; managed by `ActorService` (`internal/actor`) and
  recorded as an `ACTOR` subject linked by a typed relationship
  (`DOCUMENT_AUTHORED_BY_ACTOR`, `CASE_HAS_ACTOR_REQUESTER`, ...). Authors go here —
  never through the operator identity.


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

- DB schema: `internal/core/module/db/migrations/*.sql` (add a new migration; never
  rewrite an applied one).
- Raw SQL + column projections: `internal/<domain>/sql.go` (the `db.`-prefixed
  projections; see the INSERT-alias note below).
- Domain model: `internal/<domain>/model.go` — the `db:"..."` tags drive pgx named
  scanning (`RowTo*ByNameLax`). Nullable columns use pointer fields.
- Mappers: `internal/<domain>/mappers.go` (domain ↔ proto).
- Business rules/normalization: `internal/<domain>/service.go`.
- Wire adapters: `internal/<domain>/connect_server.go`.

### Checklist: adding a field to Document (or similar)

1. Edit `proto/goeland/v1/document.proto` (message + validation).
2. `make generate` + `make lint`.
3. Add a new migration under `internal/core/module/db/migrations/`.
4. Update the column projection + affected DML in `internal/document/sql.go`.
5. Add the field + `db` tag to the struct in `internal/document/model.go`
   (and to `CreateInput`/`UpdateInput` if user-supplied).
6. Update `DomainToProto` (and any input parsing) in `mappers.go`.
7. Update normalization/defaults in `service.go`.
8. Wire it in `connect_server.go`.
9. Add/adjust tests; run `go test ./internal/... -count=1` then `make lint`.

Named scanning means you usually do **not** touch individual `Scan(...)` calls —
only the struct + SQL projection.

## SQL conventions (learned the hard way)

- Column projections are `d.`/table-alias-prefixed so they can be shared between
  single-table queries and JOINs. Because of this, **`INSERT` statements must
  alias the target** (`INSERT INTO document AS d (...) ... RETURNING <d.cols>`),
  otherwise `RETURNING d.col` fails with `missing FROM-clause entry for table "d"`.
- Non-destructive by rule: never physically delete domain records — use
  `record_metadata.deleted_at` / soft-delete relationships. Every mutation must
  write an `audit_event` (in the same transaction as the mutation). A domain's `*_UPDATED` event
  records the fields that changed, before and after (`core.ChangedStates` over the domain's full
  state, GLD-105; `USER_PROFILE_UPDATED` records the display name and whether the e-mail changed,
  the address staying out of the log); a new editable field gets a key in that state (`coretest.AssertStateCovers` fails
  otherwise). An edit of a subject's fields goes through `core.EnsureEditableTx` (GLD-106): it
  increases `record_metadata.version` and, given the request's `expected_version`, refuses a stale
  edit with `apperr.ErrStaleVersion` (ABORTED, 409); the SPA edits with `useConcurrentEdit`.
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

- All migration SQL lives in **one** place: `internal/core/module/db/migrations/`,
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
  but the logs and the letter template versions of `coremodule.RuntimeAppendOnlyTables` (read and insert only, GLD-105),
  `DELETE` only on `coremodule.RuntimeDeletableTables`. A new `DELETE FROM` in the application
  code must be added to that list (`TestRuntimeDeletesAreGranted` scans the sources); the
  end-to-end tests run their servers as such a role (`coretest.RuntimeRoleURL`), so a statement
  the runtime role may not run fails there. `auto` (default) migrates at startup for local work.
- **Never** run migrations or a migrating server startup against an unknown,
  shared, staging, or production database without explicit approval and verified
  config.

## Module & bundle architecture

Each `internal/<domain>/module` is a Go package of the monolith with two modes:

- **Standalone**: `RegisterRoutes(mux)` builds a transcoder for that module.
- **Bundle** (what `internal/app` does for `cmd/goeland-server`): collect `VanguardServices()` from
  every module, build **one** shared `vanguard.NewTranscoder`, mount per service
  name. Modules share one `*pgxpool.Pool`, `TokenVerifier`, and `*slog.Logger`.

Rules:

- `New` validates deps at construction (`Pool`, `Verifier` required; the document
  module also requires `CoreService`; a nil `Logger` falls back to `slog.Default`).
- The interceptor chain (timeout → auth → protovalidate) is assembled once in
  `connectOption()`. Do not duplicate or reorder it.
- The document domain composes atomic transactions using the exported core
  helpers in `internal/core/tx.go` (`InsertSubjectRefTx`, `InsertRecordMetadataTx`,
  `InsertAuditEventTx`, `LinkSubjectsTx`, …) so identity + governance + entity +
  audit are created in one tx.
- Dependency flow is one-way: `cmd` → `internal`. Never import `cmd` from `internal`.
- **Layers (GLD-113):** every package under `internal/` and `cmd/` is classified in
  `internal/archtest/layers_test.go` (`TestImportLayers`, run by `make test`): foundation
  (`platform`, `authadapter`, `blobstore`, `version`) → `rights` (the evaluation of rights; its own rank,
  so it cannot import core) → core → guards (`aiaction`, `casefile/guard`: a
  domain's rule the lower domains apply, never parked in core, GLD-117) → domains by rank (the import order above) →
  adapters (`demodata`, `legacyimport`, `integration`, then `mcpserver`) → application (`internal/app`) →
  `cmd`, `cmd/goeland-server` importing only `internal/app` and `internal/version` (`TestThinCommands`). A package imports
  only lower layers; a new package is classified there or the test fails. `internal/` is not a
  place without structure: choose the layer before writing the package.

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
  services, k8s manifests) are pinned by digest (GLD-059), the project's own image aside; `make build-inputs-check` enforces both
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
  `internal/integration` (see Commands) — extend those (or add a sibling package following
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
