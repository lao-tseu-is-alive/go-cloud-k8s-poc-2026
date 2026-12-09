# Goéland POC Roadmap

Tracked version: **v0.32.0**.

This document is the source of truth for implementation order, scope and task
state. How the built system relates to the spec (active: v2) lives in
[`requirements/IMPLEMENTATION_STATUS.md`](../requirements/IMPLEMENTATION_STATUS.md);
what each release delivered lives in [`CHANGELOG.md`](../CHANGELOG.md). The
rules binding the three are in [DOCUMENTATION.md](DOCUMENTATION.md#roadmap-changelog-and-version-traceability).
Phases follow v2 §48; "v2 §N" cites
[`requirements/goeland_poc_domain_model_agent_v2.md`](../requirements/goeland_poc_domain_model_agent_v2.md).

## Conventions

- `[ ]` to do, `[~]` in progress, `[x]` done and verified, `[-]` dropped or
  superseded (the entry says by what).
- Every task has a unique, stable `GLD-NNN` ID; IDs are never reused or renumbered.
- A task is done only when its tests and acceptance criteria pass. A `[x]` task
  MUST be named in a dated changelog section, and a task named in a dated
  changelog section MUST be `[x]` here (`make release-traceability-check`), so a
  finished task stays `[~]` until the release that ships it.
- A change of scope or order is recorded here before it is implemented.
- This page keeps the open tasks (`[ ]`, `[~]`); a closed task (`[x]`, `[-]`) moves, with its
  text, to the same section of the [archive](ROADMAP_ARCHIVE.md), at the latest in the release
  commit that marks it `[x]` (`make roadmap-check`).
- Work delivered before this roadmap existed (v0.1.0 to v0.4.0: core, document,
  actor, embedded SPA) is recorded in the changelog without task IDs.

## Next action

Released: v0.32.0 (2026-12-09). Every closed task (done `[x]` or dropped `[-]`) and the release
history are in the [archive](ROADMAP_ARCHIVE.md); this page keeps the work ahead. Next: finish
the documentation hierarchy (GLD-109), then notifications (GLD-102); the demo's background zones
and streets (GLD-096) stay set aside. GLD-009 (frontend tests) stays open as a standing task.

## Cross-cutting quality

- [~] **GLD-009 — Frontend tests**: add unit/component tests to the SPA. Started with
  GLD-042: Vitest on the pure `utils/` modules in `make front-check`, the contact rules checked
  against the server's own cases (shared fixture); component tests remain.

- [ ] **GLD-061 — Migration checksums** (low priority): record a checksum of each applied
  migration in `schema_migrations` and refuse to start when an applied migration file changed.

- [ ] **GLD-062 — Connect v2 migration**: Vanguard 0.5 and `connectrpc.com/validate` 0.9 (Dependabot
  #1, October 2026) build on `connectrpc.com/connect/v2`, while every handler uses Connect v1; the
  strict JSON codec (`core.NewStrictJSONCodec`) no longer compiles against `vanguard.RESTCodec`.
  Move the handlers, interceptors and codecs to Connect v2 together once v2 has settled (released
  2026-10-07), with the §50 scenario and API surface tests as the safety net. Dependabot ignores
  those two modules' minors until then.

- [~] **GLD-109 — Documentation hierarchy** (decided 2026-12-09, before GLD-102): three levels so
  that the first read is short and no detail is lost: a level-0 README for colleagues and decision
  makers (product tone, every claim linked to its evidence) with a French twin, a level-1 index by
  subject (`docs/README.md`), and one level-2 page per subject; `AGENTS.md` keeps the rules and
  points to the page to read before a change; a check that every relative link and anchor resolves
  and that the index links every page.
  Done (unreleased) 2026-12-09, step 1: `README.md` / `README.fr.md` rewritten, `docs/README.md`,
  `FEATURES`, `DOMAINS`, `SECURITY_MODEL`, `ARCHITECTURE`, `API`, `FRONTEND`, `DEVELOPMENT` and
  `DEMO` pages made of the moved sections (every line of the former README and `AGENTS.md` checked
  present, reworded or superseded), `AGENTS.md` from 883 to about 450 lines,
  `cmd/doccheck --scope links` (`make links-check`) in `make docs-check`, the hierarchy in
  `docs/DOCUMENTATION.md`. Step 2 (decided 2026-12-09): the closed tasks and the release history
  moved to [`ROADMAP_ARCHIVE.md`](ROADMAP_ARCHIVE.md) (every line checked present),
  `scripts/check_roadmap.sh` (tested) keeps open tasks here and closed ones there, and
  `check_release_traceability.sh` reads both; the atlas is named in `AGENTS.md` as the map to
  search first.

- [~] **GLD-110 — Documentation drift audit** (decided 2026-12-09): a skill that checks on demand
  that what the atlas, the Go and Protobuf comments and the docs say is still what the code does,
  the semantic complement of the mechanical gates (which see paths, presence and links, not
  meaning); run before each release.
  Done (unreleased) 2026-12-09, step 1: `.claude/skills/doc-drift-audit/SKILL.md` (scope since the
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

## Phase 9 — Workflow (v2 §30)

- [ ] **GLD-031 — Workflow abstraction and engine evaluation**:
  ProcessDefinition / Version / Instance referencing a case (a case never
  depends on one), and an evaluation of Flowable, Temporal and others answering
  "what happens to running instances when a definition changes?".

## Actor follow-ups

- [ ] **GLD-015 — Actor role vocabulary**: seed the remaining production roles
  (`dico_acteur_role`) into `relationship_type` as their target domains land;
  incremental with GLD-011 and GLD-016, not a standalone slice.

Person identity is limited to the minimum of GLD-039; any richer CH-register detail
stays out of scope unless a real need appears, and then only through opaque references.

## Real-data import (MSSQL replica → POC)

Loading the POC is a transform from the legacy-shape replica, not a copy.
Subject IDs are deterministic (`UUIDv5(namespace, "<kind>:<legacyId>")`) so
reruns are idempotent and relationships can be rebuilt later; GLD-027 records
the legacy IDs as provenance. Profiling stays aggregates-only. The rules and the
runbook live in [IMPORT_MAPPING.md](IMPORT_MAPPING.md); real data stays local.

- [ ] **GLD-019 — Nightly internal refresh**: full rebuild of ACTOR rows only
  (never seeds, migrations or other domains), set-based SQL on the same
  instance, the full `subject_ref` → `record_metadata` → `actor` →
  `actor_contact` chain, a data-cleaning step for legacy rows that break CHECK
  constraints, one import marker instead of per-row audit, advisory-locked. Real
  person data requires the product owner's data-governance sign-off.

## Public demo on synthetic data (decided 2026-11-26)

A demo that can be shown online, to anyone, and the only data a future MCP server (and so an
online model) may see. Every value is generated, never sampled or anonymized from real data;
only aggregate distributions already profiled (kind ratio, category histogram, contact-type mix)
may shape it. The demo takes place in a fictional municipality, « Commune de Goéland-sur-Lac »,
placed on Swiss territory.

- [ ] **GLD-096 — Demo: background zones and streets** (proposed 2026-12-01): the 200 background
  things of profile `demo` are drawn uniformly in a rectangle (`backgroundArea` in
  `pkg/demodata/background_names.go`, `planSpots` in `background.go`), so buildings land in fields or woods, trees in
  crossroads, and streets are random 150 m segments. The product owner draws in QGIS about twenty
  street lines along real streets and a few zones per thing type (built area for buildings and
  their parcels, parks for trees, shopping streets for signs); the generator names the streets
  from `backgroundStreets` and draws its points inside the zone of their type, still from the fixed
  seed, after checking every type has a zone inside `mapExtent`. Real outlines from open data
  (swisstopo, cadastral survey) were set aside: licence attribution, volume, and a demo too close
  to a real town.

## Next: notifications, then the demo languages

The hardening decided after the v0.25 assessments (GLD-103..108) shipped in v0.32.0 (see the
archive; rejected or outdated findings are recorded in `requirements/IMPLEMENTATION_STATUS.md`
§3k). Notifications come next.

- [ ] **GLD-102 — Notifications** (proposed 2026-12-08, after GLD-101): the first business consumer
  of the outbox (GLD-028) sends an e-mail when something is shared with a citizen (« un nouvel
  élément vous a été partagé », never its content) and, for employees, when a task is assigned to
  them or their unit or a citizen answers; idempotent, preferences per person, a log of what was
  sent; in the demo, the mails go to a local catcher, never outside.

- [ ] **GLD-084 — Spanish demo** (after GLD-082): the SPA in `es` and the `es` catalogue of the
  generator. A Spanish-speaking audience is outside Switzerland, so it needs a non-Swiss country
  profile (coordinate system, identifiers, phone numbers and addresses) first.

- [ ] **GLD-082 — Deployment coordinate system** (later, exploration): geometries are stored as
  `geometry(Geometry, 2056)` and validated inside Switzerland, and parcels and buildings carry
  Swiss register identifiers (EGRID, EGID, commune OFS number). To serve other countries: a
  deployment-wide coordinate system chosen at installation (one SRID for the whole database, not
  per row), validation bounds taken from the deployment, the Swiss identifiers as a country
  profile, and WGS84 / Web Mercator backgrounds (e.g. OpenStreetMap) in OpenLayers, which
  already reprojects through proj4. To be scoped before any work.
