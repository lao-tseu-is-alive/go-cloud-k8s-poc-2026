# Goéland POC Roadmap

Tracked version: **v0.37.0**.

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

Released: v0.37.0 (2026-12-17). Every closed task (done `[x]` or dropped `[-]`) and the release
history are in the [archive](ROADMAP_ARCHIVE.md); this page keeps the work ahead. The split of
`core` (GLD-116, GLD-117) shipped in v0.37.0; the evaluation of document templates
(GLD-118) is in progress in a separate trial repository. The demo's background
zones and streets (GLD-096) stay set aside. GLD-009 (frontend tests) stays open as a standing task.

## Cross-cutting quality

- [~] **GLD-009 — Frontend tests**: add unit/component tests to the SPA. Started with
  GLD-042: Vitest on the pure `utils/` modules in `make front-check`, the contact rules checked
  against the server's own cases (shared fixture); component tests remain.

- [ ] **GLD-061 — Migration checksums** (low priority): record a checksum of each applied
  migration in `schema_migrations` and refuse to start when an applied migration file changed.

- [ ] **GLD-062 — Connect v2 migration**: Vanguard 0.5 and `connectrpc.com/validate` 0.9 (Dependabot
  #1, October 2026) build on `connectrpc.com/connect/v2`, while every handler uses Connect v1; the
  strict JSON codec (`rpckit.NewStrictJSONCodec`) no longer compiles against `vanguard.RESTCodec`.
  Move the handlers, interceptors and codecs to Connect v2 together once v2 has settled (released
  2026-10-07), with the §50 scenario and API surface tests as the safety net. Dependabot ignores
  those two modules' minors until then.

## Phase 9 — Workflow (v2 §30)

- [ ] **GLD-031 — Workflow abstraction and engine evaluation**:
  ProcessDefinition / Version / Instance referencing a case (a case never
  depends on one), and an evaluation of Flowable, Temporal and others answering
  "what happens to running instances when a definition changes?".

## Document templates (evaluation decided 2026-12-22)

Business users write administrative letters (notes, notices, decisions) from the data of a case and
must create and change their templates without a developer. The expected outputs are an editable
DOCX and a PDF. The spec does not cover this need.

- [~] **GLD-118 — Document templates: evaluation**: find out whether an existing Word letter can be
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
  State on 2026-12-23: step 1 passed. Targeted XML edits leave the rest of the letter identical
  byte for byte, DocxGo is ruled out, and fields anchored as Word content controls (`w:sdt`)
  survived an edit of the template in Word. The PDF comes from Gotenberg 9.16.0 (LibreOffice). The
  step 2 screen works in Chrome. Remaining: warn about example values left as fixed text (a
  repeated row would copy them to every line), open the latest files in Word, try a second and
  different letter, and have a business user make a template without help; then the decision.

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
  `internal/demodata/background_names.go`, `planSpots` in `background.go`), so buildings land in fields or woods, trees in
  crossroads, and streets are random 150 m segments. The product owner draws in QGIS about twenty
  street lines along real streets and a few zones per thing type (built area for buildings and
  their parcels, parks for trees, shopping streets for signs); the generator names the streets
  from `backgroundStreets` and draws its points inside the zone of their type, still from the fixed
  seed, after checking every type has a zone inside `mapExtent`. Real outlines from open data
  (swisstopo, cadastral survey) were set aside: licence attribution, volume, and a demo too close
  to a real town.

## Notification follow-ups and the demo languages

The notifications (GLD-102) shipped in v0.33.0, the mail sender apart (GLD-112) in v0.34.0 and the subscriptions (GLD-111) in v0.35.0 (see the archive); the hardening after the v0.25
assessments (GLD-103..108) in v0.32.0 (rejected or outdated findings are recorded in
`requirements/IMPLEMENTATION_STATUS.md` §3k).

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
