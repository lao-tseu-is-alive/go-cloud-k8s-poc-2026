# Goéland POC Roadmap

Tracked version: **v0.34.0**.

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

Released: v0.34.0 (2026-12-10). Every closed task (done `[x]` or dropped `[-]`) and the release
history are in the [archive](ROADMAP_ARCHIVE.md); this page keeps the work ahead. Next: the
subscriptions (GLD-111), design decided 2026-12-10; the demo's background zones and streets (GLD-096) stay set
aside. GLD-009 (frontend tests) stays open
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

The notifications (GLD-102) shipped in v0.33.0 and the mail sender apart (GLD-112) in v0.34.0 (see the archive); the hardening after the v0.25
assessments (GLD-103..108) in v0.32.0 (rejected or outdated findings are recorded in
`requirements/IMPLEMENTATION_STATUS.md` §3k).

- [~] **GLD-111 — Subscriptions** (proposed 2026-12-10, after GLD-102): a person subscribes to the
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
    (07:00 by default, Monday for a week, Europe/Zurich); shorter ones on the hour boundaries. At
    most one mail per period, grouped by case (reference, title, stable link, the events; never a
    content, as GLD-102), a single event reads as today's mail, past about 50 lines « … et N
    autres » with the link to the bell. Notifications by role (a task given to me, my unit's tasks,
    a citizen's answer) stay immediate: they call for an action. `goeland-notify` (GLD-112) or the
    server's sender groups the due rows by recipient; a pass at least hourly is enough.
  - **Managing them.** A « Mes abonnements » page from the bell's menu, beside the preferences: the
    cases and types followed with their options, adding a type, the period and the hour of the
    digest, unsubscribing in one click; a new mail category « mes abonnements » in the preferences.
    Every digest links to that page (sign-in required: no unsubscribe token in mails in the POC).
  - **Steps.** 1: schema (a new migration: subscriptions per person and case or type with their
    options, the person's digest period and hour, the notification's category and mail due time)
    and the server (the consumer adds subscribers, the sender groups digests, RPCs to subscribe,
    list, change and unsubscribe, rights and `rpcMatrix`, DB tests). 2: SPA (the case page button,
    « Mes abonnements », the digest settings). 3: demo (a subscriber in the story), documentation.
  Progress 2026-12-10: step 1 done (unreleased): migration `0051`, `pkg/notification`
  (`subscription.go`, `subscribers.go`, `digest.go`, `digest_mail.go`; the consumer reads the
  document, status, task, circulation and case creation events too), the four RPCs in `rpcMatrix`
  and the API surface test, DB test `TestNotificationSubscriptions`; the SPA knows the new
  category. Step 2 done (unreleased): `CaseFollowButton.vue`, `SubscriptionDialog.vue`,
  `SubscriptionsPage.vue` at `/subscriptions` linked from the bell, `utils/subscriptions.ts` with
  its Vitest tests; tried in Chrome. Step 3 done (unreleased): Hugo (new building permits, weekly
  digest) and Emma (Chalet des Pins) subscribed in the demo, checked by `TestDemoSeed`; a
  subscription never reaches an event before it; DEMO, DEMO_SCRIPT, SECURITY_MODEL and
  ARCHITECTURE updated. Ready to release.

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
