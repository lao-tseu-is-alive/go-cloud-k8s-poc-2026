# Goéland POC Roadmap

Tracked version: **v0.32.1**.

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

Released: v0.32.1 (2026-12-09). Every closed task (done `[x]` or dropped `[-]`) and the release
history are in the [archive](ROADMAP_ARCHIVE.md); this page keeps the work ahead. Next:
notifications (GLD-102); the demo's background zones and streets (GLD-096) stay set aside. GLD-009 (frontend tests) stays open as a standing task.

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

## Next: notifications, then the demo languages

The hardening decided after the v0.25 assessments (GLD-103..108) shipped in v0.32.0 (see the
archive; rejected or outdated findings are recorded in `requirements/IMPLEMENTATION_STATUS.md`
§3k). Notifications come next.

- [~] **GLD-102 — Notifications** (proposed 2026-12-08, after GLD-101): the first business consumer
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
  Progress: step 1 done 2026-12-10 (migration `0050`, `pkg/notification`, `NotificationService`,
  server settings; unit tests with a fake SMTP server, DB tests of the consumer, the sender and
  the service); steps 2 and 3 done 2026-12-10 (bell and preferences in the SPA and on the portal,
  dispatchers on the unit page, failed e-mails for administrators, citizen RPCs on
  `PortalService`, stable request link, Mailpit in `deployments/systemd`).

- [ ] **GLD-111 — Subscriptions** (proposed 2026-12-10, after GLD-102): a person subscribes to the
  notifications of one case, or of every case of a type, on top of those GLD-102 sends by role;
  the same rows, preferences and READ filter.

- [ ] **GLD-112 — Mail sender apart from the web server** (proposed 2026-12-10, after GLD-102):
  a sub-command `goeland-server notify-worker` (same binary and configuration, like `migrate`)
  runs only the notification sender, and a setting turns the sender off in `serve`; then only the
  worker holds the SMTP credentials and may reach the relay (a Kubernetes NetworkPolicy), and it
  scales on its own. Today the sender runs in every replica and is already safe there (leases
  with `SKIP LOCKED`); worth it once a real relay with credentials is used.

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
