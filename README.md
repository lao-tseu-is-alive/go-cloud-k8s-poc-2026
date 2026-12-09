# go-cloud-k8s-poc-2026 — Goéland POC

[![Security Rating](https://sonarcloud.io/api/project_badges/measure?project=lao-tseu-is-alive_go-cloud-k8s-poc-2026&metric=security_rating)](https://sonarcloud.io/summary/new_code?id=lao-tseu-is-alive_go-cloud-k8s-poc-2026)
[![Reliability Rating](https://sonarcloud.io/api/project_badges/measure?project=lao-tseu-is-alive_go-cloud-k8s-poc-2026&metric=reliability_rating)](https://sonarcloud.io/summary/new_code?id=lao-tseu-is-alive_go-cloud-k8s-poc-2026)
[![Maintainability Rating](https://sonarcloud.io/api/project_badges/measure?project=lao-tseu-is-alive_go-cloud-k8s-poc-2026&metric=sqale_rating)](https://sonarcloud.io/summary/new_code?id=lao-tseu-is-alive_go-cloud-k8s-poc-2026)
[![Vulnerabilities](https://sonarcloud.io/api/project_badges/measure?project=lao-tseu-is-alive_go-cloud-k8s-poc-2026&metric=vulnerabilities)](https://sonarcloud.io/summary/new_code?id=lao-tseu-is-alive_go-cloud-k8s-poc-2026)
[![cve-trivy-scan](https://github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/actions/workflows/cve-trivy-scan.yml/badge.svg)](https://github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/actions/workflows/cve-trivy-scan.yml)
[![CI](https://github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/actions/workflows/ci.yml/badge.svg)](https://github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/actions/workflows/ci.yml)

Current version: **v0.32.0** — pre-1.0 POC.


A modern, proto-first POC rebuilding the conceptual core of **Goéland** (territorial
administrative case management) as a clean, durable domain model:

> a graph of durable business **subjects**, linked by **typed relationships**,
> animated by chronological history, protected by rights, and made trustworthy by
> **auditability**.

It implements the **transversal core** (subjects, governance, relationships, audit,
internal users, reference data administration) and nine domains built on it: **Document**
(a modern GED entity), **Actor** (external persons & organizations), **Case** (the affaire),
**Thing** (parcels, buildings… with LV95 PostGIS geometry), **Timeline** (case follow-ups),
**Org units**, **Tasks**, **Circulations** and **Access** (grants and security groups) — keeping the proto-first Go / gRPC /
ConnectRPC / PostgreSQL approach and the structural conventions of `go-cloud-k8s-thing` +
`go-mcp-markdown-notes`. The spec v2 §50 scenario runs end to end.

The [documentation quality contract](docs/DOCUMENTATION.md) applies to human and agent
contributors alike: GoDoc and Protobuf contract comments, a file-by-file repository atlas
and executable claims, all enforced by `make docs-check` inside `make check`, CI and the
release gate.

## Architecture at a glance

- **Proto-first** API defined in `proto/goeland/v1/` (one `.proto` per domain: core, document,
  actor, case, thing, timeline, orgunit, task, circulation), generated with **buf** into `gen/`.
- **ConnectRPC + Vanguard**: each service is a Connect handler wrapped in a Vanguard
  transcoder — reachable over Connect, gRPC and gRPC-Web on the RPC path, **and** as
  REST/JSON via `google.api.http` annotations (documented in the generated OpenAPI).
- **protovalidate** enforces request validation at the edge (declarative rules in the proto).
- **pgx (raw SQL)** with `db:"..."` struct tags and named row scanning — no ORM.
- **Bundleable module pattern** (`pkg/<domain>/module`): each domain exposes
  `VanguardServices()` so it can run standalone or be composed into one shared
  `http.Server` / DB pool / transcoder / auth verifier.
- **Embedded, dbmate-compatible migrations** (numbered, commented).
- **Transactional outbox**: every change is announced to background consumers (search index,
  notifications, ...) reliably, through a table written in the same transaction; see
  "Change events" below.
- **PostGIS** from the first migration: things carry a `geometry(Geometry, 2056)` (LV95)
  column with a GIST index (migration `0016`).
- **Auth** reuses the ecosystem's `authadapter` (JWT from `go-cloud-k8s-auth` +
  personal access token introspection, plus a `dev` mode).
- **Embedded web UI**: a **Vue 3 + Vuetify 4** SPA (`cmd/goeland-server/goeland-front`,
  Vite/bun) `//go:embed`ded into the binary and served at `/` — every domain is exercisable
  end-to-end from the browser (search/create/detail/edit + lifecycle actions, plus read-only
  governance & audit); see "Web UI" below.

## Domain model

Transversal core (`pkg/core`):

| Table                  | Purpose |
|------------------------|---------|
| `subject_kind`         | Controlled list: CASE, DOCUMENT, THING, ACTOR, USER, ORG_UNIT |
| `subject_ref`          | Canonical identity of every subject (one row per Case/Document/Thing/Actor) |
| `record_metadata`      | 1:1 governance: ownership, confidentiality, soft-delete, locking, versioning |
| `audit_event`          | Append-only probative history (written on every mutation) |
| `outbox_event`         | One announcement per audit event, delivered to the consumers then purged (GLD-028) |
| `relationship_type`    | Catalogue of allowed typed edges (with source/target kind constraints) |
| `subject_relationship` | Actual typed, validated, soft-deletable graph edges |

Document component (`pkg/document`), a first-class subject (`document.id` **is** a
`subject_ref.id` of kind DOCUMENT, pinned by a composite FK):

- **Document / DocumentVersion / ContentBlob** (spec v2 §15-22): the document is the logical
  business object, `document_version` its dated, append-only states (final/record versions are
  immutable, enforced by a trigger), `content_blob` the bytes identified by a **unique SHA-256** —
  identical content is stored once, and creating a document for content already held by a live
  document **reuses that document** (the new context is a relationship);
- cryptographic integrity (server-computed SHA-256): `VerifyDocumentContent` rereads the stored
  bytes, recomputes their digest and size and audits the result (GLD-021);
  `VerifyDocumentIntegrity` only compares a caller's digest with the registered one;
- no-duplication external references (`external_system` / `external_id` / `external_url`);
- records-management prep (per-version `is_final` / `is_record`, `status`, governance locking);
- accent-insensitive full-text search via a generated `search_vector` (`tsvector`,
  accent-folded with `unaccent`) + GIN index — "chateau" matches "château";
- controlled classification (`document_type`).

Actor component (`pkg/actor`), also a first-class subject (`actor.id` **is** a
`subject_ref.id` of kind ACTOR), modelled from the real production `Acteur` schema:

- `actor_kind` discriminates a physical **PERSON** from a moral **ORGANIZATION**
  (flattened `ActMoral` / `ActPhys*` specialization, guarded by DB CHECK constraints);
- organization fields (`legal_name`, `organization_category` classification, complement);
- a **minimal identity** for persons — salutation, last and first name (the display name is
  derived as "<first> <last>" when blank) plus an `is_ch_register` flag and opaque
  `ch_register_ref`; no birth date, AVS number or other civil-registry data;
- typed `actor_contact` channels + business identifiers (IDE fédéral, TVA, débiteur
  ABACUS, registre du commerce), kept queryable rather than in a JSON blob;
- accent-insensitive name search via a generated `search_vector`;
- business `is_active` deactivation, distinct from soft-delete.

Roles are **not** columns on the actor: actors attach to cases/documents/things only
through typed `relationship_type` edges (`CASE_HAS_ACTOR_*`, `DOCUMENT_*_ACTOR`), so the
production role vocabulary grows with the Case/Thing slices.

Every mutation is **non-destructive** (logical delete via `record_metadata.deleted_at`)
and writes an `audit_event`. Finalizing/locking a document makes it immutable.

## Change events (transactional outbox)

Other parts of the system need to know when something changes: a search index must follow a
renamed case, a notification must leave when a task is assigned, an AI assistant may propose the
next step. Saving to the database and then calling such a system cannot be made atomic: if the
call fails after the commit, the change is never announced; if the transaction fails after the
call, a change that never happened is. This is the *dual write* problem.

The outbox solves it inside PostgreSQL (GLD-028, spec v2 §38):

```text
request ──► one PostgreSQL transaction ─────────────┐
            ├─ UPDATE case_file ...                 │  all or nothing
            ├─ INSERT audit_event (who, what, why)  │
            └─ INSERT outbox_event (CASE_UPDATED)  ─┘
                          │  pg_notify on commit
            outbox worker (every replica, SKIP LOCKED)
                          │
      ┌───────────────────┼────────────────────┬──────────────────┐
  search indexer     notifications       AI proposals      NATS / Kafka bridge
  (planned)          (planned)           (GLD-030)         (if other apps subscribe)
```

- **Every change, by construction.** `core.InsertAuditEventTx`, the one place that writes the
  audit, also writes the outbox event: a committed change is always announced, a rolled-back
  one never is, and a new mutation needs no extra code.
- **A reference, not a copy.** An event names the subject, the event type (the audit type, e.g.
  `CASE_UPDATED`) and the audit event; a consumer reads the current state itself, so nothing
  confidential is copied and late or duplicate deliveries do no harm.
- **Delivered at least once.** A worker on every replica claims the due events (`FOR UPDATE SKIP
  LOCKED`, so replicas share the queue), is woken by `pg_notify` within milliseconds and polls as
  a fallback. A refused event is retried after 10 s, 1 min, 6 min, 36 min then hourly, and given
  up after 10 attempts. Consumers (`core.OutboxConsumer`) must therefore be idempotent.
- **Visible and recoverable.** Administration › Outbox shows the pending, given-up and kept
  events, each consumer's failures and the last errors, and replays given-up events
  (`GET /api/outbox`, `POST /api/outbox:replay`, administrators only).
- **Short-lived.** Delivered events are purged after `GOELAND_OUTBOX_RETENTION_DAYS` (default 7);
  the audit, not the outbox, is the permanent history. This is not event sourcing: the tables
  remain the truth.

Settings: `GOELAND_OUTBOX_RETENTION_DAYS` (1-365, default 7), `GOELAND_OUTBOX_POLL_SECONDS` (default
5), `GOELAND_OUTBOX_LOG=true` to log every event. No business consumer is registered yet: the search
indexer (a Meilisearch trial, for typo-tolerant search over descriptions and document content) and
the notifications are the next ones. A message broker such as NATS or Kafka would be one more
consumer, not a replacement: the outbox is what makes publishing to it reliable.

## Project structure

```
proto/goeland/v1/        core.proto, document.proto, actor.proto, case.proto, thing.proto, timeline.proto, orgunit.proto, task.proto, circulation.proto, access.proto, export.proto  (API contract)
gen/goeland/v1/          generated Go + ConnectRPC          (do not edit)
api/openapi/             generated OpenAPI (goeland.swagger.yaml, from google.api.http)
pkg/version/             build/version metadata
pkg/authadapter/         JWT + PAT + dev token verification (shared)
pkg/core/                transversal domain: model, sql, storage, service, mappers, connect_server
  └── module/            bundleable module + embedded migrations (owns schema bootstrap)
      └── db/migrations/  0001..0048 (dbmate format)
pkg/document/            document domain (reuses core primitives)
  └── module/            bundleable module (schema owned by core)
pkg/blobstore/           content-bytes contract (Put/Get/Delete) + Chain; filestore/ = local implementation,
                         s3store/ = S3-compatible (Garage), blobstoretest/ = conformance suite
pkg/actor/               actor domain: persons & organizations (reuses core primitives)
  └── module/            bundleable module (schema owned by core)
pkg/casefile/            case (affaire) domain: case types, status lifecycle, search
  └── module/            bundleable module (schema owned by core)
pkg/thing/               thing (objet) domain: parcels, buildings, LV95 PostGIS geometry
  └── module/            bundleable module (schema owned by core)
pkg/orgunit/             organizational units: tree, dissolution, unit types
  └── module/            bundleable module (schema owned by core)
pkg/circulation/         case circulations: recipients by step, answers in the timeline
  └── module/            bundleable module (schema owned by core)
pkg/task/                case tasks: assignment history, lifecycle, "my tasks"
  └── module/            bundleable module (schema owned by core)
pkg/timeline/            case timeline (suivis): drafts, validation, corrections, cited documents
  └── module/            bundleable module (schema owned by core)
pkg/access/              grants and security groups (the effective level is computed in core)
  └── module/            bundleable module (schema owned by core)
pkg/caseexport/          case export: background ZIP archives (manifest + blobs), worker, expiry
  └── module/            bundleable module (schema owned by core) running the export worker
pkg/retention/           retention of closed cases: policies, snapshot at closing, legal holds, due list
  └── module/            bundleable module (schema owned by core)
pkg/legacyimport/        one-shot legacy data import (set-based, deterministic ids, provenance)
pkg/integration/         env-gated PostgreSQL integration tests (migrations, every domain, rights and read filter)
cmd/goeland-server/      server: pool, migrate or verify the schema, wire modules onto one shared transcoder
  ├── upload.go          out-of-proto POST /upload + GET /{id}/content endpoints
  ├── export.go          out-of-proto GET /api/case-exports/{id}/content (archive download)
  └── goeland-front/     Vue 3 + Vuetify 4 SPA (Vite/bun); dist/ is //go:embed'd (gitignored)
cmd/doccheck/            documentation checker (GoDoc coverage + exact atlas inventory)
cmd/goeland-import-orgunits/  optional import of the legacy org unit tree (structure only, dry run by default)
cmd/goeland-import/      one-shot legacy data import into a brand-new local database (pkg/legacyimport, docs/IMPORT_MAPPING.md)
.github/workflows/       CI gate, Trivy CVE scan, image build/scan/publish, binary release
docs/                    DOCUMENTATION.md (doc contract), PRODUCTION_READINESS.md (deployment contract), RETENTION.md (retention and disposition), DEMO_SCRIPT.md (synthetic demo)
```

## Prerequisites

- Go 1.27+
- PostgreSQL 14+ with **PostGIS**, **pgcrypto**, **pg_trgm** and **unaccent** available
  (e.g. the `postgis/postgis` image, or `apt install postgresql-16-postgis-3`)
- [`buf`](https://buf.build) (regenerate code), [`dbmate`](https://github.com/amacneil/dbmate) (optional, for CLI migrations)
- [`bun`](https://bun.sh) to build the embedded frontend (`make front-build`); a
  clean `go build`/`go test` needs `goeland-front/dist/` present (it is gitignored)

## Setup

```bash
cp .env_sample .env          # then edit DB_PASSWORD / DATABASE_URL
make db-up                   # apply migrations with dbmate (optional; the server also self-migrates)
make run                     # buf generate + build the embedded frontend + go run ./cmd/goeland-server
```

`make run` (and `make build`) depend on `make front-build` (`bun install && bun run
build`), which produces the `goeland-front/dist/` bundle embedded via `//go:embed`.
Once the server is up, open <http://127.0.0.1:8088/> for the web UI.

The server **migrates on startup** by default (embedded migrations, guarded by a PG advisory
lock), so `make db-up` is optional. Both paths share the same `schema_migrations`
version keys (`0001`…), so they are interchangeable. In production the schema owner runs
`goeland-server migrate` and the server, with `GOELAND_DB_MIGRATE=verify`, runs as a role limited
to rows (GLD-046, [docs/PRODUCTION_READINESS.md](docs/PRODUCTION_READINESS.md) §2).

A brand-new database can be filled with the synthetic public demo (GLD-079, fictional data only):
`scripts/demo_seed.sh -e .env_demo_small_fr` (settings copied from `.env_demo.sample`), then serve
it with `scripts/demo_seed.sh -s -e .env_demo_small_fr` — see
[docs/DEMO_SCRIPT.md](docs/DEMO_SCRIPT.md) §7.

### Languages

The interface is available in French (`fr-CH`, default), German (`de-CH`) and English (`en`),
chosen from the language menu of the top bar; every message exists in the three languages
(`src/utils/__tests__/locales.test.ts` fails otherwise). The synthetic demo is generated in one of
the same languages: `scripts/demo_seed.sh … fr|en|de`, or `GOELAND_DEMO_LANG` in the demo settings
(`.env_demo.sample`, `deployments/systemd/seed.env`). The cases and their links are the same in
every language; names and texts follow it (a German demo is « Gemeinde Goéland-sur-Lac »), and the
interface opens in the demo's language ([docs/DEMO_SCRIPT.md](docs/DEMO_SCRIPT.md) §1).

## Running locally (dev auth)

```bash
GOELAND_AUTH_MODE=dev GOELAND_DEV_TOKEN=devtoken GOELAND_DEV_USER_ID=42 \
GOELAND_LISTEN_ADDRESS=127.0.0.1:8088 \
go run ./cmd/goeland-server
```

Health: `curl http://127.0.0.1:8088/health` · info: `/goAppInfo` · readiness: `/readiness`.
Add `GOELAND_METRICS_ADDRESS=127.0.0.1:9464` to serve Prometheus metrics on
`http://127.0.0.1:9464/metrics` (a separate listener, GLD-010), and
`OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318` to send OpenTelemetry traces to a collector.
Add `GOELAND_DEV_USER_NAME='Jane Doe' GOELAND_DEV_USER_ADMIN=true` to sign in as a named
administrator (the dev user is bootstrapped with the ADMIN role); governance and audit then show
that name (users are recorded from their token). Eliminations of cases are only simulated unless
`GOELAND_DISPOSAL_ENABLED=true` is set (see [docs/RETENTION.md](docs/RETENTION.md) §5c).

## Running locally with SSO (jwt auth)

In `jwt` mode the SPA signs in through [go-cloud-k8s-auth](https://github.com/lao-tseu-is-alive/go-cloud-k8s-auth)
(default `http://localhost:9090`): **Sign in** redirects to `<AUTH_SERVER_URL>/auth/login`, the
auth service sets its SSO session cookie and redirects back, then the SPA silently mints short-lived
JWTs from `<AUTH_SERVER_URL>/auth/token` (cookie sent with `credentials: include`).

1. Run go-cloud-k8s-auth (`make run` in its repository). On its side:
   - `ALLOWED_REDIRECT_URIS` must contain the SPA origin, e.g. `http://localhost:8080`
     (a prefix match on a path boundary; otherwise it logs `login: redirect_uri not in allowlist`);
   - `ALLOWED_ORIGINS` (CORS) must contain the same origin, for the token and logout calls.
2. Configure this server (`.env`): `GOELAND_AUTH_MODE=jwt`, `AUTH_SERVER_URL=http://localhost:9090`,
   and `JWT_SECRET`, `JWT_ISSUER_ID` with **the same values as the auth
   service**, so the tokens it signs verify here (placeholders only in examples: `<jwt-secret>`).
3. Open the SPA on **`http://localhost:8080`**, not `http://127.0.0.1:8080`, even though the server
   listens on `127.0.0.1:8080` by default: `localhost` and `127.0.0.1` are different origins for the
   allowlist, CORS and cookies. The sign-in panel detects this mismatch and offers the right link.

Scopes: reads need `goeland:read`, mutations `goeland:write` (granted by the auth service).
Administrators are decided in Goéland, not by the auth server: set `GOELAND_BOOTSTRAP_ADMINS` to
your user id (shown by `GET /api/me`) for the first administrator, then manage the others in
**Administration → Rôles**.

## Running on a local Kubernetes cluster (smoke test)

`deployments/k8s/` deploys the published image with a disposable PostGIS on Rancher Desktop
(or any k3s cluster, `KUBE_CONTEXT=…`), in `dev` auth mode:

```bash
scripts/k8s_smoke_test.sh     # deploy + check probes, version, SPA and a few API calls
kubectl --context rancher-desktop -n goeland-poc port-forward svc/goeland 18090:80
```

The dev token is generated on the first run and stored only in the Secret `goeland-secrets`
(never printed). Read it with
`kubectl --context rancher-desktop -n goeland-poc get secret goeland-secrets -o jsonpath='{.data.GOELAND_DEV_TOKEN}' | base64 -d`,
then sign in on `http://127.0.0.1:18090`. Choosing your own token, resetting and
troubleshooting: [deployments/k8s/README.md](deployments/k8s/README.md).

## Running the demo on a Linux server (systemd)

`deployments/systemd/` serves the synthetic demo on one server from the release binary only: the
server as a systemd service (runtime role, demo mode) and a one-shot reset service, by hand or every
night, that recreates the demo database and runs `demo-seed` as the schema owner. Install and daily
use: [deployments/systemd/README.md](deployments/systemd/README.md).

### Working in the demo with an AI agent (MCP)

A demo served with `GOELAND_MCP_ENABLED=true` lets an AI agent work in it as one demo user, through
the Model Context Protocol, at `https://<demo-host>/mcp/<user>`: `<user>` is a key of the sign-in
list (`alice`, `bruno`, `chloe`, `david`, `emma`, `felix`, `hugo`, ...; their stories are in
[docs/DEMO_SCRIPT.md](docs/DEMO_SCRIPT.md) §3-4). No authentication: the data is fictional.

- **claude.ai** (or Claude Desktop): Settings › Connectors › *Add custom connector*, with that URL.
- **Claude Code:** `claude mcp add --transport http goeland-bruno https://<demo-host>/mcp/bruno`.

The agent reads what that user may read (search, cases with their timeline, tasks, circulations and
links, documents, actors, things, "my tasks") and changes nothing by itself: it writes draft timeline
entries, marked « Rédigé par l'assistant », and proposes tasks, links and circulation answers. Sign in
as the same user in the application to validate the drafts and accept (possibly edited) or reject the
proposals: on the case page, or in the « Propositions de l'assistant » tab of the dashboard. Every
answer of the agent carries the link of the record in the application. For example, as `bruno`:
*"Summarize the case Villa Les Tilleuls and propose the tasks it still needs."* A demo regenerated
every night (`GOELAND_DEMO_RESET_AT`) erases what was written, and the agent is told so.

## Web UI

Open <http://127.0.0.1:8088/> for the embedded **Vue 3 + Vuetify 4** SPA
(`cmd/goeland-server/goeland-front`). It exposes a vertical slice of every domain:

- **Cases** — search/list, open (reference allocated in the type namespace), detail, edit,
  status transitions with reasons, link/end/unlink subjects, soft-delete; in the detail, the
  **timeline** (entries, validation, lock, withdrawal, corrections, cited documents), the
  **tasks** (assignment to a user or a unit, lifecycle) and the **circulations** (recipients by
  step, answers).
- **Documents** — search/list, create (with file upload), detail, edit metadata, finalize,
  verify integrity, link/unlink subjects, soft-delete.
- **Actors** — search/list, create (person/organization with typed contacts), detail, edit,
  activate/deactivate, soft-delete, addresses and relationships in both directions.
- **Things** — search/list, create (parcel, building or generic, with an LV95 GeoJSON geometry
  and SVG preview), detail with computed area and a map.geo.admin.ch link, edit,
  link/end/unlink, soft-delete.
- **My tasks** (including those of the caller's units), the **org unit tree**, the **security
  groups** (members, archiving) and, for administrators, the administration page: reference data
  and the users' application roles.
- **Access** — every detail page shows the caller's level and where it comes from, and lists the
  grants; a FULL_CONTROL holder gives (to a user, a group or a unit), changes and revokes them.
  Actions the caller's level does not allow are hidden (the server refuses them anyway).
- **Case export** — a MANAGE holder asks for a ZIP of the case (manifest and every document
  version's bytes, only what the requester may read); it is built in the background and
  downloadable by its requester until it expires (GLD-029).
- **Retention** — a case type names a retention policy (duration after closing, final
  disposition: transfer to the archives, destruction or review); closing a case computes its
  retention, reopening ends it. The records manager (Archiviste role) places or releases legal
  holds and follows the deadlines (Conservation page), then gathers due cases in a bordereau: each
  case is approved by a manager of its owning unit, and executing a transfer bordereau builds the
  complete package, freezes the case and keeps a SHA-256 proof (GLD-076); executing an elimination
  keeps a notice of the case and erases the rest, destroying the files only it held (GLD-077). What it does, who decides and what is kept: [`docs/RETENTION.md`](docs/RETENTION.md).

All add read-only governance and audit panels. Trilingual (fr-CH default, de-CH, en).

- The SPA reads `GET /config` → `{authMode, authBaseUrl}` and drives either `dev`
  (manual static token) or `jwt` (silent-mint from the `go-cloud-k8s-auth` SSO
  session) auth.
- It talks to the server over the **REST/JSON** `/api/...` bindings (plain `fetch`,
  no generated client).
- **File upload is metadata-first.** Binary bytes never travel through the proto
  contract: two out-of-proto HTTP endpoints carry their own bearer **and scope** check.
  `POST /api/documents/upload` (multipart, field `file`, `goeland:write`) stores the bytes,
  computes SHA-256/size/mime server-side and registers a **deduplicated** `content_blob`
  (identical content returns the existing blob, `reused: true`, and the new bytes are
  discarded); the UI passes the returned `contentBlobId` to `CreateDocument` or
  `AddDocumentVersion`. `GET /api/documents/{id}/content[?versionId=]` (`goeland:read` + READ on the document) streams a version's bytes back (GLD-049). Blobs live under `GOELAND_DOCUMENT_PATH` (default
  `./go_documents`, gitignored), or in an S3-compatible bucket with `GOELAND_BLOB_STORE=s3`
  (GLD-020, tested on Garage; settings in [`docs/PRODUCTION_READINESS.md`](docs/PRODUCTION_READINESS.md) §3);
  a single upload is capped by `GOELAND_MAX_UPLOAD_BYTES` (default 100 MiB).

Dev workflow: run the Vite dev server with `cd cmd/goeland-server/goeland-front &&
bun run dev` (HMR) while the Go server runs separately, or `make run` to rebuild the
embedded bundle and serve it from the binary.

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
(see "Access" in the Web UI section).

### REST (recommended for curl / browsers)

Every service is annotated (see `api/openapi/goeland.swagger.yaml` for the full contract).

DocumentService: `GET /api/document-types` · `POST /api/documents` · `GET /api/documents/{id}` ·
`PATCH /api/documents/{id}` · `POST /api/documents/{id}/finalize` ·
`GET /api/documents/{id}/integrity` · `POST /api/documents/{id}/verify-content` ·
`GET /api/documents/search` ·
`POST /api/documents/{id}/links` · `DELETE /api/documents/{id}` ·
`POST /api/documents/{documentId}/versions` · `GET /api/documents/{documentId}/versions`. Plus two
**out-of-proto** binary endpoints (see [Web UI](#web-ui)):
`POST /api/documents/upload` and `GET /api/documents/{id}/content`.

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
  "initialGovernance":{"confidentialityLevel":1,"ownerOrgId":"OPC"}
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

## Migrations

Numbered, commented dbmate files in `pkg/core/module/db/migrations/`:

```
0001_subject_core.sql        extensions + subject_kind/subject_ref/record_metadata/audit_event
0002_relationships.sql       relationship_type + subject_relationship
0003_document.sql            document_type + document (+ generated search_vector, trigger)
0004_seed_reference_data.sql seed subject kinds, relationship types, document types
0005_document_unaccent_search.sql  accent-insensitive full-text search (immutable_unaccent)
0006_actor.sql               actor + actor_contact + organization_category (+ 33 seeded categories)
0007_business_ref.sql        subject_ref.business_ref + namespace (unique per namespace) + business_ref_counter
0008_document_versions.sql   content_blob (unique SHA-256) + document_version (immutable when final/record) + lossless backfill
0009_drop_document_file_columns.sql  drop the file/version columns superseded by 0008
0010_case.sql                case_type (reference namespace) + case_file (status lifecycle) + expanded case roles
0011_relationship_end.sql    uniqueness on open edges only (ended edges kept as history) + validity order check
0012_app_user.sql            app_user: internal users recorded from verified tokens (each a USER subject)
0013_person_identity.sql     person minimal identity (salutation, last and first name) + search over names
0014_actor_address.sql       address + typed actor_address (one principal, ended links kept) + branch / contact-person types
0015_reference_change.sql    reference_change: append-only log of reference data administration
0016_thing.sql               thing_type + thing (EPSG:2056 geometry) + thing_parcel (EGRID) + thing_building (EGID) + land-rights roles
0017_timeline.sql            case_timeline_entry (immutable once out of draft, corrections) + timeline_document_link (pinned version)
0018_org_unit.sql            org_unit_type + org_unit (tree without cycles, dissolution) + typed owner_org_id + case ↔ unit roles
0019_task.sql                task_type + case_task (lifecycle, one assignee, origin) + case_task_assignment history + unit membership
0020_circulation.sql         case_circulation (steps) + case_circulation_recipient (task, answer, timeline entry)
0021_append_only_logs.sql    audit_event and reference_change refuse UPDATE, DELETE and TRUNCATE
0022_app_roles.sql           app_role (ADMIN) + app_user_role history; is_admin now derived from the ADMIN role
0023_access_grants.sql       access_grant (levels, history) + security_group (GROUP) + kind-wide roles; grants backfilled
0024_case_type_defaults.sql  case type minimum confidentiality + case_type_default_grant templates
0025_import_provenance.sql   import_batch + subject_provenance (legacy source ids, one marker per import)
0026_search_order_indexes.sql  indexes on the order of the searches and lists (production volume)
0027_sort_indexes.sql        indexes on the sortable columns of the lists
0028_access_audit.sql        access_audit_event: append-only access log (confidential reads and downloads; every read since 0041)
0029_contact_history_relationship_kinds.sql  replaced contacts ended, not deleted; relationship kinds checked by a trigger
0030_case_export.sql         case_export: background case export jobs (queue, archive reference, expiry)
0031_relationship_roles.sql  relationship_type roles (label, plural, end, preposition) read from the subject on screen
0032_subject_search.sql      per-kind search index of subject_ref for the global search
0033_creator_indexes.sql     created_by indexes for the creator filter of the lists
0034_outbox.sql              outbox_event: transactional outbox, one event per audit event (GLD-028)
0035_retention.sql           retention_policy, subject_retention, retention_hold, RECORDS_MANAGER role (GLD-032)
0036_disposition.sql         disposition bordereaux and items, retention outcome, transfer exports (GLD-076)
0037_elimination.sql         controlled erasure during an elimination, destroyed files (GLD-077)
0038_deferrable_current_version.sql  deferrable current version reference, for the legacy import
0039_orphan_uploads.sql      content_blob.uploaded_at: collection of uploads never attached (GLD-045)
0040_demo_dataset.sql        demo_dataset: marker of a generated demo, required by the demo mode (GLD-085)
0041_access_log.sql          access_audit_event logs every read, download and refused change (GLD-089)
0042_user_activity_indexes.sql  audit and access log by user and subject, for « Mon tableau de bord » (GLD-088)
0043_user_preregistration.sql   app_user: pre-registered users (no sign-in yet, registered_by) (GLD-093)
0044_ai_action.sql              ai_action: an agent's proposals and draft traces, decided by a person (GLD-030)
0045_portal.sql                 portal_account + append-only requester_share, access log source REQUESTER (GLD-086)
0046_portal_filing.sql          case type responsible unit + portal settings, task origin PORTAL, PORTAL_TRIAGE (GLD-101)
0047_content_upload.sql         who uploaded each content blob, checked before attaching it (GLD-104)
0048_disposal_definer.sql       elimination blanking only through the schema owner's eliminate_case_records (GLD-105)
```

The **core module owns the full schema bootstrap** for this POC because the document
and domain tables have foreign keys into the core tables. Migrations can be split per module
later.

```bash
make db-status   # dbmate status
make db-up       # apply pending
make db-down     # roll back latest
make db-new name=add_case   # scaffold a new migration
```

## Common make targets

```
make run          generate + build the frontend + run the server
make generate     buf lint + generate (Go, ConnectRPC, OpenAPI)
make front-build  bun install + build the embedded Vue/Vuetify frontend (dist/)
make build        build the frontend + test + compile bin/goeland-server
make test         go test -race with coverage
make lint         go vet + staticcheck + buf lint
make fmt          gofmt -w .
make docs-check   GoDoc coverage + atlas inventory + executable doc claims
make check        front-check + fmt-check + lint + build-inputs-check + test + docs-check (run before handoff)
make sbom         CycloneDX SBOM + license inventory in bin/sbom (needs trivy)
make vuln-check   govulncheck: fail on vulnerabilities the code can reach
make release-check  check + vuln-check + generated-check + api-breaking-check + version/changelog/roadmap traceability + binary --version (what CI runs)
make release      CONFIRM_RELEASE=vX.Y.Z: guarded annotated tag + atomic push of main and tag
make db-up        apply migrations (dbmate)
```

## Testing & CI

`make test` runs the unit tests. The database **integration tests** in `pkg/integration`
(migrations idempotency + full document and actor lifecycles) are gated on `GOELAND_TEST_DATABASE_URL`
and skip when it is unset, so the default run needs no database. To run them against a
disposable PostGIS database:

```bash
GOELAND_TEST_DATABASE_URL='postgres://postgres@127.0.0.1:5432/goeland_test?sslmode=disable' \
    go test ./pkg/integration/...
```

The same variable enables the end-to-end tests of `cmd/goeland-server` (the spec v2 §50
scenario and the API surface test, over HTTP against the real handler). The SPA's pure modules
have Vitest unit tests (`bun run test` in `cmd/goeland-server/goeland-front`, part of
`make front-check`); the contact rules are checked against the same cases as the server
(`pkg/actor/testdata/contact_values.json`).

CI lives in [`.github/workflows`](.github/workflows): `ci` (runs `make release-check` on
every push/PR to `main`, the same gate as locally, with a PostGIS service so the database
integration and end-to-end tests run too), `cve-trivy-scan` (image CVE scan on
push/PR to `main` **and a weekly schedule**), `docker-publish` (unit tests + build/scan/publish
the image on version tags), and `release` (cross-compiled binaries, SBOM and license inventory on version tags).
Build inputs are pinned (images by digest, third-party actions by SHA) and Dependabot proposes
the updates. Both Trivy
jobs upload SARIF to the Security tab **and fail on fixable HIGH/CRITICAL findings** — in
`docker-publish` this gates the publish step, so a vulnerable image is never pushed. Documented
non-applicable advisories are suppressed in [`.trivyignore`](.trivyignore). The Go version is
sourced from `go.mod`, and third-party actions are pinned to commit SHAs (GitHub's own `actions/*` and `github/*` use their major tag). The container image is
self-contained: it builds the embedded frontend in a `bun` stage before the Go build.

## Scripts (`scripts/`)

Helper scripts for the dev loop and ops (all run from the repo root):

| Script | Purpose                                                                                               |
|--------|-------------------------------------------------------------------------------------------------------|
| `createLocalDBAndUser.sh <name>` | Create a local role + database, enable pgcrypto/pg_trgm/unaccent/postgis (as admin), and write `.env` |
| `install_go_protobuf_tools.sh`   | Install `buf` 1.70.0 (the Go protoc plugins are `go.mod` tools)                                       |
| `check_generated.sh`             | `gen/` and `api/openapi/` equal a fresh `buf generate` (`make generated-check`, in `release-check`)   |
| `buf_generate.sh`                | `buf lint` + `buf dep update` + `buf generate` (used by `make generate`)                              |
| `getAppInfo.sh`                  | Export `APP_NAME`/`APP_VERSION`/… from `pkg/version/version.go` (sourced by other scripts)            |
| `GoRunWithEnv.sh [main] [env]`   | `go run` the server with version ldflags + a dotenv loaded                                            |
| `GoTestWithEnv.sh [env]`         | `go test -race` with coverage + a dotenv loaded                                                       |
| `execWithEnv.sh <bin> [env]`     | Run a compiled binary with a dotenv loaded                                                            |
| `get_jwt_token.sh [env]`         | Fetch a JWT from go-cloud-k8s-auth (jwt mode testing)                                                 |
| `01_build_image_locally.sh`      | Build the container image, tagged from `version.go` (optional trivy scan)                             |
| `02_tag_new_release_github.sh`   | Guarded release (`make release`): `CONFIRM_RELEASE`, clean `main`, `make release-check`, annotated tag, atomic push |
| `check_release_tag.sh <tag>`     | Fail unless the tag equals `v` + `Version` (used by the release and docker-publish workflows)          |
| `wait_for_ci.sh <sha> [minutes]` | Wait for the CI run of a commit and fail unless it passed (release and docker-publish publish only then) |
| `check_release_traceability.sh`  | Done `GLD-*` roadmap tasks ↔ dated changelog sections, both ways (`make release-traceability-check`)    |
| `check_release_traceability_test.sh` | Accepted/rejected cases for the traceability checker (`make scripts-check`)                       |
| `changelog_section.sh <version>` | Print one CHANGELOG section (GitHub release notes)                                                     |
| `create_k8s_configmap_from_env.sh` | Render a k8s ConfigMap from `.env` (dry-run)                                                          |
| `k8s_smoke_test.sh [--delete]`   | Deploy the published image + disposable PostGIS on a local cluster (`deployments/k8s`) and check it runs |
| `import_rebuild.sh <goeland_import…> [--dry-run]` | Recreate a local import database and load it from the legacy replica (`docs/IMPORT_MAPPING.md`) |
| `demo_seed.sh [-r \| -s] [-e <env-file>] [<database>] [fr\|en\|de]` | Create the database if missing (owner from `.env`, extensions as superuser) and generate the synthetic demo into it, with `-r` after dropping the previous demo (marker required), or with `-s` serve the existing demo; `-e` adds demo settings (`.env_demo.sample`, `docs/DEMO_SCRIPT.md` §7) |
| `garage_test_server.sh start <env-file> \| stop` | Disposable single-node Garage (docker or podman) for the S3 blob store tests; writes the generated test settings to the file |
| `check_build_inputs.sh`          | Images pinned by digest, third-party actions by SHA, Go builder >= `go.mod` (`make build-inputs-check`) |
| `sbom.sh [dir]`                  | CycloneDX SBOM + license inventory with Trivy (`make sbom`; attached to each GitHub release)          |
| `check_documentation_claims.sh`  | Executable doc claims: stable defaults/security facts must agree across sources (`make docs-assert`) |

## Design rules honoured

Explicit domain model (no generic EAV); JSONB only for secondary data; critical
fields as typed columns; non-destructive deletes; every mutation writes an audit
event; every relationship is typed and validated; boring, explicit, testable API.

## Status & roadmap

The active spec is v2, [`requirements/goeland_poc_domain_model_agent_v2.md`](requirements/goeland_poc_domain_model_agent_v2.md);
the original [`requirements/goeland_poc_domain_model_agent.md`](requirements/goeland_poc_domain_model_agent.md)
is kept as history (both are intent, not updated as work proceeds). The living "what's done / what's left"
tracker — with intentional deviations from the spec — is
[`requirements/IMPLEMENTATION_STATUS.md`](requirements/IMPLEMENTATION_STATUS.md), and the
implementation order with `GLD-NNN` tasks is [`docs/ROADMAP.md`](docs/ROADMAP.md). For
deployment (required extensions, migrations, storage, auth, probes, secrets, and the known
POC limitations) see [`docs/PRODUCTION_READINESS.md`](docs/PRODUCTION_READINESS.md).

### Not built yet

Meilisearch, the outbox consumers (search indexer, notifications), AI
proposals and workflow integration — all designed to sit on top of the same
subject/relationship/audit foundation. The order lives in [`docs/ROADMAP.md`](docs/ROADMAP.md).
