# Architecture

Level 2 of the [documentation index](README.md). The technical shape of the server: its building blocks, the data model of the core, how changes are announced, and the side services (agent endpoint, metrics, traces). Every file is listed in the [atlas](atlas.md); the main paths are in [`AGENTS.md`](../AGENTS.md#key-paths).

## Overview

A modern, proto-first POC rebuilding the conceptual core of **Goéland** (territorial
administrative case management) as a clean, durable domain model:

> a graph of durable business **subjects**, linked by **typed relationships**,
> animated by chronological history, protected by rights, and made trustworthy by
> **auditability**.

It implements the **transversal core** (subjects, governance, relationships, audit,
internal users, reference data administration) and the domains built on it: **Document**
(a modern GED entity), **Actor** (external persons & organizations), **Case** (the affaire),
**Thing** (parcels, buildings… with LV95 PostGIS geometry), **Timeline** (case follow-ups),
**Org units**, **Tasks**, **Circulations**, **Access** (grants and security groups), **Case
export**, **Retention**, **AI proposals**, the **citizen portal**, **Notifications** and
**Letter templates** ([DOMAINS.md](DOMAINS.md)) — keeping the proto-first Go / gRPC /
ConnectRPC / PostgreSQL approach and the structural conventions of `go-cloud-k8s-thing` +
`go-mcp-markdown-notes`. The spec v2 §50 scenario runs end to end.

## Architecture at a glance

- **Proto-first** API defined in `proto/goeland/v1/` (one `.proto` per domain: core, document,
  actor, case, thing, timeline, orgunit, task, circulation, access, export, retention, proposal,
  portal, notification, lettertemplate), generated with **buf** into `gen/`.
- **ConnectRPC + Vanguard**: each service is a Connect handler wrapped in a Vanguard
  transcoder — reachable over Connect, gRPC and gRPC-Web on the RPC path, **and** as
  REST/JSON via `google.api.http` annotations (documented in the generated OpenAPI).
- **protovalidate** enforces request validation at the edge (declarative rules in the proto).
- **pgx (raw SQL)** with `db:"..."` struct tags and named row scanning — no ORM.
- **Bundleable module pattern** (`internal/<domain>/module`): each domain exposes
  `VanguardServices()` so it can run standalone or be composed into one shared
  `http.Server` / DB pool / transcoder / auth verifier.
- **Embedded, dbmate-compatible migrations** (numbered, commented).
- **Transactional outbox**: every change is announced to background consumers (search index,
  notifications, ...) reliably, through a table written in the same transaction; see
  "Change events" below.
- **PostGIS** from the first migration: things carry a `geometry(Geometry, 2056)` (LV95)
  column with a GIST index (migration `0016`).
- **Auth** goes through `internal/authadapter` (JWT from `go-cloud-k8s-auth` +
  personal access token introspection, plus the `dev` and `demo` modes).
- **Embedded web UI**: a **Vue 3 + Vuetify 4** SPA (`cmd/goeland-server/goeland-front`,
  Vite/bun) `//go:embed`ded into the binary and served at `/` — every domain is exercisable
  end-to-end from the browser (search/create/detail/edit + lifecycle actions, plus read-only
  governance & audit); see [FEATURES.md](FEATURES.md) and [FRONTEND.md](FRONTEND.md).


## Domain model

Transversal core (`internal/core`):

| Table                  | Purpose |
|------------------------|---------|
| `subject_kind`         | Controlled list: CASE, DOCUMENT, THING, ACTOR, USER, ORG_UNIT, GROUP |
| `subject_ref`          | Canonical identity of every subject (one row per Case/Document/Thing/Actor) |
| `record_metadata`      | 1:1 governance: ownership, confidentiality, soft-delete, locking, versioning |
| `audit_event`          | Append-only probative history (written on every mutation) |
| `outbox_event`         | One announcement per audit event, delivered to the consumers then purged (GLD-028) |
| `relationship_type`    | Catalogue of allowed typed edges (with source/target kind constraints) |
| `subject_relationship` | Actual typed, validated, soft-deletable graph edges |

Document component (`internal/document`), a first-class subject (`document.id` **is** a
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

Actor component (`internal/actor`), also a first-class subject (`actor.id` **is** a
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
and writes an `audit_event`. Finalizing makes the current version immutable; locking the governance
record makes the whole document immutable.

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
  search indexer     notifications       AI assistant      NATS / Kafka bridge
  (planned)          (GLD-102)           (possible)        (if other apps subscribe)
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
  up after 10 attempts. Consumers (`outbox.Consumer`) must therefore be idempotent.
- **Visible and recoverable.** Administration › Outbox shows the pending, given-up and kept
  events, each consumer's failures and the last errors, and replays given-up events
  (`GET /api/outbox`, `POST /api/outbox:replay`, administrators only).
- **First business consumer: the notifications** (GLD-102, `internal/notification`). The consumer
  `notifications` turns a task, share or citizen timeline event of a case into one `notification`
  row per recipient (unique on audit event and recipient, so a redelivery adds nothing; never the
  operator but a citizen's own filing acknowledgement, never someone without READ on the case, never an event older than an hour). A sender
  loop on every replica leases the unsent rows (`SKIP LOCKED`) and mails them over SMTP with the
  case's reference, title and stable link, retrying with growing delays before giving up; the
  table is both the queue and the log, read in the application and purged after 90 days. With
  `GOELAND_NOTIFY_SENDER=worker` the servers only write the rows and `goeland-server notify`
  (`internal/app/notify_cmd.go`, one pass for cron or a timer, or `-watch`), run as a
  process of its own, sends them, the only process holding the relay's credentials; it shares
  the settings readers and database startup of `internal/platform` with the server (GLD-112,
  GLD-114, PRODUCTION_READINESS §7).
- **Subscriptions and digests** (GLD-111). An employee follows, for itself only, a case (READ on
  it) or every case of a type, for the events it ticks (new or validated timeline entry,
  document added, status, task, circulation or citizen answer, new case of the type). The same
  consumer adds a `SUBSCRIPTION` row per subscriber after the rows by role (one per event and
  person, the role's winning), checking READ, or the level a timeline entry's visibility needs;
  a subscription never reaches an event older than itself.
  The bell shows it at once; its mail is a digest row, due at the end of the person's period
  (`notification_digest`, 24 h at 07:00 Europe/Zurich by default, 1 h to a week), and the sender
  claims a person's due digest rows together and mails them as one message grouped by case,
  re-checking READ first (a case whose access was withdrawn meanwhile is skipped).
- **Short-lived.** Delivered events are purged after `GOELAND_OUTBOX_RETENTION_DAYS` (default 7);
  the audit, not the outbox, is the permanent history. This is not event sourcing: the tables
  remain the truth.

Settings: `GOELAND_OUTBOX_RETENTION_DAYS` (1-365, default 7), `GOELAND_OUTBOX_POLL_SECONDS` (default
5), `GOELAND_OUTBOX_LOG=true` to log every event. The notifications (GLD-102) are the first business
consumer; the search indexer (a Meilisearch trial, for typo-tolerant search over descriptions and
document content) is the next one. A message broker such as NATS or Kafka would be one more
consumer, not a replacement: the outbox is what makes publishing to it reliable.


## Project structure

The main directories (every file is in the [atlas](atlas.md); the paths a contributor needs most are in [`AGENTS.md`](../AGENTS.md#key-paths)):

```
proto/goeland/v1/        core.proto, document.proto, actor.proto, case.proto, thing.proto, timeline.proto, orgunit.proto, task.proto, circulation.proto, access.proto, export.proto, retention.proto, proposal.proto, portal.proto, notification.proto, lettertemplate.proto  (API contract)
gen/goeland/v1/          generated Go + ConnectRPC          (do not edit)
api/openapi/             generated OpenAPI (goeland.swagger.yaml, from google.api.http)
internal/version/             build/version metadata
internal/platform/            foundation, no domain: envconf (settings), dbrun (pool, DB wait, transport),
                         observability (probes, metrics, traces), httpserver (middlewares, CSP, SPA, bearer
                         check, REST routes), requestid, apperr (sentinel errors), sqlkit (transactions,
                         capped pages, sorting, text search, page tokens, batches), rpckit (strict JSON,
                         error mapping, timeout, wire helpers), outbox (worker, status, replay), agentctx,
                         ooxml (Word documents edited at the byte level), gotenberg (DOCX to PDF)
internal/archtest/            the layer test (TestImportLayers, TestThinCommands; GLD-113, GLD-115)
internal/authadapter/         JWT + PAT + dev token verification (tokens of go-cloud-k8s-auth)
internal/rights/              evaluation of rights: levels, effective access, read filter, Authorizer, scopes, access log
internal/core/                transversal domain: model, sql, storage, service, mappers, connect_server
  └── module/            bundleable module + embedded migrations (owns schema bootstrap)
      └── db/migrations/  0001..0052 (dbmate format)
internal/document/            document domain (reuses core primitives)
  └── module/            bundleable module (schema owned by core)
internal/blobstore/           content-bytes contract (Put/Get/Delete) + Chain; filestore/ = local implementation,
                         s3store/ = S3-compatible (Garage), blobstoretest/ = conformance suite
internal/actor/               actor domain: persons & organizations (reuses core primitives)
  └── module/            bundleable module (schema owned by core)
internal/casefile/            case (affaire) domain: case types, status lifecycle, search
  ├── guard/             the closed-case rule the lower domains apply (guard rank, GLD-117)
  └── module/            bundleable module (schema owned by core)
internal/thing/               thing (objet) domain: parcels, buildings, LV95 PostGIS geometry
  └── module/            bundleable module (schema owned by core)
internal/orgunit/             organizational units: tree, dissolution, unit types
  └── module/            bundleable module (schema owned by core)
internal/circulation/         case circulations: recipients by step, answers in the timeline
  └── module/            bundleable module (schema owned by core)
internal/task/                case tasks: assignment history, lifecycle, "my tasks"
  └── module/            bundleable module (schema owned by core)
internal/timeline/            case timeline (suivis): drafts, validation, corrections, cited documents
  └── module/            bundleable module (schema owned by core)
internal/access/              grants and security groups (the effective level is computed in internal/rights)
  └── module/            bundleable module (schema owned by core)
internal/caseexport/          case export: background ZIP archives (manifest + blobs), worker, expiry
  └── module/            bundleable module (schema owned by core) running the export worker
internal/lettertemplate/      letter templates: Word letters with fields, versions, letters produced on a case
  └── module/            bundleable module (schema owned by core) + letter and PDF routes
internal/retention/           retention of closed cases: policies, snapshot at closing, legal holds, due list
  └── module/            bundleable module (schema owned by core)
internal/aiaction/            the ai_action records of the AI proposals (guard rank, GLD-117)
internal/proposal/            AI proposals decided by a person (accept runs the domain helpers)
  └── module/            bundleable module (schema owned by core)
internal/notification/        notifications: outbox consumer, SMTP sender, subscriptions and digests
  └── module/            bundleable module (schema owned by core) + sender loop
internal/portal/              citizen view: requests, shares with the requester, answers, portal accounts
  └── module/            bundleable module (schema owned by core)
internal/demodata/            synthetic demo generator through the API, the demo marker and story clock
internal/mcpserver/           MCP endpoint of the demo: tools calling the REST API in-process
internal/legacyimport/        one-shot legacy data import (set-based, deterministic ids, provenance)
internal/integration/         env-gated PostgreSQL integration tests (migrations, every domain, rights and read filter)
internal/app/            server application: pool, migrate or verify the schema, wire modules onto one shared
                         transcoder; the commands and the end-to-end tests (GLD-115)
  ├── server.go          the wiring; the out-of-proto routes are each module's MountHTTP
  └── frontend_config.go GET /config for the SPA
cmd/goeland-server/      the command line (main.go) and the SPA embed, handed to internal/app
  └── goeland-front/     Vue 3 + Vuetify 4 SPA (Vite/bun); dist/ is //go:embed'd (gitignored)
cmd/doccheck/            documentation checker (GoDoc coverage + exact atlas inventory + links)
cmd/goeland-import-orgunits/  optional import of the legacy org unit tree (structure only, dry run by default)
cmd/goeland-import/      one-shot legacy data import into a brand-new local database (internal/legacyimport, docs/IMPORT_MAPPING.md)
.github/workflows/       CI gate, Trivy CVE scan, image build/scan/publish, binary release
docs/                    README.md (index by subject), DOCUMENTATION.md (doc contract), PRODUCTION_READINESS.md (deployment contract), RETENTION.md (retention and disposition), DEMO_SCRIPT.md (synthetic demo), one page per subject
```

## Implementation notes

**Transactional outbox (GLD-028, delivery in `internal/platform/outbox`):** `core.InsertAuditEventTx` also writes an `outbox_event` (one per
audit event, same transaction, reference-only payload, `pg_notify` on `outbox.Channel`), so a new
mutation announces itself as long as it writes its audit — never insert into `audit_event` another
way. `outbox.Worker` (started by `serve` on every replica, built in `internal/app/outbox.go`)
delivers to the registered `outbox.Consumer`s at least once and in no guaranteed order: a consumer
reads the current state of `SubjectID` and must be idempotent. Failures retry with a growing delay and
are given up after `outbox.MaxAttempts`; administrators see and replay them (Administration ›
Outbox, `GetOutboxStatus` / `ReplayOutboxEvents`). New consumers (search indexer, notifiers, a
NATS/Kafka bridge) register in `buildOutboxWorker`.

**Agent endpoint (GLD-097):** `internal/mcpserver` serves the Model Context Protocol at
`/mcp/{user}` (official Go SDK, stateless JSON) when `GOELAND_MCP_ENABLED=true`, which `loadConfig`
refuses outside demo mode: an agent never reaches real data. Its tools (`internal/mcpserver/tools.go`) call the
REST API in-process with the demo user's token (no SQL, no business rule) and compact the answers
for an agent. Every such request carries `agentctx.WithOrigin`, which no HTTP client can set:
`core.InsertAuditEventTx` adds `"via": "MCP"` to the audit metadata, the timeline marks the entry
(`metadata.origin = AGENT`, chip in the SPA), refuses an agent's change to a person's draft and
keeps validating and locking to a person. The proposal tools (`propose_task`, `propose_link`,
`propose_circulation_answer`, GLD-030) record the client the agent connected with (`mcpClient`:
initialize parameters, else its User-Agent; `agentctx.WithClient`). A new tool reuses the API and
stays read-only, writes drafts or makes proposals a person decides; `TestDemoSeed` drives the
endpoint (`checkMCP`, `checkMCPProposals`).

**Metrics (GLD-010):** `internal/app/metrics.go` (request metrics in `internal/platform/httpserver/httpmetrics.go`) serves Prometheus metrics on their own
listener (`GOELAND_METRICS_ADDRESS`, off when empty, never the public port). Requests are labelled
by RPC (`httpserver.Route.procedure`, REST and Connect alike) or mux pattern — never a URL, id or user;
the middleware wraps the mux directly (it reads `request.Pattern`) and keeps the path read before
serving (the transcoder rewrites it). Backlogs (outbox, case exports, notification mails) are read at scrape time. A
new metric keeps bounded labels. Traces (`internal/platform/observability/tracing.go`, the request span in `internal/platform/httpserver/tracing.go`) are off unless an OTLP
endpoint is set (`OTEL_EXPORTER_OTLP_ENDPOINT`): the request span is renamed by the metrics
middleware after the RPC, SQL queries are child spans (statement only, never arguments), and the
`observability.NewTraceLogHandler` adds `trace_id` to logs written with a context (`log.InfoContext`). Spans never
carry a URL, a query string or a request body.

**What `core` keeps (GLD-117):** the subjects, their governance, the audit and the relationship
graph; the internal users and roles (their RPCs are `CoreService`'s, and they write USER subjects
and their audit; moving them out means splitting the service, an API break for little gain); and
`EnsureLiveOrgUnitTx`, applied by `core`'s own governance. Its toolkits are in `internal/platform`,
the evaluation of rights in `internal/rights`, and the rules a domain owns but lower domains apply
at the guard rank (`internal/aiaction`, `internal/casefile/guard`), never in `core`.

## Design rules honoured

Explicit domain model (no generic EAV); JSONB only for secondary data; critical
fields as typed columns; non-destructive deletes; every mutation writes an audit
event; every relationship is typed and validated; boring, explicit, testable API.
