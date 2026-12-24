# Goéland POC Roadmap — archive

The closed tasks of the [roadmap](ROADMAP.md): done and released (`[x]`) or dropped (`[-]`, the
entry says by what), under the section they belonged to, with the section's text. A task moves
here in the change that closes it, at the latest in the release commit that marks it `[x]`
(`make roadmap-check`); `make release-traceability-check` reads both pages. IDs stay unique across
the two pages and are never reused.

## Release history (former « Next action »)

Phase 1b (usable Actor and Case: GLD-035, 036, 037, 025, 038, 039, 014, 040) shipped in
v0.7.0, the Thing slice (GLD-016) in v0.8.0, and the case spine — Timeline (GLD-012), ORG_UNIT
(GLD-041), Task (GLD-026), Circulation (GLD-013) — in v0.9.0, and the post-audit hardening
(GLD-042, GLD-043) in v0.9.1, and the second review hardening (GLD-044) in v0.9.2. Phase 6,
security, is under way: real authorization (GLD-017, in steps GLD-047 to GLD-050) is complete —
roles and grants shipped in v0.10.0, filtering (GLD-049) and the follow-ups (GLD-050) in v0.11.0;
the legacy data import (GLD-051 to GLD-054, a one-shot local load to show the POC on production
data), the behaviour at production volume (GLD-053) and the UI remarks on real data — sortable
lists and detail tables (GLD-055, GLD-056), ordered type pickers (GLD-057) — shipped in v0.12.0;
the sensitive read audit (GLD-033) shipped in v0.13.0; the actor correctness batch (GLD-004,
GLD-005, GLD-007, GLD-060) shipped in v0.13.1; immutable build inputs and the SBOM (GLD-059) and
the case export (GLD-029) shipped in v0.14.0, the reproducible generated code (GLD-008) and the
triaged dependency updates in v0.14.1. The information hierarchy pilot on the actor page (GLD-063),
the strict JSON fix (GLD-065) and the import fixes for phone numbers with a note (GLD-066) and
document families (GLD-067) shipped in v0.15.0; the case page (GLD-068) and the object page with
the City's map (GLD-069) followed the same model in v0.16.0; the labels of unreadable subjects
(GLD-070), the typed-routes warning (GLD-071) and Go 1.27.3 with the dependency updates shipped in
v0.16.1; Echo 4.16.2 (security patch) in v0.16.2; the global search (GLD-064) and the list filters by
period and creator (GLD-074) in v0.17.0; the document page on the same model (GLD-075) in
v0.17.1; the transactional outbox (GLD-028) in v0.18.0; the mobile app bar and quick fixes in v0.18.1; the SPA icons by import (GLD-073), the SPA types
checked against the protos (GLD-072) and observability — Prometheus metrics and OpenTelemetry
traces (GLD-010) — in v0.19.0; retention, legal holds and the transfer to the archives (GLD-076)
in v0.20.0; the elimination of cases, off by default and simulated until enabled (GLD-077), in
v0.21.0; the JWT verification without Echo (GLD-078) in v0.21.1; the migrations separated from
the runtime role (GLD-046) in v0.22.0; Go 1.27.4, pgx 5.12.0 and the SPA updates (security patch)
in v0.22.1; the orphan upload collection (GLD-045), the probative content verification (GLD-021) and
the S3 storage on Garage (GLD-020) in v0.23.0; the synthetic demo generator (GLD-079) with the demo
mode and banner (GLD-085, GLD-081), the document preview (GLD-087), the access log of every subject
(GLD-089), « Mon tableau de bord » (GLD-088), the administration of units and groups by
administrators only (GLD-090) and the users list (GLD-091) in v0.24.0; the user administration with
pre-registration (GLD-093) and the demo's work in progress (GLD-092) in v0.25.0; the demo's
background data (GLD-094) and its systemd deployment in v0.26.0; the places of the demo in QGIS
(GLD-095), the configurable map source (GLD-080) and the MCP server on the demo (GLD-097) in
v0.27.0; the agent's drafts internal by default (GLD-098) in v0.27.1; who rewrites a task
(GLD-099) and the stable case address (GLD-100) in v0.28.0; the AI proposals with human validation
(GLD-030, MCP-2) in v0.29.0; the citizen view (GLD-086, consultation and answer) and the German
demo (GLD-083) in v0.30.0; filing a new request from the portal (GLD-101) in v0.31.0; Go 1.27.5,
x/net 0.64.0 and the SPA updates (security patch) in v0.31.1; the hardening after the v0.25
assessments (GLD-103 to GLD-108) in v0.32.0; the documentation hierarchy (GLD-109) and the
documentation drift audit with its fixes (GLD-110) in v0.32.1; the notifications (GLD-102) in
v0.33.0; the mail sender apart, `goeland-notify` (GLD-112), in v0.34.0; the subscriptions and
digests (GLD-111) in v0.35.0; the code layout (GLD-113 to GLD-115: `internal/` with enforced
layers, `goeland-server notify`, a thin `cmd/goeland-server` over `internal/app`) in v0.36.0;
the split of `core` (GLD-116, GLD-117: toolkits in `internal/platform`, `internal/rights`, a guard
rank for `internal/aiaction` and `internal/casefile/guard`) in v0.37.0; the letter templates (GLD-118 to GLD-120)
in v0.38.0. Next: to be chosen.

## Cross-cutting quality

- [x] **GLD-001 — Documentation quality contract**: adopt the
  [normative contract](DOCUMENTATION.md) in five slices (checker and gates,
  atlas, GoDoc, Protobuf comments, roadmap and guarded release) so drift fails
  `make release-check`, CI and the release workflows.

- [x] **GLD-002 — Requirements v2 review**: v2 adopted as the active spec
  (2026-09-23), v1 kept as history, reconciliation decisions recorded in
  `IMPLEMENTATION_STATUS.md` §3g and this roadmap re-ordered on v2 §48.

- [-] **GLD-003 — Duplicate digest error**: superseded by GLD-023 — uniqueness
  moves to `content_blob` and an identical upload reuses the existing content
  and document instead of failing.

- [x] **GLD-004 — Cross-kind actor update error**: non-empty fields of the
  other kind in `UpdateActor` violate a CHECK constraint and surface as
  `INTERNAL`; reject them as `INVALID_ARGUMENT` in the service. Done 2026-10-14: the update
  reads the actor's kind in its transaction and refuses details of the other kind.

- [x] **GLD-005 — Partial actor rename**: `UpdateActorRequest.display_name`
  is required by validation, which makes the adapter's "empty means unchanged"
  branch unreachable; make it truly optional or document it as required. Done 2026-10-14:
  optional (`IGNORE_IF_ZERO_VALUE`), empty keeps the current name.

- [x] **GLD-006 — Document incoming relationships**: `GetDocument` returned only
  outgoing edges, so the `CASE_HAS_DOCUMENT` links to cases were not shown with
  the document. Needed for "same document in several cases" (v2 §20). The SPA panel
  shows both directions since GLD-053/GLD-056 (`ListRelationships`); done 2026-10-08:
  `include_relationships` returns the outgoing then incoming edges, like the case and
  the actor, checked by the §50 scenario (one document in two cases).

- [x] **GLD-007 — Non-destructive contact replacement**: `replace_contacts`
  physically deletes `actor_contact` rows and the audit event keeps only the
  display name; preserve the replaced contacts (soft delete or before/after
  state), as v2 §35 requires. Model decided 2026-10-14 (user picked every recommendation):
  replaced contacts are ended like addresses (migration `0029`, `ended_at`/`ended_by`), rows
  identical to the new list are kept (contacts and addresses alike, since the SPA replaces both
  on every save), and `ACTOR_UPDATED` records only ended/added counts (no contact values in the
  append-only audit). Done 2026-10-14.

