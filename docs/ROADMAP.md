# Goéland POC Roadmap

Tracked version: **v0.33.0**.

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

Released: v0.33.0 (2026-12-10). Every closed task (done `[x]` or dropped `[-]`) and the release
history are in the [archive](ROADMAP_ARCHIVE.md); this page keeps the work ahead. Next: the
subscriptions (GLD-111) and the mail sender as its own sub-command (GLD-112) are proposed; the
demo's background zones and streets (GLD-096) stay set aside. GLD-009 (frontend tests) stays open
as a standing task.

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

## Notification follow-ups and the demo languages

The notifications (GLD-102) shipped in v0.33.0 (see the archive); the hardening after the v0.25
assessments (GLD-103..108) in v0.32.0 (rejected or outdated findings are recorded in
`requirements/IMPLEMENTATION_STATUS.md` §3k).

- [ ] **GLD-111 — Subscriptions** (proposed 2026-12-10, after GLD-102): a person subscribes to the
  notifications of one case, or of every case of a type, on top of those GLD-102 sends by role;
  the same rows, preferences and READ filter.

- [~] **GLD-112 — Mail sender apart from the web server** (proposed 2026-12-10, after GLD-102):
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
  Done (unreleased) 2026-12-10: `cmd/goeland-notify` (tests: settings, exit status, both modes on
  a database), `pkg/runtimekit` (the readers moved from `cmd/goeland-server` with their tests),
  `notification.Sender.RunOnce` and its `Round`, `notification.Service.Backlog` and the metrics,
  the server's worker mode (`TestNotifySenderWorkerMode`), both binaries in the image and the
  release, `deployments/k8s/30-goeland-notify.yaml`, `deployments/systemd/goeland-notify.timer`
  and its service (`DynamicUser=yes`), the cron recipe.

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