- [x] **GLD-008 — Generated-code reproducibility gate**: add a
  `generated-check` (regenerate, diff `gen/` and `api/openapi/`) to
  `make release-check`; needs network access for the remote OpenAPI plugin. Done 2026-10-14:
  `protoc-gen-go` / `protoc-gen-connect-go` pinned as `go.mod` tools, the OpenAPI plugin at
  v2.31.0, `scripts/check_generated.sh` in `release-check` (the committed files were stamped
  by a locally installed `protoc-gen-go` v1.36.11; now v1.36.12, the module's version).

- [x] **GLD-010 — Observability**: Prometheus metrics and OpenTelemetry traces. The pool
  statistics now shown by the public `/health` move to the metrics endpoint. Decided 2026-10-28,
  in two steps: (1) Prometheus metrics on their own listener (`GOELAND_METRICS_ADDRESS`, off when
  empty, never on the public port): requests and durations per RPC or route pattern (bounded
  labels), the database pool, the outbox and case export backlogs, the Go runtime; (2)
  OpenTelemetry traces (HTTP, Connect, pgx), off unless the standard `OTEL_*` variables name an
  OTLP endpoint, with the trace id in the logs. Both steps done 2026-10-28; spans carry the route,
  never the URL (search text), and SQL spans the statement, never the arguments.

- [x] **GLD-042 — Post-audit hardening** (audit of 2026-09-29, decided 2026-09-30): security
  headers on every response; a shared `core` transaction helper and pgx error-mapping base
  (each domain keeps its own messages); batched hydration instead of per-row queries in the
  case, actor, document, org unit and thing searches; every RPC exercised over REST by an API
  surface test (instead of per-adapter fakes, decided 2026-09-30); Vitest on the SPA's
  pure `utils/` wired into `make front-check` (first step of GLD-009); the SPA entry of
  `AGENTS.md` brought up to date. Deferred: rate limiting (belongs to the ingress, see
  PRODUCTION_READINESS) and the k8s smoke test in CI (manual or nightly workflow later).

- [x] **GLD-043 — Unknown REST query parameter answers 500**: the Vanguard transcoder rejects a
  query parameter that matches no request field with `UNKNOWN` / HTTP 500 (found by the API
  surface test, 2026-09-30; also in Vanguard v0.4.0, whose only option discards such parameters
  silently). A middleware on `/api/` checks the query parameters against the request message of
  the matched REST binding and answers 400 INVALID_ARGUMENT, so a mistyped filter is never
  silently ignored.

- [x] **GLD-044 — Second review hardening** (review `reports/report_20260930_gpt-5.md`, decided
  2026-09-30): the PostgreSQL integration, §50 scenario and API surface tests run in CI against a
  PostGIS service (the same `make release-check`, enabled by `GOELAND_TEST_DATABASE_URL`);
  `audit_event` and `reference_change` refuse UPDATE and DELETE in the database; stale README,
  PRODUCTION_READINESS and IMPLEMENTATION_STATUS passages corrected; `make test` works on a clean
  checkout; the PAT cache is bounded and evicts expired entries; `AUTH_SERVER_URL` must be HTTPS
  outside loopback unless explicitly allowed; `X-Request-ID` is bounded; server configuration
  tests. The CI pinning rule is reworded instead (third-party actions by SHA, GitHub's own on
  their major tag).

- [x] **GLD-058 — Third review follow-ups** (review `reports/report_20261005_gpt-5.md`, decided
  2026-10-08): the documentation had drifted after GLD-049 to GLD-055 while every gate stayed
  green. Done 2026-10-08: PRODUCTION_READINESS limitations (filtering and governed download done;
  sensitive read audit, DDL role and non-probative verification called out), the README (Access
  domain, migrations `0024`–`0027`, package tree, "not built yet"), IMPLEMENTATION_STATUS
  (download route, tests, passages written "until GLD-017") and the actor, task and integration
  package docs; `docs-assert` now derives the latest migration from the repository and requires
  it in AGENTS, README and IMPLEMENTATION_STATUS, ties the download route to `server.go` and
  forbids the removed `GET /download` and "not filtered yet" claims. GLD-006 is fixed in the same
  round; the other findings were already planned (GLD-004/005/007/008/009/010/020/021/033/045/046)
  or became GLD-059 to GLD-061.

- [x] **GLD-059 — Immutable build inputs and SBOM**: pin the Dockerfile and CI service images
  (`oven/bun`, `golang`, `postgis/postgis`) by digest with an update bot (Renovate or Dependabot),
  and publish a license inventory and a CycloneDX SBOM with each release (v2 §43; Trivy can
  produce it in the release workflow). Done 2026-10-14: images pinned by digest, `make
  build-inputs-check`, Dependabot (weekly, grouped; a Go minor stays deliberate; postgis moved by
  hand), `scripts/sbom.sh` in the release workflow (CycloneDX + license table) and BuildKit SBOM
  and provenance attestations on the image. The license inventory surfaced GPL-3.0 for
  `go-cloud-k8s-common-libs`, relicensed MIT by its author in v0.6.4 (2026-10-15).

- [x] **GLD-060 — Relationship rules in the database**: a trigger checking that the source and
  target kinds of `subject_relationship` match its `relationship_type`, as the service does, so
  the legacy import and any future worker that bypass the service cannot write an invalid edge.
  Done 2026-10-14: `trg_subject_relationship_kinds` (migration `0029`, `check_violation`).

- [x] **GLD-078 — JWT verification without Echo**: Trivy flagged two Echo advisories
  (CVE-2026-118651 reverse proxy, CVE-2026-118653 rate limiter; MEDIUM, no fix) in v0.21.0, while
  Goéland only used the JWT checker of `go-cloud-k8s-common-libs/pkg/goHttpEcho` and never ran an
  Echo server. Done 2026-10-29: `pkg/authadapter/jwt_verifier.go` verifies the go-cloud-k8s-auth
  tokens itself (HS512, expiry required, issuer checked, no token content logged), the server reads
  `JWT_SECRET` / `JWT_ISSUER_ID` in its config; the module, Echo and `golang.org/x/crypto` left the
  build, and with them the GO-2026-5932 suppression.

- [x] **GLD-071 — Typed routes warning**: `vue-tsc` warns that vue-router has no `rootDir` for its
  typed routes (review `reports/report_20261014_gpt-5.md`). Done 2026-10-20: the SPA declares its
  routes by hand, so the vue-router Volar plugins for file-based routing were removed instead.

- [x] **GLD-072 — SPA types checked against the proto**: `src/api/types.ts` is written by hand, so
  type-checking proves the SPA consistent with itself, not with the contract. Generate TypeScript
  types from the protos for a CI comparison only (no connect-es at runtime), so a field renamed or
  added in a proto fails `make check` until the SPA follows (review `reports/report_20261014_gpt-5.md`). Done
  2026-10-28: `buf generate` writes protobuf-es proto3-JSON types into `src/api/gen/` and
  `src/api/typesContract.ts` checks each of the 134 hand-written types (fields known and
  assignable, enums equal) under `vue-tsc`; a renamed field, an `int64` typed as a number and a
  missing enum value were each shown to fail. "Added" applies to enum values: the hand types
  keep covering only the fields the SPA uses. It found the `Struct` fields typed too loosely and
  the group, membership and "my tasks" answers sharing a shape the server never sends.

- [x] **GLD-073 — Icons by import**: the SPA loads the whole Material Design Icons font and its
  ~690 KB stylesheet for the few dozen icons it uses; switch to `@mdi/js` SVG icons (Vuetify's
  `mdi-svg` set) so only the icons used are bundled (review `reports/report_20261014_gpt-5.md`). Done
  2026-10-28: a registry (`plugins/icons.ts`) maps the 102 `mdi-*` names to `@mdi/js` paths for
  an SVG default set, a Vitest check keeps it equal to the names the sources use; the build loses
  the font files (~3.9 MB) and half the stylesheet.

- [x] **GLD-109 — Documentation hierarchy** (decided 2026-12-09, before GLD-102): three levels so
  that the first read is short and no detail is lost: a level-0 README for colleagues and decision
  makers (product tone, every claim linked to its evidence) with a French twin, a level-1 index by
  subject (`docs/README.md`), and one level-2 page per subject; `AGENTS.md` keeps the rules and
  points to the page to read before a change; a check that every relative link and anchor resolves
  and that the index links every page.
  Done 2026-12-09 (v0.32.1), step 1: `README.md` / `README.fr.md` rewritten, `docs/README.md`,
  `FEATURES`, `DOMAINS`, `SECURITY_MODEL`, `ARCHITECTURE`, `API`, `FRONTEND`, `DEVELOPMENT` and
  `DEMO` pages made of the moved sections (every line of the former README and `AGENTS.md` checked
  present, reworded or superseded), `AGENTS.md` from 883 to about 450 lines,
  `cmd/doccheck --scope links` (`make links-check`) in `make docs-check`, the hierarchy in
  `docs/DOCUMENTATION.md`. Step 2 (decided 2026-12-09): the closed tasks and the release history
  moved to [`ROADMAP_ARCHIVE.md`](ROADMAP_ARCHIVE.md) (every line checked present),
  `scripts/check_roadmap.sh` (tested) keeps open tasks here and closed ones there, and
  `check_release_traceability.sh` reads both; the atlas is named in `AGENTS.md` as the map to
  search first.

- [x] **GLD-110 — Documentation drift audit** (decided 2026-12-09): a skill that checks on demand
  that what the atlas, the Go and Protobuf comments and the docs say is still what the code does,
  the semantic complement of the mechanical gates (which see paths, presence and links, not
  meaning); run before each release.
  Done 2026-12-09 (v0.32.1), step 1: `.claude/skills/doc-drift-audit/SKILL.md` (scope since the
  last tag by default, parallel areas, every finding verified on both sides, nothing changed
  unasked), named in `AGENTS.md` and `docs/DOCUMENTATION.md`, in the release steps. First run on
  the 127 files changed since v0.31.1: 24 confirmed drifts and one more seen out of scope, among
  them a bug (`THING_UPDATED` recorded an omitted parcel or building as removed). Step 2 done
  2026-12-09: the bug fixed (`keptDetails`) with its test failing before the fix, the 24 texts
  and the same stale message of `pkg/core/storage_roles.go` corrected. A second pass by fresh
  agents on the same scope found 25 more, among them two bugs (an elimination failing on a
  cancelled task, circulation or withdrawn entry, migration 0049; the group read missing from the
  access log) and the document search counting ended links; all fixed with a test failing before
  the fix. The skill now says a pass is a sample and asks for a second one before a release.

## Phase 0 — V2 alignment without regression (v2 §8, §15-23, §57)

- [x] **GLD-022 — Business reference**: `subject_ref.business_ref` +
  `business_ref_namespace`, a partial unique index on `(namespace,
  business_ref)`, a transactional per-namespace allocator (e.g. `2026-001245`),
  exposed on `SubjectRef` and filterable. The display label stays non-unique.

- [x] **GLD-023 — Document / DocumentVersion / ContentBlob**: additive
  migration creating `content_blob` (SHA-256 UNIQUE, storage ref, size, mime,
  `verified_at`) and `document_version` (`version_no`, blob, `is_final`,
  `is_record`, validation stamps, immutable once validated or record), plus
  `document.current_version_id`; backfill the current documents without loss;
  ingestion per v2 §20 with automatic reuse of an existing blob and document
  (decision in §3g); `goeland.v1` evolved in place (`AddDocumentVersion`,
  version listing), SPA migrated, obsolete `document` columns dropped after
  tests; v2 §49 tests (dedup, shared blob across versions, immutability,
  current version, one document linked to several cases).

- [x] **GLD-024 — BlobStore interface**: domain-neutral `pkg/blobstore.Store`
  (`Put` / `Get` / `Delete`, context-aware, v2 §23) with the local
  `pkg/blobstore/filestore` implementation and a `blobstoretest` conformance
  suite, so S3 or an institutional GED can replace it without touching the
  document model.

Exit criteria: every item of v2 §57 is checked in `IMPLEMENTATION_STATUS.md` §0.

## Phase 1 — Case (v2 §24)

- [x] **GLD-011 — Case slice**: `case_type` + `case_file` + `CaseService`
  (proto-first, mirroring Document/Actor) with `business_ref`, open/close
  lifecycle independent of any workflow, the first `CASE`-source relationship
  types including expanded `CASE_HAS_ACTOR_*` roles, a Vue panel and a
  `pkg/integration` lifecycle test.

- [x] **GLD-034 — End a relationship**: an operation that sets `valid_to`
  ("the relationship ended"), distinct from `UnlinkSubjects` ("the edge was a
  mistake"), each with its own audit event (§3g).

## Phase 1b — Usable Actor and Case (review of v0.6.0, 2026-09-24)

Ordered before Thing at the user's request: v0.6.0 could not be used for real work.

- [x] **GLD-035 — Local SSO documentation**: how to run the SPA in `jwt` mode
  against go-cloud-k8s-auth locally (`AUTH_SERVER_URL`, shared JWT settings,
  redirect allowlist and CORS origins; `localhost` and `127.0.0.1` are distinct
  origins), plus a sign-in panel hint when the redirect is refused.

- [x] **GLD-036 — Navigable relationships**: every relationship row links to
  the page of the related subject (case, document, actor), by mouse and
  keyboard.

- [x] **GLD-037 — Subject picker**: the link dialog searches subjects of the
  relationship type's target kind (actors, documents, cases) instead of asking
  for a UUID.

- [x] **GLD-025 — Minimal USER reference** (moved from Phase 4; ORG_UNIT split
  to GLD-041 on 2026-09-24): internal identities recorded from the token (id,
  name, e-mail) as USER subjects so governance and audit show who acted instead
  of a numeric id, the signed-in user's admin scope is visible, and tasks can
  later target users, without the full security model (§3g).

- [x] **GLD-038 — Actor form clarity and typed complements**: explain display
  name versus legal name (RC), rename "contacts" to typed complements (phone,
  e-mail, IDE, VAT, ...), and validate each complement type in the SPA and the
  API (protovalidate + service).

- [x] **GLD-039 — Person minimal identity**: salutation, last name and first
  name for PERSON actors, the minimum to identify and address a person (§3g
  decision of 2026-09-24).

- [x] **GLD-014 — Actor addresses** (moved from Actor follow-ups): `address` +
  M:N `actor_address` typed (head office, branch, correspondence, billing) with
  one principal address (production `acteur_adresse` + `lien_acteur_adresse`),
  and an `ACTOR_BRANCH_OF_ACTOR` relationship for a branch acting as a distinct
  party, in the API and the Actor UI.

- [x] **GLD-040 — Reference data administration**: admin-scoped screens for
  case types, relationship types, organization categories and document types.

## Phase 2 — Thing (v2 §25)

- [x] **GLD-016 — Thing slice**: `thing` + `thing_type` with `thing_parcel`
  and `thing_building` specializations and PostGIS geometry (EPSG:2056, typed,
  GIST-indexed); `CASE_CONCERNS_THING`, `DOCUMENT_REPRESENTS_THING` and the
  land-rights actor roles (propriétaire, locataire, superficiaire, fermier,
  servitude).

## Phase 3 — Timeline (v2 §26-27)

- [x] **GLD-012 — Timeline**: `case_timeline_entry` (COMMENT, OPINION,
  DECISION, REQUEST, RESPONSE, VALIDATION, SYSTEM, AI_PROPOSAL) +
  `timeline_document_link`; a validated or locked entry is immutable and a
  correction creates a new entry. Depends on GLD-011. Scope decided 2026-09-29:
  entries belong to the case (not subjects; audited on the CASE subject),
  DRAFT → VALIDATED | LOCKED | WITHDRAWN, explicit `corrects_entry_id`, business
  `occurred_at`, the linked document version is pinned at validation, linking a
  document also links it to the case, case transitions write SYSTEM entries, a
  case cannot close while drafts remain, authors may validate their own entries
  until GLD-017, `visibility` is stored but not enforced until GLD-017, and
  AI_PROPOSAL stays reserved for GLD-030.

## Phase 4 — Task (v2 §28)

- [x] **GLD-041 — Minimal ORG_UNIT reference**: internal organizational units
  (code, label, parent) as ORG_UNIT subjects that tasks and circulations can
  target and that `record_metadata.owner_org_id` can name; split from GLD-025.
  Scope decided 2026-09-29 from the production structure (aggregates only: one
  tree of 738 units, depth 7, 7 official types, dissolved units kept, 1.7M
  case ↔ unit role links): `pkg/orgunit` + `OrgUnitService`, administrable
  `org_unit_type` (7 seeded types), `org_unit` (label unique among live
  siblings, non-unique abbreviation — revised the same day: the production
  abbreviation is inherited by sub-units, 111 values for 738 units — immutable
  `external_ref` of the source, parent without cycles, functional e-mail,
  dissolution instead of deletion), mutations `goeland:admin` only; `CASE_HAS_ORG_UNIT_LEADER`,
  `_MANAGER` and `_PARTICIPANT` relationship types; `owner_org_id` becomes a
  typed foreign key; SPA tree + detail, picker and governance label; an
  optional local import script of the real tree (code, label, type, parent,
  state only; nothing committed). User ↔ unit membership is deferred to GLD-026.

- [x] **GLD-026 — Task**: `case_task` independent of any workflow, assigned to
  a USER or ORG_UNIT, with deadlines, completion and a reassignment history.
  Depends on GLD-011, GLD-025 and GLD-041. Scope decided 2026-09-29 (the legacy
  system has no task entity): tasks belong to the case (not subjects; audited on
  the CASE subject), administrable `task_type`, OPEN → IN_PROGRESS → DONE |
  CANCELLED (reason) and reopen with a reason, one assignee (user or unit) or
  none, `case_task_assignment` history, `origin` (MANUAL now; CIRCULATION,
  WORKFLOW, AI reserved), a case cannot close with open tasks, completion and
  cancellation write SYSTEM timeline entries; user ↔ unit membership
  (`USER_MEMBER_OF_ORG_UNIT`), `SearchUsers` and a "my tasks" view (mine and
  my units').

## Phase 5 — Circulation (v2 §29)

- [x] **GLD-013 — Circulation**: parallel recipients composed of tasks,
  responses (FAVORABLE, UNFAVORABLE, COMMENT, NOT_CONCERNED, NEED_MORE_INFO),
  deadline and completion; a significant response creates a timeline entry.
  Depends on GLD-012 and GLD-026. Scope decided 2026-09-29 from the production
  structure (aggregates only: 134k circulations, 3.1 recipients on average, 60%
  with several ordered steps, a "for information" copy on almost every one):
  each recipient (user or unit) gets a task (origin CIRCULATION) managed by the
  circulation; recipients are grouped in steps, a step opens when the previous
  one has fully answered; every response completes its task and writes a
  locked RESPONSE timeline entry; the last response completes the circulation
  with a SYSTEM summary entry; cancelling cancels the open tasks; overdue is
  computed (no EXPIRED status, late responses accepted, automatic expiry with
  GLD-028); "for information" recipients deferred until notifications exist.

Exit criteria for Phases 1-5: the v2 §50 scenario steps 1-25 run end to end,
covered by an integration test.

## Phase 6 — Security (v2 §32, §34)

- [x] **GLD-017 — Real authorization** (umbrella of GLD-047 to GLD-050; model decided
  2026-09-30 from the profile of the legacy rights, see IMPLEMENTATION_STATUS §3j): levels
  READ < CONTRIBUTE < MANAGE < FULL_CONTROL, no deny level; grants on any subject (CASE,
  DOCUMENT, ACTOR, THING, ORG_UNIT) to a USER, a GROUP or an ORG_UNIT (covering its sub-units);
  the most specific grant wins — personal, then the caller's groups (highest), then the nearest
  unit, then an application role covering a kind, then the baseline (READ unless confidential,
  `confidentiality_level` >= 2, where no administrator bypass applies); a subject always keeps
  a FULL_CONTROL grant. No live inheritance between a case and its documents: attaching a
  document needs READ on it and CONTRIBUTE on the case and never changes its confidentiality; a
  document deposited from a case copies the case's grants and level once. `Can(ctx, user,
  action, subject)` behind a `core` interface (Casbin/OpenFGA may sit behind it later).

- [x] **GLD-047 — Application roles in Goéland**: `app_role` (ADMIN seeded) and an audited,
  non-destructive `app_user_role` history; `goeland:admin` comes from the ADMIN role, never
  from the token (the auth server's `IsAdmin` is ignored); first administrators from
  `GOELAND_BOOTSTRAP_ADMINS` (user ids, applied on their next request, audited); the last
  administrator cannot be revoked; role administration in the SPA.

- [x] **GLD-048 — Grants and groups**: `access_grant` (typed grantee, level, grantor, reason,
  revocation kept as history, audited on the subject), GROUP subjects with members, the
  `Authorizer` evaluating the precedence above, checks on every mutation and single read of
  the five subject kinds, creator FULL_CONTROL and owner unit MANAGE at creation (backfilled
  for existing subjects), kind-wide roles (ACTOR_MANAGER, THING_MANAGER), "Accès" panel.
  Done 2026-10-01; org unit edits stay with administrators (their grants and memberships use
  the model), searches and lists are filtered in GLD-049.

- [x] **GLD-049 — Filtering and confidentiality**: searches and lists filtered by a shared
  SQL access predicate (pagination stays exact), confidentiality applied, the search ceiling
  derived server-side, downloads through a document or version instead of a raw `?ref=`,
  timeline visibility applied (INTERNAL needs CONTRIBUTE, RESTRICTED needs MANAGE), the
  automatic document reuse of GLD-023 revisited against read rights (§3g). Done 2026-10-01:
  `core.ReadableSQL` + `core.Viewer` on the case, document, actor, thing, org unit (search and
  tree), group, business-reference and relationship lists; `GET /api/documents/{id}/content`
  (`?versionId=`) replaces `/api/documents/download?ref=`. Left as they are: the labels of the
  ancestors and children on an org unit page and of the documents cited by a timeline entry
  (closed by GLD-070).

- [x] **GLD-050 — Authorization follow-ups**: default grants per case type (placeholders
  creator and creator's unit); the two go-cloud-k8s-auth findings fixed or explicitly
  accepted in that repository (accounts linked by e-mail without the identity provider's
  `email_verified`, user list visible to every authenticated user); unknown JSON body fields
  rejected or kept lenient by an explicit decision (unknown query parameters answer 400,
  GLD-043). Done 2026-10-01 (decided with the user): a case type carries a minimum
  confidentiality and a template of grants (users, groups, units, and CREATOR_UNITS — the
  creator's direct units), copied once at creation (`core.ApplyDefaultGrantsTx`, migration
  `0024`, `SetCaseTypeDefaultGrants`, SPA Administration → Types d'affaire); go-cloud-k8s-auth (0a829b5)
  links by e-mail only when the provider asserts it verified (never for Microsoft) and refuses
  the login otherwise, and keeps the user directory for administrators; request bodies with an
  unknown field answer 400 on REST and Connect (`core.StrictJSONOption`,
  `core.NewStrictJSONCodec`).

- [x] **GLD-033 — Sensitive read audit**: `access_audit_event` for
  READ_SENSITIVE, DOWNLOAD and EXPORT on sensitive scopes, distinct from the
  mutation audit. Model decided 2026-10-14 (IMPLEMENTATION_STATUS §3j); done 2026-10-14:
  migration `0028` (append-only), `core.Authorizer.AuditedRead` on the five `Get*` RPCs and a
  confidential case's timeline, DOWNLOAD with the version served, refusals recorded, fail
  closed; `CoreService.ListAccessAuditEvents` for administrators (SPA Administration → Accès
  sensibles) and FULL_CONTROL holders (Accès panel → Journal des accès sensibles), labels only
  when readable. Retention stays an open production item.

- [x] **GLD-070 — Labels of unreadable subjects** (review `reports/report_20261014_gpt-5.md`,
  decided 2026-10-20): the labels left out of GLD-049 — the documents cited by a timeline entry and
  the ancestors and children on an org unit page — were shown without a read check, so a reader of
  a case saw the title of a confidential document it cites. A cited document the caller may not
  read keeps its link but loses its label (the SPA shows « Document restreint »), an unreadable
  ancestor keeps its place in the path without its name, and unreadable children are left out like
  in the tree (`core.Authorizer.Unreadable`, the predicate of `core.ReadableSQL`). Done 2026-10-20,
  checked over HTTP by the API surface test.

## Phase 7 — Provenance, outbox, export (v2 §36-38, §51)

- [x] **GLD-027 — Provenance**: `subject_provenance` (source system, source
  id, import batch); legacy IDs are provenance, never the new UUIDs. Shipped with
  the legacy import (GLD-051, migration `0025`) in v0.12.0.

- [x] **GLD-028 — Transactional outbox**: `outbox_event` written in the same
  transaction as the mutation and its audit event (v2 §38 event list); from
  then on the v2 §54 "mutation + audit + outbox" criterion applies. Built 2026-10-27 with the
  decisions of the same day: one event per audit event, written by `core.InsertAuditEventTx` (every
  mutation covered by construction, the audit type as event type), a reference-only payload; one
  worker per replica (`core.OutboxWorker`, `FOR UPDATE SKIP LOCKED` with a lease, woken by
  `pg_notify`, 5 s poll) calling every consumer, at least once, retries 10 s ×6 up to an hour, given
  up after 10 attempts; delivered events kept `GOELAND_OUTBOX_RETENTION_DAYS` (default 7); an
  « Outbox » administration tab with the state, the consumers and « Rejouer »
  (`CoreService.GetOutboxStatus`, `ReplayOutboxEvents`). Migration `0034`. No business consumer yet:
  the search indexer and the notifiers come next. Released in v0.18.0.

- [x] **GLD-029 — ExportCase**: JSON + blobs in a ZIP (case, timeline, tasks,
  circulations, relationships, documents, versions, blob metadata and hashes,
  audit summary, provenance, retention), each blob stored once. Model decided 2026-10-14
  (IMPLEMENTATION_STATUS §3j): MANAGE, contents filtered with withheld counts, every export
  audited, all versions, background job. Done 2026-10-14: migration `0030` (`case_export`),
  `CaseExportService` (request, get, list), `pkg/caseexport` worker (`SKIP LOCKED`, retry,
  expiry), `GET /api/case-exports/{id}/content`, SPA panel on the case page, §50 step 31.

- [-] **GLD-032 — Retention policy**: `retention_policy` + `subject_retention` evolving
  `record_metadata.retention_until` / `sort_final` without breaking them, and a governed, proven
  disposition path (§3g). Superseded 2026-10-28 by GLD-076 (built) and GLD-077 (elimination), so
  the delivered part could be released; decisions recorded in both.

- [x] **GLD-076 — Retention, legal holds and transfer to the archives** (decided 2026-10-28): the
  case is the unit (its documents follow it; actors and things out of scope); the
  `retention_policy` catalogue (duration, final disposition ARCHIVE / DESTROY / REVIEW, legal
  basis; example policies until the City archives give the real schedule) and a default policy
  per case type; the retention snapshotted at closing (Europe/Zurich days) and ended at reopening;
  legal holds; the due list; the application to closed cases in audited batches; the
  RECORDS_MANAGER role (`goeland:records`). Disposition bordereaux: prepared by a records manager,
  each case approved by a holder of MANAGE on its live owning unit (or on the case without one),
  never by the preparer; an executed transfer builds the complete package (GLD-029 format, system
  view without read filter, records managers only, every download logged, 90 days), records
  EXPORT, freezes the case (ARCHIVED) and keeps the manifest and its SHA-256 as proof.
  `retention_until` / `sort_final` stay as read-only V1 fields. Reference: `docs/RETENTION.md`.

- [x] **GLD-077 — Elimination of cases** (decided 2026-10-28): executing a DESTROY bordereau
  deletes the document bytes no longer referenced elsewhere, blanks the case's texts (title,
  description, timeline bodies, task texts, document titles and metadata) and replaces the
  business data of its audit states by a marker, through controlled exceptions to the immutability
  triggers, keeping a minimal notice (reference, type, dates, policy) and the permanent proof
  (DISPOSED). Also: rebuilding a failed or expired transfer package of an ARCHIVED case. Decided
  2026-10-29: the elimination is off unless the deployment sets `GOELAND_DISPOSAL_ENABLED=true`;
  otherwise it is only simulated (a rolled-back run reporting what each case would lose).

- [x] **GLD-030 — AI proposals with human validation (MCP-2)**: `ai_action` trace
  (model, prompt template, inputs, output, PROPOSED / validated / rejected) and
  proposal flows for timeline entries, tasks and relationships; no free SQL,
  no silent mutation; read-and-propose tools shaped for a future MCP server.
  Scoped 2026-12-03 with the product owner, after MCP-1 (GLD-097):
  - **Model:** one `ai_action` table (v2 §40, migration `0044`), independent of MCP so a future
    internal AI component uses it too: case, action type, channel (`MCP`), the client the agent
    connected with and the model it declares (untrusted, shown as declared), the agent's rationale,
    the proposed payload, what was finally applied, status PROPOSED → ACCEPTED | REJECTED | EXPIRED,
    who it was proposed for and who decided, when and why. The spec's `validated_by` /
    `rejected_by` become one `decided_by` with the status.
  - **Proposals (the agent never mutates):** a task (type, title, description, assignee, due
    date), a typed link between the case and a document, actor or thing, and a drafted answer to a
    circulation for its recipient (opinion and text). Only a request carrying
    `core.WithAgentOrigin` may propose (no HTTP client can), with CONTRIBUTE on the case; an answer
    is proposed only for a circulation step addressed to the user the agent acts for.
  - **Acceptance:** a person accepts, after editing the pre-filled proposal if needed, or rejects it
    with a reason. Accepting runs the real action through the domain's transactional helpers
    (`task.CreateTx`, `core.LinkSubjectsTx`, the circulation answer) as that person and with that
    person's rights, in the same transaction as the status change; the trace keeps both the
    proposal and what was applied. Audited on the case (`AI_PROPOSAL_CREATED`, `_ACCEPTED`,
    `_REJECTED`, `_EXPIRED`); closing the case expires its pending proposals.
  - **Timeline drafts** (MCP-1) stay as they are and also leave an `ai_action` row (TIMELINE_ENTRY),
    accepted when a person validates the draft, rejected when it is withdrawn. The reserved
    AI_PROPOSAL entry type is retired in favour of `ai_action` (reconciled in
    IMPLEMENTATION_STATUS §3g); v2 §50 steps 26-27 run on a proposal.
  - **Where people see them:** a « Propositions de l'assistant » card on the case page, and a count
    and list in « Mon tableau de bord » of the proposals the user may decide.
  - **Agent tools:** `propose_task`, `propose_link`, `propose_circulation_answer`; `get_case` shows
    the pending proposals and the agent reads what became of its own.
  - **Done 2026-12-03:** `ProposalService` (`pkg/proposal`, migration `0044`), the timeline draft
    trace and the expiry at closing; the MCP tools above plus `proposal_catalogue` (task types and
    link types of a case), the client recorded from the MCP initialize parameters or the User-Agent;
    the case page card and the « Propositions de l'assistant » tab of the dashboard (accept after
    editing, reject with a reason). Tests: `TestAIProposals`, `TestAgentDraftTrace`,
    `TestAPISurface`, and steps 26-27 through MCP in `TestDemoSeed`.

## Real-data import (MSSQL replica → POC)

Loading the POC is a transform from the legacy-shape replica, not a copy.
Subject IDs are deterministic (`UUIDv5(namespace, "<kind>:<legacyId>")`) so
reruns are idempotent and relationships can be rebuilt later; GLD-027 records
the legacy IDs as provenance. Profiling stays aggregates-only. The rules and the
runbook live in [IMPORT_MAPPING.md](IMPORT_MAPPING.md); real data stays local.

- [x] **GLD-051 — Import framework** (started 2026-10-01): `cmd/goeland-import` from the
  replica into a brand-new local database rebuilt on every run (`scripts/import_rebuild.sh`),
  deterministic UUIDv5 ids, provenance and one `import_batch` marker per run (GLD-027 pulled
  forward), set-based loading, a counts-only rejects report, dry run by default.

- [x] **GLD-052 — Import wave 1**: employees (`app_user`, unit membership), org units, security
  groups, case types, cases with status and confidentiality, grants, actors with contacts and a
  correspondence address, and the actor, employee and unit roles on cases.

- [x] **GLD-053 — Behaviour at production volume**: measure searches, the read filter, pagination
  totals and detail pages on the imported data (~610k subjects, ~2.4M grants, ~2.8M
  relationships) and fix what does not hold (indexes, estimated totals, ...). Done 2026-10-01:
  totals counted up to 10 000 (`total_size_capped`, `core.CappedPageSQL`), governance joined
  through a LATERAL subquery so scans follow the sort index (migration `0026`), `jit=off` and
  `plan_cache_mode=force_custom_plan` on the server's connections, relationship panels paged
  ("Charger plus", members of a unit loaded whole): unfiltered case search 2.7 s → 0.04 s, text
  search 0.23 s, a unit with ~125k incoming relationships 0.07 s. After wave 2 (~2.3M
  documents, 81% confidential): document searches scoped to a case or thing are top-level `IN`
  (2 s → 20–90 ms) and the unscoped one counts within a window of the newest 20 000 documents
  (`core.WindowedPageSQL`); with the confirmed document levels every document search takes
  30–120 ms (a table where most rows are unreadable stays the read filter's worst case).

- [x] **GLD-054 — Import wave 2**: timeline entries, document metadata (external reference, no
  bytes), things, links between cases. Done 2026-10-01 (see IMPORT_MAPPING.md): things with an
  approximate location, parcel and building details, documents with their current content known
  by its SHA-256, readers of the confidential documents (levels of the legacy UI, confirmed),
  follow-ups with cited documents and final status, case–thing, case–document, thing–document
  and case–case links, actor roles on things and documents.

- [-] **GLD-018 — Synthetic actor fixture**: a deterministic, fixed-seed
  generator of fake actors matching the profiled real distributions (kind
  ratio, 33-category histogram, contact-type mix); zero PII, committable, used
  by integration tests and demos. Build before GLD-019. Superseded 2026-11-26 by GLD-079, which
  generates every domain, actors included.

## UI feedback on real data (2026-10-02)

Remarks of the product owner after seeing the POC on the imported production data.

- [x] **GLD-055 — Sortable lists**: every list sorts by a click on a column header. The paged
  lists (cases, documents, actors, things, my tasks, the tasks of a case) sort on the server
  (`order_by` on their RPC, a whitelist of fields per list, `core.ParseOrderBy` /
  `core.SortedQueries`, indexes of migration `0027`); the short lists (groups) in the browser.
  Done 2026-10-02: `SortableHeader` (aria-sort, keyboard), 0.04–0.3 s on ~512k cases and ~2.3M
  documents except the document "final" and "type" columns (~1.2 s, few distinct values over the
  whole table). The detail panels (relationships, grants, timeline) keep their order for now.

- [x] **GLD-056 — Sortable detail tables**: the tables inside the detail pages sort by their
  headers too. The relationships of a case, document, actor, thing or unit ("Intervenants,
  documents et sujets liés") are one list in both directions sorted on the server
  (`both_directions` and `order_by` on `ListRelationships`: type, source, target, role detail,
  validity, creation), and so is the reference change log (`order_by` on
  `ListReferenceChanges`); the group members, document versions, catalogues and role holders,
  loaded in full, sort in the browser. The lists without headers keep a fixed order: grants live
  first then by level, unit members by name, circulations newest first. Done 2026-10-08: on the
  imported data the default order takes ~0.1 s for the most linked subject (~124k edges, both
  directions merged from their indexes); a label sort takes 0.03–0.15 s for ~2.5k edges and up
  to ~1.4 s for the 59 subjects above 10k edges (every edge read to sort it).

- [x] **GLD-057 — Ordered type pickers**: every type picker (case, document, thing, task, org
  unit, relationship types, organization categories) lists its entries by label, not by code:
  the catalogue RPCs ordered by `code`, which with the ~325 imported `LEG_<id>` case types and
  ~110 thing types gave an unusable order. Done 2026-10-08: the catalogues are ordered by label
  server-side (code as tie-break; org unit types keep their `sort_order` first), and the case,
  document, thing, relationship type and organization category pickers are searchable
  (`v-autocomplete`, accent- and case-insensitive, Enter picks the first match); the short task
  and org unit type lists stay plain selects.

## Information hierarchy (UI feedback of 2026-10-15)

The detail pages showed every link in one flat paged table, and the technical panels as much as
the business content. The legacy Goéland, ugly as it is, shows the essentials first and unfolds
categories with their counts. Mockup with the decisions:
<https://claude.ai/artifact/YSTg6sZJLfbeqmEdzEUT8g> (synthetic data).

- [x] **GLD-063 — Actor page pilot**: decided 2026-10-15 (IMPLEMENTATION_STATUS §3, information
  hierarchy). A relationship type names the role one end plays (migration `0031`: role, plural,
  end, preposition; seeded types filled, imported roles taken from their legacy name), and the SPA
  titles a group from the subject on screen ("Client des affaires suivantes", "Clients";
  `utils/roleHeadings.ts`). `CoreService.SummarizeRelationships` counts the groups as the caller may
  read them (open cases, split by case or document type); `ListRelationships` filters the other end
  (case state, case or document type, years) and describes it (`include_details`). The actor page
  shows a header (registers IDE and ABACUS linked, main contacts with the Swiss directory, jump
  links with counts), the roles by kind then role (alphabetical; past 10 edges a text filter on
  label and reference, a period for cases and documents and a type when there are several;
  documents unfold by family and things by type, the type column only when types mix) and a "Gouvernance et historique" tab; the app bar
  shows the server version and a richer user menu. Done 2026-10-15; the case, document and thing
  pages follow once the pilot is judged on the real data.

- [x] **GLD-068 — Case page on the GLD-063 model**: a header (reference with its namespace, status
  and type, opening and closing, what is ongoing: open tasks, circulations, draft entries; status
  changes in one menu, deletion in the more menu, jump links), then three tabs: « Déroulement »
  (timeline, tasks, circulations, loaded eagerly since closing needs their counts), « Intervenants
  et pièces » (the roles panel) and « Gouvernance et historique » (access, export, governance,
  audit, raw relationship table). Section titles follow the subject on screen ("Intervenants",
  "Pièces du dossier", "Objets concernés" on a case). Done 2026-10-15.

- [x] **GLD-075 — Document page on the GLD-063 model**: the last detail page in the old layout. A
  header (type, status, finalized / record, confidential; description; official date, current
  version, file format and size, language, external system, creation and creator; download as the
  main action, or the external link), jump links with counts, then its cases, actors and objects by
  role (`SubjectRolesPanel`, « Dans les affaires », « Acteurs », « Objets concernés ») beside the
  versions, and a « Gouvernance et historique » tab (identity, access, integrity, governance, audit,
  raw relationships). Released in v0.17.1.

- [x] **GLD-069 — Object page and Lausanne map**: the object page takes the same header (parcel
  number and commune, EGRID, surfaces / EGID, ECA, RegBL status, LV95 anchor) and tabs, and shows the
  object on the City of Lausanne's maps (`LausanneMap.vue`, OpenLayers and proj4 adapted from the
  City's carte_mn95 application: WMTS plan, cadastral background and 2024 / 2016 orthophotos in
  LV95, a link to open the City's map there). Outside the City's tiles or when they fail, the SVG
  outline stays. The CSP allows `https://tilesmn95.lausanne.ch` (images, capabilities). Done
  2026-10-15.

- [x] **GLD-064 — Global search**: one search field in the app bar over cases (reference, title),
  documents, actors and things, results grouped by kind with counts, only what the caller may read
  (the existing searches first; Meilisearch later), "/" to focus it. Built 2026-10-27:
  `CoreService.SearchSubjects` over `subject_ref` (label and business reference, one per-kind index,
  migration `0032`, 20-200 ms on the 3.1M imported subjects), counts capped at 500, the app bar field
  with grouped suggestions and a results page; every search now matches the start of each word.
  Released in v0.17.0.

- [x] **GLD-074 — List filters by period and creator**: asked on the GLD-064 results page: each kind's
  list with all its filters in a tab, plus periods « du / au » (case opening, document official date,
  record creation for every list) and the creator. Built 2026-10-27: `core.DateRange` /
  `core.RecordFilter` in the four searches, migration `0033` (`created_by` indexes, measured 1-6 ms
  for a creator against up to 100 ms without), shared list components with the filters in the URL. Released in v0.17.0.

- [x] **GLD-067 — Document families lost by the import**: found on the pilot (2,481 documents of an
  organization all typed "Document Goéland"): the import gave the 2.3M documents one generic type
  and ignored the legacy family (`doc_family`, 114 entries, every document has one), the business
  classification of the legacy UI. Done 2026-10-15: each family becomes a document type
  `LEG_DOC_<IdDocFamily>` and the documents take it; with GLD-063 the documents of an actor or a case
  unfold by family. Needs a re-import.

- [x] **GLD-066 — Phone numbers with a note left out by the import**: found on the pilot (an
  organization showed no phone): ~1,460 legacy phone and fax values are a valid number followed by a
  note in parentheses or free text, and the import refused them whole. Done 2026-10-15: the import
  keeps the number and moves the note to the contact label (counted as adjusted); a re-import
  (`scripts/import_rebuild.sh`) brings them in.

- [x] **GLD-065 — Unknown field on a path-parameter route answers 500**: a request body with an
  unknown field answered 400 on `POST /api/cases` but UNKNOWN / HTTP 500 on routes with path
  parameters (`PATCH /api/cases/{id}`, `POST /api/cases/{id}/transition`): Vanguard returns the
  codec's error unwrapped there. Done 2026-10-15: the strict REST codec reports its errors as
  INVALID_ARGUMENT; the API surface test covers both shapes.

## Public demo on synthetic data (decided 2026-11-26)

A demo that can be shown online, to anyone, and the only data a future MCP server (and so an
online model) may see. Every value is generated, never sampled or anonymized from real data;
only aggregate distributions already profiled (kind ratio, category histogram, contact-type mix)
may shape it. The demo takes place in a fictional municipality, « Commune de Goéland-sur-Lac »,
placed on Swiss territory.

- [x] **GLD-079 — Synthetic dataset generator**: a deterministic generator (same content in the
  same order; ids and references allocated by the server) writing through the API as the demo
  users, so the data passes the same validation, rights, audit, outbox and timeline rules as the
  application, and the generator doubles as a regression test of the business API. It refuses a database that is not brand new, like `goeland-import`;
  the generator is committed, never a dump. A language parameter (`--lang`, `fr` by default)
  picks the catalogue holding every generated text (type labels, hero stories, letters, unit
  names, name lists); one database is generated in one language, the structure and seed are the
  same in all of them. Delivered with `fr` and `en` (the SPA already has both). Profiles: `small` (tests), `demo` (online demo),
  `volume` later (set-based, for performance). Content:
  - a reduced catalogue: 8 case types (building permit, opposition / appeal, tree felling,
    advertising sign, public domain occupation, citizen report — a one-off defect fixed by one
    task —, complaints and requests — a recurring grievance followed by several services over
    time —, energy subsidy — the confidential one) plus the generic request, each with a retention policy; 12 document types (request
    form, incoming and outgoing letter, plan, photo, report, decision, service opinion, public
    inquiry notice, opposition, supporting document, internal note) in the existing categories;
  - a few scripted "hero" cases that carry the demo script ([DEMO_SCRIPT.md](DEMO_SCRIPT.md)), and a background of a few hundred
    actors, cases, documents and things so lists, filters, search and counts mean something;
  - a fictional org chart, groups and demo users with different roles (administrator, records
    manager, agent, reader);
  - generated document bytes (small PDFs or texts) stored in the configured blob store;
  - fictional identifiers (commune, parcel numbers, EGRID, EGID, IDE with valid check digits in
    ranges that cannot be real ones), names from generic lists, `@example.ch` e-mails, phone
    numbers in fictional ranges that pass E.164 validation; geometries may come from Swiss open
    geodata (official survey parcels, building footprints) so they match the cadastral
    background, never their real identifiers or owners.

  Progress 2026-11-26: `goeland-server demo-seed -profile small -lang fr|en` (`pkg/demodata`)
  writes the catalogue (relabelling the seeded entries in the demo language), the org chart, seven
  demo users (Alice bootstrapped ADMIN, David RECORDS_MANAGER) and the hero cases §4.1, §4.2 and
  §4.6, as the runtime role in the test (`TestDemoSeed`, both languages). Then, the same day: AI
  photographs and editable GeoJSON places in the repository; story time (each step at a story
  time, the history re-dated by `demo-seed` as the schema owner, explicit references in the story
  year, origin e-mail of the citizen report); the SPA shows a reference with its namespace
  (« SIG 2026-000014 »). Then the heroes §4.3 (recurring complaint, reopened, restricted police
  note), §4.4 (confidential subsidy, sensitive read audited) and §4.5 (two sign cases due since
  2025, one under a legal hold); `TestDemoSeed` checks their dates and the rights they show.
  Then the consultations of the stories (DEMO_SCRIPT §4.7): reads and downloads at story times
  and two refusals, recorded without the 15-minute window (`core.WithEveryAccessLogged`, set by
  `demo-seed` only). Released in v0.24.0 (profile `small`); what remains is GLD-092.

- [x] **GLD-093 — User administration** (asked by the product owner, 2026-11-26, done first): a
  new employee must be ready before their first sign-in. Administrators pre-register a user (the
  authentication service's numeric id, name, e-mail, optionally a unit; `RegisterUser`, audited
  USER_PREREGISTERED, migration `0043`), and every user has an administration page
  (`/admin/users/:id`) with their units, security groups and roles, each change with a reason. The
  identity stays the directory's: the first sign-in completes the user and later ones refresh the
  name and e-mail, so they are not edited in Goéland. With it, the app bar shows « Organigramme »
  (the org units, read only for non-administrators) to everyone and « Groupes » to administrators
  only. Done 2026-11-26.

- [x] **GLD-092 — Demo: ongoing work and background** (split from GLD-079 at the v0.24.0 release):
  cases in progress dated from the generation day (DEMO_SCRIPT §4.8 to §4.12, agreed 2026-11-26):
  tasks open, in progress, overdue, assigned to a user or a unit, reassigned, cancelled, reopened,
  open circulations, so every demo user's dashboard holds today's work; the background of profile
  `demo` (§5); the seeded task, relationship and org unit type labels in English; the places
  edited by the product owner in QGIS. Progress 2026-11-26: the ongoing work (DEMO_SCRIPT §4.8 to
  §4.12, dated from the generation day, deadlines kept by the re-dating), the two security groups
  with their grants, and the English labels of the seeded catalogues; `TestDemoSeed` checks them;
  the task lists show a case reference with its namespace. Released in v0.25.0; what remains is
  GLD-094.

- [x] **GLD-094 — Demo: background data and finishing** (split from GLD-092 at the v0.25.0
  release): the background of profile `demo` (DEMO_SCRIPT §5, a few hundred actors, cases,
  documents and things around the heroes), the places of §4.8 to §4.12 edited in QGIS (provisional
  points today), and the SYSTEM timeline titles of the task module (« Tâche terminée »), still
  French in an English demo. Progress 2026-11-27: profile `demo` (`pkg/demodata/background.go`,
  fixed seed): 314 actors, 413 cases, 1,526 documents and 212 things with the stories, generated in
  about two minutes, chosen by `GOELAND_DEMO_PROFILE` (`scripts/demo_seed.sh`, the systemd reset);
  `TestDemoSeedBackground` runs it capped at two cases per type. The task titles need no change:
  the SPA already shows those SYSTEM entries in the interface language from their metadata (the
  stored title stays the server's French, like every system entry). Released in v0.26.0; what
  remains is GLD-095.

- [x] **GLD-095 — Demo: places edited in QGIS** (split from GLD-094 at the v0.26.0 release): the
  product owner places the things of §4.8 to §4.12 (chalet des Pins, cedar of the Roseraie park,
  Café du Lac terrace, house rue du Midi 7) in QGIS, in `pkg/demodata/geodata/things.geojson`
  (provisional points today). Done 2026-12-01: the 13 things of the stories (5 points, 1 line,
  7 polygons) placed by the product owner; the background things are GLD-096.

- [x] **GLD-080 — Configurable map source**: the thing map is wired to the City of Lausanne's
  WMTS (`utils/lausanneMap.ts`, its origin in the CSP of `headers.go`). Make the source a
  deployment setting: Lausanne (default, unchanged) or swisstopo (`wmts.geo.admin.ch`, native
  LV95 tiles: national map, SWISSIMAGE, official cadastral map; free open data with the
  « © swisstopo » attribution), the CSP following the chosen source. Done 2026-12-02:
  `GOELAND_MAP_SOURCE=lausanne|swisstopo` (announced by `GET /config`); swisstopo's national maps
  (colour, grey), SWISSIMAGE and CadastralWebMap are addressed on the fixed 2056_28 grid without
  reading the 1.9 MB capabilities, so its origin is in `img-src` only; each layer shows its
  producer's credit and the link opens map.geo.admin.ch on the object. The map component is
  `ThingMap.vue`; it now redraws when the geometry changes (it kept the previous object's after
  an in-app navigation between two objects). The systemd demo sample uses swisstopo.

- [x] **GLD-097 — MCP server on the demo (MCP-1)** (scoped 2026-12-02 with the product owner): an
  agent (claude.ai custom connector, Claude Code or Desktop) works in the synthetic demo through
  the Model Context Protocol. Decisions:
  - **Form:** a `/mcp` route of `goeland-server` (MCP streamable HTTP, one transport for every
    client), whose tools call the existing RPCs in-process with the user's token, as `demo-seed`
    does (`handlerTransport`): rights, read filtering, access log and audit apply unchanged; no SQL
    and no business rule in the MCP layer.
  - **Guard (no real data):** the route exists only in `GOELAND_AUTH_MODE=demo` (which already
    refuses a database `demo-seed` did not generate) and with `GOELAND_MCP_ENABLED=true`; dev and
    jwt modes refuse it. Real data needs its own decision (on-premises model, OAuth): MCP-3.
  - **Identity:** one URL per demo user (`/mcp/<key>`, e.g. `/mcp/bruno`), whose public token
    the tools use; the audit shows that user.
  - **Tools:** about ten task-oriented tools, not one per RPC (134): `whoami`, `search`,
    `search_cases`, `get_case` (parties, visible timeline, tasks, circulations, documents),
    `get_actor`, `get_thing`, `get_document`, `list_related`, `my_tasks`, `my_dashboard`,
    `get_history`; compact answers carrying the SPA link of each subject.
  - **Writes:** draft timeline entries only (`draft_timeline_entry`, and changing its own
    drafts): a DRAFT changes nothing until a person validates or withdraws it in the SPA. Tasks
    have no draft state, so creating them waits for GLD-030 (MCP-2).
  - **Risks:** visitors write the public demo's texts, which reach other visitors' agents
    (prompt injection): hence drafts only, and tool answers mark user content as data. A request
    rate limit on `/mcp` in the reverse proxy; the nightly reset wipes the rest.
  - **Library (studied 2026-12-02):** the official Go SDK `github.com/modelcontextprotocol/go-sdk`
    v1.9.0 (2026-11-17; v1.0 since 2025-09; MIT moving to Apache-2.0), rather than
    `mark3labs/mcp-go` v1.7.0 (community, MIT). It speaks the protocol up to 2026-07-28, picks
    the `*mcp.Server` per request (`NewStreamableHTTPHandler(getServer)`: the demo user from the
    URL), offers a stateless JSON mode (no session to lose at a restart), typed tools whose JSON
    schema comes from the Go structs (`mcp.AddTool[In, Out]`), a 4 MiB body limit and DNS
    rebinding protection on loopback. A probe binary links 8 small modules (jsonschema-go,
    segmentio/encoding, uritemplate, x/oauth2 unused, x/sync, x/sys, x/time), about 5 MB, and
    govulncheck finds nothing in them; mcp-go links two JSON schema libraries, spf13/cast and an old
    x/text with two (unreachable) advisories. Behind a reverse proxy, keep the upstream `Host`
    (nginx's default): the loopback protection refuses a public `Host` arriving on 127.0.0.1.
  - **Agent marker (proposed 2026-12-02):** no migration and no new request field. The `/mcp`
    handler puts an in-process context value (`core.WithAgentOrigin`) on the requests it serves
    itself, which no HTTP client can set; `core.InsertAuditEventTx` then adds `"via": "MCP"` to the
    audit of every change made through the agent (MCP-2 writes included), and the timeline service
    writes `{"origin": "AGENT", "via": "MCP"}` into the entry's server-only `metadata`
    (`OUTPUT_ONLY`). The marker stays after validation, next to `validated_by` (who reviewed it).
    The service refuses an agent change to a draft without that marker: the agent never rewrites
    a person's draft. The SPA shows a « Rédigé par l'assistant » chip on such entries and in the
    drafts to validate.
  - Done 2026-12-02: `cmd/goeland-server/mcp.go` and `mcp_tools.go` (13 tools: the reads
    above plus `draft_timeline_entry` and `update_draft_timeline_entry`), `GOELAND_MCP_ENABLED`
    (refused outside demo mode) and `GOELAND_PUBLIC_URL` for the links; `core.WithAgentOrigin`
    marks the audit (`"via": "MCP"`) and the entry, the timeline service refuses an agent's change
    to a person's draft and keeps validating and locking to a person; the SPA shows the chip.
    `TestDemoSeed` drives the endpoint with the SDK client in both languages. The nginx sample
    (rate limit, upstream `Host`) and the client setup are in `deployments/systemd/README.md`.

- [x] **GLD-098 — Agent drafts internal by default** (found 2026-12-02 trying the connector on the
  public demo): the agent wrote its summary of the opinions with the default visibility
  (CASE_PARTICIPANTS), so a text written by an agent would reach the case's outside parties as
  soon as a person validated it without looking at the audience. The timeline service now gives an
  entry written through the agent endpoint without a visibility the INTERNAL one, on creation and
  rewriting (`agentDefaultVisibility`, enforced in the domain, not only in the tool); the agent
  widens it only when asked, and the person can widen it before validating. Done 2026-12-02.

- [x] **GLD-099 — Task edit dialog** (noted 2026-12-02 by the product owner on Bruno's task « Préparer
  la décision une fois les préavis reçus »): the edit dialog (`components/task/TaskDialogs.vue`)
  lets the title and description be rewritten with no reminder of what the task belongs to, which
  surprises. Show the case (business reference and title, read-only, with its link) at the top of
  the dialog, and decide with the product owner who may rewrite a task's content (today MANAGE on
  the case; the assignee rather starts or completes it) before changing the rule. Decided
  2026-12-03 (option 2): its creator, while it still contributes to the case, or a manager of the
  case; never its assignee on that ground alone. Done 2026-12-03: `lockEditablePendingTx` (reassigning
  keeps MANAGE); the dialog shows the case with its link; « Mes tâches » offered reassigning and
  rewriting on every task, now only on the cases the caller manages (read once per case) and on the
  tasks it created (`canRewrite`).

- [x] **GLD-100 — Stable case address by business reference** (decided 2026-12-03, found trying the
  connector: the demo's nightly reset gives every record a new id, so yesterday's links break):
  `/cases/ref/<namespace>/<reference>` (e.g. `/cases/ref/OPC/2026-000087`) finds the case through
  `LookupSubjects` (exact reference, only what the caller may read) and replaces itself with the case
  page; a reference nobody may read says so. Also useful outside the demo (a reference copied from a
  letter or an e-mail). The agent's answers link a case by reference (`mcpAPI.subjectURL`). Done
  2026-12-03; stable ids in the generator were set aside (the server allocates them).

- [x] **GLD-081 — Demo banner**: a deployment setting that shows a permanent « Données fictives de
  démonstration » banner in the SPA, so a screenshot of the demo is never mistaken for real
  records. Built with GLD-085: the demo mode is that setting (the banner shows on every screen).

- [x] **GLD-085 — Demo mode**: decided 2026-11-26, the dev mode's token entry is no way into a
  demo, and a demo is about switching users. `GOELAND_AUTH_MODE=demo`: the sign-in screen lists
  the demo users (name, role, what each shows) and one click signs in as one; « Changer
  d'utilisateur » brings the list back; the interface opens in the language of the generated
  data. Their tokens are public on purpose (`demo-<key>`, listed by `GET /config`). Guard: since
  anyone may sign in, the server refuses to start in this mode unless the database holds the
  `demo_dataset` row that `demo-seed` writes once it has generated the demo into a brand-new
  database (migration `0040`), so a database holding real data can never be served this way.
  Done 2026-11-26: `TestDemoSeed` checks the refusal before generation, then every public token.

- [x] **GLD-086 — Citizen view (e-guichet)** (to design before any code, proposed 2026-11-26): a
  citizen, an ACTOR with a portal account and rights entirely apart from the employees', sees his
  own requests, their status, steps and the documents explicitly shared with him (a new « visible
  to the requester » mark on timeline entries and documents), never internal notes, opinions or
  other parties; then files a request with an attachment (creating the case and its incoming
  letter) and answers a request for more information. In the demo, Mme Keller and M. Tutu join
  the user picker under « Citoyens ». Consultation first, filing next.
  Designed 2026-12-04 with the product owner:
  - **Scope of the next release:** consultation and the answer to a request for more information;
    filing a new request is a later task.
  - **Identity, a world apart:** a `portal_account` links a login to the citizen's ACTOR; its tokens
    carry `goeland:portal` only, never `goeland:read` / `goeland:write`, and a citizen is never an
    `app_user` (no employee role, grant, unit or group applies). Audit and access log name the
    operator `portal:<actor id>`. In the demo, Mme Keller and M. Tutu get public demo tokens and a
    « Citoyens » section of the user picker; a real login provider (e.g. AGOV) is left open.
  - **A separate API:** `PortalService` (`/api/portal/*`) builds the citizen's own read view; it
    never reuses an employee RPC with a filter, so a filtering mistake cannot show an internal note.
    The SPA serves it in its own `/portail` area and layout.
  - **My requests:** the cases where the citizen's actor holds an open `CASE_HAS_ACTOR_REQUESTER`
    edge: reference, title, type, status, opening date, and the status steps (opened, suspended,
    resumed, closed) without their internal reason.
  - **Shared explicitly, never by default:** an employee with CONTRIBUTE on the case shares a
    VALIDATED (or locked) timeline entry, or one document version (the citizen sees that version
    even after a newer one), with « Partager avec le requérant ». Sharing is a sending: audited on
    the case (`SHARED_WITH_REQUESTER`), never withdrawn. Never shown: internal notes, drafts,
    circulations and their opinions, tasks, other parties, unshared documents, the audit.
  - **Request for more information:** an employee writes an entry of type « Demande de compléments »
    and shares it; the citizen answers with a text and optional attachments, which creates a
    validated timeline entry marked as coming from the requester (`metadata.origin = REQUESTER`)
    and incoming documents linked to the case, both shared back with the citizen; the employee sees
    the answer in the timeline (and in « Mon tableau de bord »).
  - **Traceability:** every consultation and download by the citizen writes the access log
    (READ / DOWNLOAD), every answer the audit, like an employee's.
  - Done (unreleased), step 1 — backend: `portal.proto`, migration `0045`, `pkg/portal`,
    `document.DepositTx`, the citizen's upload and download endpoints, leak tests
    (`pkg/integration/portal_test.go`). The answer entry is born LOCKED rather than validated.
  - Done (unreleased), step 2 — staff UI: « Partager avec le requérant » on a timeline entry (with
    its cited versions), the « Partagé avec le requérant » card of the case (labels from
    `ListRequesterShares`), the REQUEST type labelled « Demande de compléments », the citizen's
    answer marked and not correctable, the portal account card of a person (administrators).
    Next: step 3, the `/portail` SPA area and the demo citizens; step 4, GLD-083.
  - Done (unreleased), step 3 — the citizen portal: `/portail` (« Mes demandes », a request's steps,
    shared entries and documents, the answer with attachments) in its own layout, a citizen kept on
    it and an employee off it; demo citizens Mme Keller and M. Tutu (`demodata.Citizens()`, public
    tokens carrying `goeland:portal` only, never in `Users()` nor the agent endpoint), with shares
    and an unanswered request for information on the bench (§4.11); `TestDemoSeed` signs in as both
    and answers. Received letters are comment entries in the demo now. Next: step 4, GLD-083.
  - Done (unreleased), step 4: GLD-083 below. Filing a new request from the portal stays a later task.
  Done 2026-12-04 (v0.30.0): consultation and answer; filing a new request continues as GLD-101.

- [x] **GLD-101 — Filing a request from the portal** (split from GLD-086): a citizen files a new
  request with attachments from `/portail` (choosing among the case types open to the public),
  which creates the case, its requester edge and its incoming letter, routed to the type's owning
  unit, and shares the filing back with the citizen.
  Designed 2026-12-08 with the product owner:
  - **Case types open to the public:** a case type gains a portal flag, a citizen-facing label and
    help text, and a responsible org unit (administered with the other case type fields, logged in
    `reference_change`). The citizen picks from a short list of open types plus « Autre demande »
    (the seeded `GENERIC_REQUEST`), which the service requalifies; a type without a live
    responsible unit cannot be opened to the portal.
  - **Filing:** a title, a text and attachments (`POST /api/portal/uploads`, then a `PortalService`
    RPC) create in one transaction the case, OPEN like any other (no new state), the citizen's
    `CASE_HAS_ACTOR_REQUESTER` edge, the incoming documents and a validated entry of the filing
    (`metadata.origin = REQUESTER`), all shared with the citizen. The operator is `portal:<actor id>`.
  - **Rights:** a citizen never holds a grant; the responsible unit gets MANAGE (standing for the
    creator's FULL_CONTROL), then the type's default grants and confidentiality apply (GLD-050).
  - **Triage:** a task « Prendre en charge la demande » (origin PORTAL) assigned to the responsible
    unit, so it appears in « Mes tâches » and the dashboard without a new screen.
  - **Acknowledgement:** a SYSTEM entry giving the reference and filing date, shared at once.
  - **Withdrawal:** while the triage task is still open, the citizen may withdraw with a reason; the
    task is cancelled and the case closed (reason shown to the employees, not a new status).
  - **Limits:** number and size of attachments per filing, and filings per account per day
    (configurable, refused with RESOURCE_EXHAUSTED).
  - **Demo:** M. Tutu files a request; `TestDemoSeed` files one, withdraws another and checks the
    triage task.
  - Later, apart: e-mail notifications (GLD-102), a place on the map, self-registration or AGOV.
  - Done (unreleased), step 1 — backend: migration `0046`, the case type's portal fields and
    responsible unit (administered with the type), `ListPortalCaseTypes`, `FileRequest`,
    `WithdrawMyRequest`, task origin PORTAL, `GOELAND_PORTAL_MAX_FILINGS_PER_DAY`, tests
    (`pkg/integration/portal_filing_test.go`, API surface). Next: step 2, the staff screens (the
    case type's portal fields in Administration, the portal origin on the case page); step 3, the
    filing form and the withdrawal in `/portail`, and the demo.
  - Done (unreleased), step 2 — staff screens: the case type's responsible unit and portal fields
    in Administration (`referenceCatalogues.ts`), « Déposée en ligne » on the case page, the
    acknowledgement (`PORTAL_REQUEST_FILED`) rendered in the timeline, the PORTAL triage task
    people-owned in the SPA (`taskForm.ts`); the portal shows a type's portal label. Next: step 3.
  - Done (unreleased), step 3 — citizen side and demo: « Nouvelle demande »
    (`PortalNewRequestPage.vue`), « Retirer ma demande » (`PortalWithdrawDialog.vue`), the
    acknowledgement and the filing flagged on `PortalEntry` and rendered in the citizen's language;
    the demo opens two types and M. Tutu files a report online (DEMO_SCRIPT §4.13); `TestDemoSeed`
    checks the offered types, his filing, Chloé's triage task and his withdrawal. Server-written
    texts (triage task title, the closing reason prefix) stay in French, like the other SYSTEM texts.
  Done 2026-12-09 (v0.31.0).

## Hardening after the v0.25 assessments (decided 2026-12-09)

Five independent assessments of v0.25.0 (`reports/`) were checked against v0.31.1; the findings
that held are grouped below and ship together, before GLD-102. Rejected or outdated findings are
recorded in `requirements/IMPLEMENTATION_STATUS.md` §3k.

- [x] **GLD-103 — Release and contract gates**: the release and image workflows publish only when
  CI passed on the same commit (they do not run the PostGIS and Garage tests themselves);
  `buf breaking` against the last release tag in `release-check`; staticcheck in `make lint`.
  Done 2026-12-09 (v0.32.0): `scripts/wait_for_ci.sh` before publishing, `api-breaking-check`
  (no break since v0.25.0), staticcheck (one finding, in a test); the CI checkouts fetch the tags.

- [x] **GLD-104 — Upload hardening**: an upload above the multipart memory threshold must not need
  a temporary directory (the image is `FROM scratch`, without `/tmp`): stream the multipart body;
  creating a document or a version from a content blob requires the caller to have uploaded it or
  to read a document holding it; the upload answer drops `storageRef`.
  Done 2026-12-09 (v0.32.0): `uploadPart` streams the file part (a 40 MiB test without
  `TMPDIR`), `content_upload` (migration `0047`) checked by `lockBlobForVersion`, `storageRef` dropped.

- [x] **GLD-105 — Audit integrity**: the disposal bypass of the append-only guards (migration
  `0037`, `goeland.disposal`) is accepted only from functions owned by the schema owner, so the
  runtime role can no longer rewrite the audit; every `*_UPDATED` audit records each changed field
  (before and after) through one shared helper, with a test failing when a field is left out.
  Done 2026-12-09 (v0.32.0): migration `0048` (`disposal_in_progress` checks the owner,
  `eliminate_case_records`), `RuntimeAppendOnlyTables`, the elimination tested as the runtime role;
  `core.ChangedStates` in eight `*_UPDATED` events, `coretest.AssertStateCovers` per domain.

- [x] **GLD-106 — Optimistic concurrency**: every `Update*` RPC of a subject takes the
  `expected_version` read by the client (`record_metadata.version`); a stale write answers
  ABORTED (409) and the SPA offers to merge the other person's changes when they touch other
  fields, otherwise to reload.
  Done 2026-12-09 (v0.32.0): `core.EnsureEditableTx` / `core.ErrStaleVersion` in the six
  subject edits, `useConcurrentEdit` + `StaleEditDialog` on the six detail pages.

- [x] **GLD-107 — Authorization matrix**: every RPC is classified (read, contribute, manage,
  admin, own); a test runs each mutating RPC as a user holding only READ and expects a refusal, and
  fails when a new RPC is not classified.
  Done 2026-12-09 (v0.32.0): `cmd/goeland-server/authz_matrix_test.go`, 91 RPCs refused,
  3 exempt with their reason; `VerifyDocumentContent` is a read by design (GLD-021).

- [x] **GLD-108 — Identity and transport**: the JWT audience is checked when configured
  (`JWT_AUDIENCE`); outside the dev and demo modes the database connection requires
  `sslmode=verify-full` (or an explicit opt-out); asymmetric token keys stay with the auth service.
  Done 2026-12-09 (v0.32.0): `JWTConfig.Audience`, `checkDatabaseTransport`
  (`cmd/goeland-server/dbtransport.go`, loopback and sockets exempt, `GOELAND_DB_INSECURE_TRANSPORT`).

- [x] **GLD-083 — German demo**: the SPA in `de-CH` (a locale beside `fr-CH` and `en`, kept up to
  date with every new feature) and the `de` catalogue of the generator, with German-speaking
  name lists; the data stays Swiss.
  Decided 2026-12-04 to ship with GLD-086: `src/locales/de-CH.json` (every key, checked complete
  like the other locales), the generator's `texts_de.go` family (hero, ongoing and background texts,
  German-speaking first and last names) and `demo_seed.sh ... de`; the municipality keeps its name,
  « Gemeinde Goéland-sur-Lac »; same territory, places and map.
  Done (unreleased) 2026-12-04: `de-CH.json` (checked against fr-CH by `locales.test.ts`, which
  also checks `en`), German dates and relationship headings (`roleHeadings.ts`, genitive or
  dative), `texts_de.go`, `texts_ongoing_de.go`, `texts_background_de.go`, `seeded_de.go`, name
  lists per language region (`background_names.go`); `TestDemoSeed` generates `de` too.
  Done 2026-12-04 (v0.30.0).

## Notifications (decided 2026-12-10)

- [x] **GLD-102 — Notifications** (proposed 2026-12-08, after GLD-101): the first business consumer
  of the outbox (GLD-028) sends an e-mail when something is shared with a citizen (« un nouvel
  élément vous a été partagé », never its content) and, for employees, when a task is assigned to
  them or their unit or a citizen answers; idempotent, preferences per person, a log of what was
  sent; in the demo, the mails go to a local catcher, never outside.
  Design decided 2026-12-10:
  - **Two stages.** An outbox consumer `notifications` writes one `notification` row per recipient,
    unique on (audit event, recipient), so a redelivery adds nothing; the table is both the log and
    the queue. A sender loop (`SKIP LOCKED`) mails the unsent rows over SMTP, records the sending,
    attempts and last error, retries with backoff and gives up; administrators see the failures.
    An event older than one hour is not notified (a backlog, a replay or the generated demo history
    never floods anyone); a recipient without READ on the case and the operator are never notified.
  - **Who.** `SHARED_WITH_REQUESTER` → the citizen (active portal account); `PORTAL_REQUEST_FILED`
    → the citizen, an acknowledgement; `TASK_CREATED` / `TASK_ASSIGNED` to a person → that person
    (circulation steps included); to a unit → its **dispatchers** (« aiguilleurs »: a new typed
    relationship `USER_DISPATCHES_ORG_UNIT`, set by an administrator on the unit page like the
    memberships, GLD-090), or, when the unit has none and at most 3 members (a small town), its
    members; otherwise nobody (neither in the application nor by e-mail), and the unit page warns that it has no dispatcher. A
    citizen's answer (a timeline entry by `portal:…`) → the assignees of the case's open tasks,
    else the case's owner.
  - **What.** The kind of notice, the case's business reference and **title** (a mail without it
    looks like spam to an outside reader) and the **stable link**: `/cases/ref/<ns>/<ref>`
    (GLD-100) for an employee, a new `/portail/demandes/ref/<ns>/<ref>` for a citizen, an id only for
    a case without reference (ids change at each demo reset). Plain text and HTML, `Message-ID` and `Date` set; SPF/DKIM of
    the sending domain are documented as deployment work.
  - **Where.** A bell in the SPA and in `/portail` lists one's own notifications (the only way a
    demo visitor sees them); the e-mail is sent when the person has an address and the SMTP is set.
    Employee address `app_user.email`; citizen address the actor's e-mail contact.
  - **Preferences** per person and category (my tasks, my unit's tasks as dispatcher, citizens'
    answers; for a citizen, the shares and the filing acknowledgement), from the bell's menu, for
    employees and on `/portail`, shown only when an SMTP relay is set; in-app always on.
  - **Language** of the server (`GOELAND_NOTIFY_LANG`, fr by default, the dataset's in the demo),
    texts in fr, de, en; a language per person later.
  - **Settings** `GOELAND_SMTP_HOST`, `_PORT`, `_USER`, `_PASSWORD`, `_FROM`; STARTTLS required
    except to a loopback host; without SMTP, in-app only; in demo mode the server refuses a
    non-loopback SMTP (a local Mailpit, never outside).
  - **Steps.** 1: backend (migration `0050`: `notification`, `notification_preference`, the
    dispatcher relationship type; consumer, sender, `NotificationService`; tests with a fake SMTP
    server). 2: SPA (bell, preferences, dispatchers on the unit page, failures for administrators).
    3: portal (bell, preferences, stable request link), demo (Mailpit sample in
    `deployments/systemd`), documentation.
  Done 2026-12-10 (v0.33.0): step 1 (migration `0050`, `pkg/notification`, `NotificationService`,
  server settings; unit tests with a fake SMTP server, DB tests of the consumer, the sender and
  the service); steps 2 and 3 done 2026-12-10 (bell and preferences in the SPA and on the portal,
  dispatchers on the unit page, failed e-mails for administrators, citizen RPCs on
  `PortalService`, stable request link, Mailpit in `deployments/systemd`).

- [x] **GLD-112 — Mail sender apart from the web server** (proposed 2026-12-10, after GLD-102):
  only the process that mails holds the SMTP credentials and may reach the relay (a Kubernetes
  NetworkPolicy, systemd's `IPAddressAllow=`), and it scales or is scheduled on its own. Today the
  sender runs in every replica and is already safe there (leases with `SKIP LOCKED`); worth it once
  a real relay with credentials is used.
  Decided 2026-12-10: `GOELAND_NOTIFY_SENDER=serve|worker` (default `serve`, the demo unchanged);
  in `worker` mode the server marks the rows to mail without a relay, runs no sender, and refuses
  to start when any `GOELAND_SMTP_*` is set. First as a sub-command of `goeland-server`; then, the
  user's decision, a binary of its own, **`goeland-notify`** (`cmd/goeland-notify`, no SPA nor
  API), whose default is one pass and exit (cron or a systemd timer at the interval the
  deployment chooses: every state of a mail is in the table) and `-watch` a loop with probes for
  Kubernetes; the shared settings, database startup, probes and process metrics move to
  `pkg/runtimekit`; the server's metrics show the mail queue (`notification_mails`,
  `notification_mail_oldest_due_age_seconds`) so a stopped cron is noticed.
  Done 2026-12-10 (v0.34.0): `cmd/goeland-notify` (tests: settings, exit status, both modes on
  a database), `pkg/runtimekit` (the readers moved from `cmd/goeland-server` with their tests),
  `notification.Sender.RunOnce` and its `Round`, `notification.Service.Backlog` and the metrics,
  the server's worker mode (`TestNotifySenderWorkerMode`), both binaries in the image and the
  release, `deployments/k8s/30-goeland-notify.yaml`, `deployments/systemd/goeland-notify.timer`
  and its service (`DynamicUser=yes`), the cron recipe.

- [x] **GLD-111 — Subscriptions** (proposed 2026-12-10, after GLD-102): a person subscribes to the
  notifications of one case, or of every case of a type, on top of those GLD-102 sends by role;
  the same rows, preferences and READ filter.
  Design decided 2026-12-10:
  - **Each for themselves.** A person subscribes and unsubscribes only themselves: nobody, not even
    an administrator, subscribes someone else. Employees only; the portal is out of scope (a
    citizen is already told about its own requests).
  - **What to follow.** One case (a « Suivre ce dossier » button on the case page), or every case of
    a type (from « Mes abonnements »). A subscription applies from the moment it is saved, never to
    the past; the READ right is checked at each event, so a case the person may not read never
    shows (the GLD-102 filter).
  - **Options per subscription**, events to tick. Checked by default for a case: new timeline
    entry, entry validated, document added. Available: case status changed (suspended, closed,
    reopened), task created or done, circulation answer, citizen's answer. For a type, one more
    option, **new case opened**, the only one checked by default (all the activity of every case of
    a type is a flood); the others can be ticked.
  - **One notification per event and person**: a person notified by role (GLD-102) and subscribed
    gets the role's notification only, immediate (the existing unique (event, recipient)).
  - **The mail is a digest; the bell stays immediate.** The rows are written at the event; only the
    mail of subscription notifications waits for the end of the person's period: 24 h by default,
    from 1 h to 168 h (a week). Periods of a day or more are sent at an hour of the person's choice
    (07:00 by default, Monday for a week, Europe/Zurich); other ones on the hours counted from it. At
    most one mail per period, grouped by case (reference, title, stable link, the events; never a
    content, as GLD-102), a single event named in the subject, past 50 lines « … et N autres »
    then the link to « Mes abonnements ». Notifications by role (a task given to me, my unit's tasks,
    a citizen's answer) stay immediate: they call for an action. `goeland-notify` (GLD-112) or the
    server's sender groups the due rows by recipient; a pass at least hourly is enough.
  - **Managing them.** A « Mes abonnements » page from the bell's menu, beside the preferences: the
    cases and types followed with their options, adding a type, the period and the hour of the
    digest, unsubscribing from each one's dialog; a new mail category « mes abonnements » in the preferences.
    Every digest links to that page (sign-in required: no unsubscribe token in mails in the POC).
  - **Steps.** 1: schema (a new migration: subscriptions per person and case or type with their
    options, the person's digest period and hour, the notification's category and mail due time)
    and the server (the consumer adds subscribers, the sender groups digests, RPCs to subscribe,
    list, change and unsubscribe, rights and `rpcMatrix`, DB tests). 2: SPA (the case page button,
    « Mes abonnements », the digest settings). 3: demo (a subscriber in the story), documentation.
  Progress 2026-12-10: step 1 done (v0.35.0): migration `0051`, `pkg/notification`
  (`subscription.go`, `subscribers.go`, `digest.go`, `digest_mail.go`; the consumer reads the
  document, status, task, circulation and case creation events too), the four RPCs in `rpcMatrix`
  and the API surface test, DB test `TestNotificationSubscriptions`; the SPA knows the new
  category. Step 2 done (v0.35.0): `CaseFollowButton.vue`, `SubscriptionDialog.vue`,
  `SubscriptionsPage.vue` at `/subscriptions` linked from the bell, `utils/subscriptions.ts` with
  its Vitest tests; tried in Chrome. Step 3 done (v0.35.0): Hugo (new building permits, weekly
  digest) and Emma (Chalet des Pins) subscribed in the demo, checked by `TestDemoSeed`; a
  subscription never reaches an event before it; DEMO, DEMO_SCRIPT, SECURITY_MODEL and
  ARCHITECTURE updated. Pre-release audit: digest hours kept on the wall clock in summer, READ
  re-checked by the subscription list and when a digest is mailed, a concurrent subscription
  retried. Ready to release.

## Code layout (decided 2026-12-16)

The separate mail sender (GLD-112) produced `pkg/runtimekit`, a package named after its two
consumers rather than after a responsibility (environment readers, database lifecycle, probes and
metrics, and the SMTP settings of a domain it imported). It showed a wider gap: the code has no
platform layer, so everything outside a domain lands in `package main` (`cmd/goeland-server`,
about 4,000 lines: configuration, HTTP stack, observability, MCP, demo, out-of-proto handlers,
wiring) or in `pkg/core` (about 10,000 lines: the subject kernel, but also rights, identity, an SQL
kit, an RPC kit, the outbox and domain leaks kept there to break import cycles). Nothing imports
`pkg/` from outside the repository, so the code moves to `internal/`, with layers that a test
enforces so that `internal/` never becomes a heap. Not in production: each step breaks cleanly,
without compatibility shims, and the changelog says why.

- [x] **GLD-113 — Move `pkg/` to `internal/` and enforce the layers**: move every package of
  `pkg/` to `internal/` unchanged (imports, Makefile ldflags and migration directory, Dockerfile,
  scripts, documentation, atlas); `pkg/authadapter` too, no other repository uses it. Add
  `TestImportLayers`, run by `make check`: `cmd` is imported by nothing; the platform packages
  import no domain and not core; a domain never imports `app`, `mcp` or `demo`; the order between
  domains of AGENTS.md is encoded in the test instead of only written down.

- [x] **GLD-114 — The mail sender back as a subcommand, `runtimekit` dissolved** (after
  GLD-113): `goeland-server notify [-watch]` replaces `cmd/goeland-notify`, which is removed; the
  SMTP credentials stay isolated by the process and its environment (`GOELAND_NOTIFY_SENDER=worker`
  unchanged), not by the binary. `runtimekit` splits by responsibility: `internal/platform/envconf`
  (environment readers), `internal/platform/dbrun` (connection string, pool, wait, verified
  transport), `internal/platform/observability` (probes, process metrics); the schema check joins
  the migrations in the core module; the relay's settings (`SMTPConfig`, its port and variable
  names) live in `internal/notification`, read from the environment by the command. The
  Kubernetes and systemd deployments change command; one binary less to build, publish, download
  and install (the image was already shared, so the image tags to bump stay the same).

- [x] **GLD-115 — A thin `cmd/goeland-server`** (after GLD-114): the wiring moves to
  `internal/app` (testable; the scenario, API surface and authorization matrix tests follow it),
  the HTTP stack (middlewares, CSP, SPA, query-parameter guard, tracing) to `internal/platform`,
  the MCP adapter to `internal/mcpserver`, the demo marker and clock to `internal/demodata` (the
  demo-seed command to `internal/app`); the
  out-of-proto handlers join their module (upload and content in document, portal upload in
  portal, archive download in caseexport); `serverConfig` splits by subject. `main` only parses
  the subcommand and delegates.
  Five steps, each green on its own: (1) `internal/platform/httpserver` (middlewares, security
  headers, SPA, bearer check, REST routes, request metrics and span) and the traces in
  `observability`, the request id in `internal/platform/requestid`; (2) the out-of-proto routes in
  their modules; (3) `internal/mcpserver`, and the demo marker and clock in `internal/demodata`; (4)
  `internal/app` (wiring, serve, commands, end-to-end tests), the SPA embed staying in `cmd` and
  passed as an `fs.FS`; (5) the configuration split by subject (HTTP, DB, Auth, Storage, Export,
  Outbox, Notify, Portal, Demo, Frontend), read with `envconf` (Viper weighed and set aside:
  environment-only settings with custom rules, a heavy dependency tree, global state).
  Done 2026-12-16 (v0.36.0): the five steps, each green on its own; `cmd/goeland-server/main.go`
  is about 100 lines, `TestThinCommands` keeps it so.

- [x] **GLD-116 — `core` without its leaf toolkits** (after GLD-115: the
  sentinel errors in `internal/platform/apperr`, the SQL kit in `internal/platform/sqlkit`, the RPC
  kit in `internal/platform/rpckit`, the outbox delivery in `internal/platform/outbox`): the outbox (events and
  worker), the RPC kit (strict JSON codec, error mapping, timeout interceptor, wire helpers) and
  the SQL kit (capped pages, sorting, text search, page tokens, batches) leave `core` for
  `internal/platform`; they depend on nothing of the domain, so no import cycle can appear.
  Done 2026-12-17 (v0.37.0): in three steps (sentinel errors and SQL kit, RPC kit, outbox delivery),
  `core` keeping the outbox producer and its RPCs.

- [x] **GLD-117 — The rest of `core`** (scoped 2026-12-17): step 1, the domain leaks: the AI
  proposal records in `internal/aiaction` and the closed-case rule in
  `internal/casefile/guard`, both at a new guard rank under the domains, the agent context in
  `internal/platform/agentctx`. Step 2: the evaluation of rights (levels,
  effective access, `Viewer`, `ReadableSQL`, the authorizer, scopes and operator identity, the
  access log, default grants) in `internal/rights`, a rank of its own below `core`, which `core`
  imports and which cannot import `core`; the administration of grants stays the `access`
  domain. Kept in `core`, documented: identity (users,
  roles, `RecordingVerifier`, which sets a caller's scopes from its stored roles), whose RPCs belong to `CoreService` and which writes USER
  subjects and audits (taking it out means splitting the service, an API break for little gain),
  and `EnsureLiveOrgUnitTx`, which `core`'s own governance (the owning unit) applies.
  Done 2026-12-17 (v0.37.0, with GLD-116): `core` went from 8,313 to 5,409 lines of production code.

## Document templates (evaluation decided 2026-12-22)

Business users write administrative letters (notes, notices, decisions) from the data of a case and
must create and change their templates without a developer. The expected outputs are an editable
DOCX and a PDF. The spec does not cover this need.

- [x] **GLD-118 — Document templates: evaluation**: find out whether an existing Word letter can be
  filled from the data of a case without damaging it, its fields being placed with the mouse. The
  trial lives in a separate, disposable repository, on invented data only; nothing is merged from
  it. Chosen approach: the original DOCX stays the only source of the layout, and the PDF is
  converted from the filled DOCX. Fallback if it fails: a web editor (TipTap) producing HTML then
  PDF, which gives up the faithful DOCX. Step 1, without any interface: a field inside a sentence,
  in a cell and in the header, plus one repeated table row, comparing DocxGo with direct XML edits
  (a first try of DocxGo 2.16.0 lost explicit non-bold runs and broke the first page after a header
  edit). Step 2, only if step 1 passes: the Vue screen to import, place fields, preview, save and
  generate. Done when the results of the trial and the decision (build, build with limits, or
  drop) are recorded in `requirements/IMPLEMENTATION_STATUS.md` §3 and, if built, the
  implementation has its own `GLD` task covering rights, audit, template versions and storage.
  Decided 2026-12-23: build a first version in Goéland (`IMPLEMENTATION_STATUS.md` §3l), as
  GLD-119 then GLD-120. The trial by a business user without help and a second, different letter
  were not done: they move to GLD-121. Done 2026-12-23 (v0.38.0).

- [x] **GLD-119 — Document templates: engine, storage and generation** (after GLD-118): a new
  domain above `casefile`, rewritten from the trial and not copied: targeted XML edits, fields as
  Word content controls (`w:sdt`), one level of repeated table row. A template belongs to a case
  type and has numbered, immutable versions; the original letter is kept in the blob store.
  Templates are managed by a dedicated role, template manager, given by an administrator (decided
  2026-12-23): neither administrators only nor every employee. The
  field catalogue is defined by the server from typed data: case, requester, owner, manager, linked
  things. Generating needs CONTRIBUTE on an open case, reads only what the caller may read, refuses
  a missing required value by naming the field, and deposits the DOCX as a draft document linked to
  the case, with the template version in its audit event. The PDF is converted on request from the
  stored DOCX by Gotenberg, an optional service: without it, only the DOCX is offered. Uploads are
  bounded, compressed and uncompressed. Limit: trees have no typed girth, work, opinion or
  compensation in Goéland, so those columns of the felling letter stay to be completed in Word.
  Built 2026-12-23 (migration 0052, `internal/lettertemplate`, `internal/platform/ooxml`).
  Done 2026-12-23 (v0.38.0).

- [x] **GLD-120 — Document templates: screens and demo** (after GLD-119): prepare a template (import,
  place fields with the mouse or the keyboard, repeated row, preview, new version, re-import after an
  edit in Word) and "Produce a letter" on the case page. Required before release: example values left
  as fixed text are reported and confirmed when saving (a repeated row would copy them to every
  line, and a name could pass from one case to the next), and a field inserted against a word gets
  its space; a field inserted then removed leaves its « [Label] » text as fixed text, to report too.
  One invented template in the demo. Ships in v0.38.0 with GLD-119 (decided 2026-12-23: no release
  before a template can be prepared without the API). Built 2026-12-23: « Produce a letter » on the
  case page, the PDF download, the screens preparing a template and the reports above; built
  2026-12-24: the invented template in the demo (Hugo, the cedar's case). Done 2026-12-24 (v0.38.0).
  Limit: the dates of a letter are written in French whatever its language.

## UI remarks on the demo (2026-11-26)

- [x] **GLD-087 — Document preview**: the document page shows the content of the current (or
  chosen) version: images inline, PDFs in the browser's viewer, plain text as text. The bytes come
  through the governed download (READ on the document, `DOWNLOAD` audited as now) fetched with
  the bearer token and shown from an object URL, so the CSP must allow `blob:` for images and
  frames; other types keep the download button. Done 2026-11-26 (`DocumentPreview.vue`): a
  confidential document (level 2 or more) and a large file are previewed on request, a PDF is
  framed from a blob the SPA types `application/pdf`, a text is shown as text (never markup), and
  an eye button in the versions list previews an older version.

- [x] **GLD-090 — Org units and security groups administered by administrators only** (bug found
  by the product owner, 2026-11-26): creating, changing or archiving a security group, and adding
  or removing a member of a group or an org unit, need `goeland:admin`; GLD-048 had let any user
  create a group and manage it, and a holder of MANAGE on a unit manage its members. The org unit
  RPCs already required it. Done 2026-11-26: the group RPCs and the membership changes of
  `LinkSubjects` / `EndRelationship` / `UnlinkSubjects` require it, the SPA shows those actions to
  administrators only; the API surface test checks the refusals.

- [x] **GLD-091 — Users in the administration** (asked by the product owner, 2026-11-26):
  Administration › Utilisateurs lists the internal users (those who signed in once) with their
  application roles, administrators marked and filterable, searchable by name or e-mail; roles are
  still granted in Administration › Rôles. Done 2026-11-26 (SPA only: `SearchUsers` already returns
  the roles); at most 200 users per search for now, a paged list if the real volume needs it.

- [x] **GLD-089 — Access log of every subject** (decided 2026-11-26 by the product owner, extends
  GLD-033): as in the legacy Goéland (`AffaireLogAcces` / `DocumentLogAcces`), every detail read
  and download is logged, allowed or refused, whatever the confidentiality, and so are the changes
  refused in the adapters (`WRITE_DENIED`); a repeated access is recorded once per 15 minutes.
  Anyone who may read a subject reads its log (« Consultations » card of each detail page), the
  transparency that answered « who saw this case » in the legacy. Done 2026-11-26: migration
  `0041`, `core.AccessLogWindow`, `Authorizer.Require` records refused changes. Open for
  production: the log's retention and its validation with the data protection officer
  (PRODUCTION_READINESS, Known limitations).

- [x] **GLD-088 — « Mon tableau de bord » home page**: the first page after signing in lists the
  caller's latest cases, documents and other subjects, most recent first: what they changed (read
  from the audit, `actor_user_id`) and what they consulted. Decided 2026-11-26 with the product
  owner: one tab per kind with its count (a subject once, at its last activity), each the kind's
  usual list with its filters, no length limit, and « Mes tâches » as the first tab (it leaves the
  app bar, `/tasks/mine` redirects); the consultations come from the access log (GLD-089) rather
  than a separate « recently viewed » record. Done 2026-11-26: `/home` (`/` leads there),
  `my_activity` on the four searches (filter, sort, dates), migration `0042`; may become
  customizable later.

## Infrastructure

- [x] **GLD-020 — S3 storage**: an S3-compatible implementation of the GLD-024
  `blobstore.Store` that passes `blobstoretest.Run` (no proto change). Targets Garage (the city's
  own S3 is not available to the project), on the S3 subset it supports. Released in v0.23.0: `pkg/blobstore/s3store` behind `GOELAND_BLOB_STORE=s3`,
  `blobstore.Chain` keeping the earlier local files readable, a disposable Garage in CI
  (`scripts/garage_test_server.sh`) running the conformance suite and the end-to-end scenario on
  S3. Not done: copying the local files into the bucket (they stay served from
  `GOELAND_DOCUMENT_PATH`).

- [x] **GLD-021 — Probative integrity verification**: stream the stored bytes,
  recompute SHA-256, set `content_blob.verified_at` and write an audited
  verification event under the write scope (v2 §49 "streaming verification"). Released in
  v0.23.0: `VerifyDocumentContent`
  (`POST /api/documents/{id}/verify-content`, write scope and READ, optional `version_id`) streams
  the bytes, compares digest and size, sets `verified_at` on a match and clears it otherwise, and
  audits `DOCUMENT_CONTENT_VERIFIED` / `DOCUMENT_CONTENT_VERIFICATION_FAILED` on the document;
  NOT_HELD (bytes not held by Goéland) writes nothing. The document page has the button.

- [x] **GLD-045 — Orphan upload collection**: bytes uploaded but never attached by
  `CreateDocument` / `AddDocumentVersion` stay forever (blob row and file); give
  unattached blobs an age limit and a cautious collector that never removes a
  referenced blob (review 2026-09-30). Released in v0.23.0:
  `document.OrphanCollector`, run by every replica, destroys the bytes of a blob no version references after
  `GOELAND_ORPHAN_UPLOAD_TTL_HOURS` (default 24) since its last upload (`content_blob.uploaded_at`,
  migration `0039`) and marks it `disposed_at`; a blob being attached is locked `FOR SHARE`, a
  destroyed one is refused, an identical upload stores the bytes again; blobs whose bytes Goéland
  does not hold (the imported ones) are never candidates, and now take the bytes of an identical upload.

- [x] **GLD-046 — Separate migrations from the runtime**: a migration job (or
  init container) with the DDL role, and an application role limited to DML, so
  a faulty migration does not block every new pod and the runtime cannot alter
  the schema or drop the audit triggers (review 2026-09-30). Done 2026-10-29: `goeland-server
  migrate` (migrations, then the grants of `GOELAND_DB_APP_ROLE`: rows only, `DELETE` on two
  listed tables), `GOELAND_DB_MIGRATE=verify` (the server refuses a pending migration and warns
  when its role owns the schema); the k8s manifests run an init container as the owner and the
  server as `goeland_app`; the end-to-end tests run their servers as such a role.
