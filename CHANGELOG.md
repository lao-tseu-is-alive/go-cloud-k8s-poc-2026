# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
This POC uses [Semantic Versioning](https://semver.org/); while pre-1.0, a breaking
change bumps the **minor** version and features/fixes bump the **patch** version.

## [Unreleased]

### Changed

- **Breaking for contributors (GLD-113):** every Go package moved from `pkg/` to `internal/`
  (imports `github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/...`, ldflags
  `internal/version.Revision`/`.BuildStamp`, migrations in `internal/core/module/db/migrations`).
  Why: nothing imports these packages from outside the monolith, and `pkg/` promised a public API
  nobody used. No behaviour change, no compatibility shim (a POC, not in production).
- The layers of the Go packages are now enforced (GLD-113): `TestImportLayers`
  (`internal/archtest`) classifies every package under `internal/` and `cmd/` (foundation, core,
  domains by rank in the import order of AGENTS.md, adapters, commands) and fails when a
  production file imports a package of its own or a higher layer, or when a package is
  unclassified, so `internal/` does not become a place without structure.
- **Breaking for deployments (GLD-114):** the notification mail sender is now a subcommand,
  `goeland-server notify [-watch]`; the `goeland-notify` binary and its release archives are gone.
  Why: a second binary was not what kept the SMTP credentials away from the server, the separate
  process and its own environment are (`GOELAND_NOTIFY_SENDER=worker` unchanged), and it had
  produced `internal/runtimekit`, a package named after its two consumers. Change the command:
  Kubernetes `["./goeland-server", "notify", "-watch"]` (`30-goeland-notify.yaml`), systemd
  `ExecStart=/usr/local/bin/goeland-server-linux-amd64 notify` (`goeland-notify.service`), cron
  likewise; same settings, same exit statuses, same probes.
- `internal/runtimekit` is dissolved by responsibility (GLD-114): `internal/platform/envconf`
  (environment readers), `internal/platform/dbrun` (connection string, pool, database wait,
  verified transport), `internal/platform/observability` (probes, process metrics); the schema
  check of a process that never migrates is `coremodule.VerifySchema`, beside the migrations; the
  relay's port and variable names moved to `internal/notification`. The layer test puts
  `internal/platform` in the foundation: it imports neither core nor a domain.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- `deployments/systemd/README.md` carried a second, outdated copy of « Daily use, upgrade,
  removal » and « Mail sender apart » (from before the GLD-112 release); removed.

## [0.35.0] - 2026-12-10

Notification subscriptions with digests (GLD-111): an employee follows a case or a case type for
itself only, the bell shows its events at once and its mail comes as one digest per period
(migration `0051`, four new RPCs on `NotificationService`, « Mes abonnements » in the SPA).

### Added

- Notification subscriptions, step 1 the server (GLD-111, migration `0051`): an employee follows,
  for itself only, a case it may read or every case of a type, for the events it ticks (new or
  validated timeline entry, document added, status, task, circulation or citizen answer, new case
  of the type; defaults: the first three for a case, new cases only for a type). The consumer
  adds a `SUBSCRIPTION` notification per subscriber after those by role (one per event and person,
  the role's winning; a timeline entry's visibility respected). The bell shows it at once; its
  mail waits in a digest, one mail per person and period (24 h at 07:00 Europe/Zurich by default,
  from 1 h to a week), the events grouped by case with their stable links. New RPCs
  `ListMyNotificationSubscriptions`, `SetMyNotificationSubscription`,
  `DeleteMyNotificationSubscription`, `UpdateMyNotificationDigest`; a `SUBSCRIPTION` preference.
- Notification subscriptions, step 2 the SPA (GLD-111): a « Suivre » button on the case page with
  the events to tick, and « Mes abonnements » (`/subscriptions`, from the bell's menu): the digest's
  frequency and hour, the case types and cases followed, following a type.
- Notification subscriptions, step 3 the demo (GLD-111): Hugo follows the new building permits
  with a weekly digest, Emma the Chalet des Pins (DEMO_SCRIPT §3, step 8 of the demo order). A
  subscription never reaches an event that happened before it was saved, even delivered late; a
  digest re-checks READ when it is mailed and « Mes abonnements » leaves out a case no longer
  readable; digest hours stay on the Zurich wall clock in summer.

## [0.34.0] - 2026-12-10

The mail sender apart from the server (GLD-112): `goeland-notify`, a binary of its own run by cron,
a systemd timer or as a Kubernetes Deployment, alone holds the SMTP relay's credentials. New
release archives `goeland-notify-linux-{amd64,arm64}.tar.gz`; no migration, no API change.

### Added

- The mail sender apart from the server (GLD-112): `goeland-notify` (`cmd/goeland-notify`), a
  binary of its own without SPA or API, in the image and the release beside `goeland-server`,
  mails the notifications that the servers only write when `GOELAND_NOTIFY_SENDER=worker`; the
  servers then refuse any `GOELAND_SMTP_*`, so it alone holds the relay's credentials. By default
  it makes one pass and exits (cron or a systemd timer; status 1 on an error, 2 when the relay
  refused every mail), `-watch` loops with `/health`, `/readiness` and `/metrics`
  (`GOELAND_NOTIFY_WORKER_ADDRESS`) for Kubernetes. Examples: `deployments/k8s/30-goeland-notify.yaml`
  (with an egress NetworkPolicy), `deployments/systemd/goeland-notify.timer` and its service, a
  cron recipe.
- Metrics of the mail queue: `goeland_notification_mails{state}` and
  `goeland_notification_mail_oldest_due_age_seconds`, which grows when no sender runs.

### Changed

- The settings readers, the database startup and schema check, the probes and the process metrics
  shared by both binaries moved from `cmd/goeland-server` to `pkg/runtimekit` (no behaviour change).

## [0.33.0] - 2026-12-10

Notifications (GLD-102): a bell for employees and citizens and, when an SMTP relay is set, e-mails
carrying the case's reference, title and stable link; the dispatchers of a unit; Mailpit for the
demo. Migration `0050`; new `NotificationService` and portal notification RPCs.

### Added

- Notifications, step 1 the server (GLD-102, migration `0050`): the outbox consumer
  `notifications` tells an employee of a task given to them, a unit's dispatchers (new
  relationship `USER_DISPATCHES_ORG_UNIT`, set by an administrator) or the members of a small unit
  without one of a task given to the unit, the assignees of the open tasks (else the owner) of a
  citizen's answer, and a citizen of a share and of its filing; never the operator, never someone
  who may not read the case. Mails over SMTP (`GOELAND_SMTP_*`, `GOELAND_NOTIFY_LANG`) with the
  case's reference, title and stable link, retried then given up; a loopback relay only in demo
  mode. `NotificationService`: one's own notifications, read marks, mail preferences, and the
  failed mails for administrators.
- Notifications, steps 2 and 3 (GLD-102): a bell in the app bar for employees and citizens (unread
  count, latest notices, opened by the case's reference), mail preferences per category, the
  dispatchers on the unit page (with a warning when a unit of more than 3 members has none), the
  failed e-mails in Administration; `PortalService` gets the citizen's notifications and
  preferences (on its own requests only), and `/portail/demandes/ref/<ns>/<ref>` gives a request
  a stable address. The systemd demo documents a local Mailpit (`deployments/systemd`).
- The demo has a dispatcher: Chloé shares out the work of Voirie and Éclairage public, so a filing
  on the portal rings her bell (DEMO_SCRIPT §3). `deployments/systemd/README.md` details Mailpit:
  a checked download, a hardened service on loopback only, the settings, a try, an SSH tunnel or a
  page behind nginx with a password, upgrade and troubleshooting.
- `GET /config` says whether notifications are mailed (`notificationEmail`): the bell offers the
  mail preferences only then.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- The stable link of a citizen's request turned any error (network, expired session) into « none
  of your requests carries this reference »; it now shows the error and the way back to the list.
- A mail's link was `/cases/ref//<ref>` for a case with a reference but no namespace; it falls back
  to the id, like the SPA.
- An SMTP relay on another loopback address than `localhost`, `127.0.0.1` or `::1`, with
  credentials and without TLS, failed at every send (Go refuses to send the password there); the
  server now refuses this configuration at startup.
- A citizen who had replaced its e-mail address could still be mailed at the old one (the ended
  contact, kept as history, was read too); found by the second audit pass, with its test.
- The documentation drift audit (GLD-110, two passes) on the release corrected the statements that
  no longer matched the code: the runtime role also deletes from `notification`, the notifications
  are no longer « planned » in ARCHITECTURE, a citizen is acknowledged its own filing, the unread
  count is filtered like the list, the dispatchers and citizens' answer texts of the bell, the REST
  bindings of `NotificationService` and the portal in API.md.

## [0.32.1] - 2026-12-09

Documentation in three levels with a French README (GLD-109) and the documentation drift audit
(GLD-110), whose passes found and fixed three bugs. Migration `0049`; no API change (comments only).

### Dependencies

- Go: OpenTelemetry 1.48.0, genproto 2026-12-02, grpc 1.85.0, protovalidate (buf schema of
  2026-12-04); release workflow: `softprops/action-gh-release` 3.0.5 (pinned by SHA); SPA: vue
  3.5.47, vue-router 5.6.1, vuetify 4.3.6, vue-i18n 11.4.25, vite 8.4.1, `@vitejs/plugin-vue`
  6.1.1, vue-tsc 3.4.0 (Dependabot #25 to #28).

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- `THING_UPDATED` recorded the parcel or building block as removed when an update left it out,
  while the block was kept (GLD-105 regression, found by the GLD-110 audit; the SPA always sends
  the block, an API client may not); the integration test now checks it.
- 24 statements of the documentation, the atlas and the Go, Protobuf and TypeScript comments that
  no longer matched the code (GLD-110 audit), among them: the creator's FULL_CONTROL is not given
  for a citizen's deposit or filing, every download is logged, a pre-registered user can receive
  grants, the access log of a subject is open to its readers, `confidentiality_level` is enforced,
  the server listens on port 8080 by default, `GET /config` also announces the demo mode.
- An elimination failed, and its whole bordereau with it, as soon as an approved case held a
  cancelled task, a cancelled circulation or a withdrawn timeline entry: it emptied their reasons,
  which the database requires; they now get the fixed eliminated text (migration 0049 redefines
  `eliminate_case_records`). Found by the second GLD-110 pass; the integration test now builds
  such a case.
- Reading a security group was not written to the access log, so its « Consultations » card stayed
  empty: `GetGroup` now goes through `AuditedRead` like every other detail read (GLD-089).
- The case and thing scopes of the document search counted ended links (kept as history): a
  document detached from a case still appeared under it; only open links count now.
- 22 more statements of the docs, the atlas and the comments that no longer matched the code
  (second GLD-110 pass), among them: a reader may still create a new record, a citizen holds
  neither `goeland:read` nor `goeland:write`, ending or unlinking a relationship needs MANAGE on
  the source only, finalizing a document freezes its version (locking freezes the document), CI
  runs on pushes to `main` and on PRs; `config_test.go` isolates the six variables it missed.

### Changed

- Documentation in three levels (GLD-109): `README.md` is a short product overview for colleagues
  and decision makers, every claim linked to its evidence, with a French twin `README.fr.md`;
  `docs/README.md` indexes the documentation by subject; the detail of the former README and of
  `AGENTS.md` moved, unchanged, to subject pages (`docs/FEATURES.md`, `DOMAINS.md`,
  `SECURITY_MODEL.md`, `ARCHITECTURE.md`, `API.md`, `FRONTEND.md`, `DEVELOPMENT.md`, `DEMO.md`);
  `AGENTS.md` keeps the rules and names the page to read before each change.
- The roadmap keeps the work ahead (GLD-109): closed tasks and the release history moved, with
  their sections, to `docs/ROADMAP_ARCHIVE.md`; `make roadmap-check` (`scripts/check_roadmap.sh`,
  with its tests) keeps open tasks in the roadmap and closed ones in the archive, IDs unique
  across both, and the release traceability reads both. `AGENTS.md` names the atlas as the map to
  search first.
- Documentation drift audit (GLD-110): the `doc-drift-audit` skill
  (`.claude/skills/doc-drift-audit/`) checks on demand that atlas lines, Go and Protobuf comments
  and the docs still say what the code does, and reports each contradiction with its evidence;
  `AGENTS.md` and `docs/DOCUMENTATION.md` add it to the release steps.
- `make docs-check` runs `links-check` (`cmd/doccheck --scope links`): every relative Markdown link
  and anchor must resolve, and the index must link every page of `docs/`.
- The languages of the interface and of the demo (fr, de, en) are stated in the README and the
  demo pages; the scripts table no longer omits `de`.

## [0.32.0] - 2026-12-09

Hardening after the five assessments of v0.25.0 (GLD-103 to GLD-108). Migrations `0047` and `0048`;
the `Update*` requests of six subjects gain an optional `expected_version` (no breaking change).

### Changed

- Release and contract gates (GLD-103): the release and docker-publish workflows publish only once
  CI passed on the same commit (`scripts/wait_for_ci.sh`), since only CI runs the PostGIS and Garage
  tests; `make release-check` runs `buf breaking` against the previous release tag
  (`api-breaking-check`); `make lint` runs staticcheck (a `go.mod` tool).

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- Uploads above 32 MiB failed in the container image (GLD-104): the multipart body was buffered
  in a temporary file and the image has no `/tmp`; the file part is now read as a stream.

### Security

- Attaching uploaded content (GLD-104): `CreateDocument`, `AddDocumentVersion` and the portal
  deposits take a content blob only from someone who uploaded those bytes (`content_upload`,
  migration `0047`) or may read a live document holding them; a blob id alone answers NOT_FOUND.
  The upload answer no longer carries the internal `storageRef`.
- Audit integrity (GLD-105): the guards of the audit log, of validated timeline entries and of
  validated document versions accept the elimination's blanking only from the schema owner; the
  runtime role reaches it only through `eliminate_case_records`, a `SECURITY DEFINER` function
  that checks the case is in an approved item of an open DESTROY bordereau (migration `0048`), and
  it no longer holds UPDATE on `audit_event`, `access_audit_event` and `reference_change`. Before,
  declaring `goeland.disposal` let the runtime role rewrite the audit.
- Authorization matrix (GLD-107): `cmd/goeland-server/authz_matrix_test.go` classifies every RPC
  (read, create, contribute, manage, full_control, admin, records, own, agent, citizen) and fails
  when a new one is not classified; the 91 refused RPCs run over Connect as an employee holding only
  READ on fixtures an administrator created, and must answer PERMISSION_DENIED (three needing an
  agent's proposal or a due retention are exempt with their reason, covered by integration tests).
- Identity and transport (GLD-108): with `JWT_AUDIENCE` set, a token must name that audience.
  Outside the dev and demo modes, the server and `goeland-server migrate` refuse a remote
  database reached without `sslmode=verify-full` (loopback and Unix sockets excepted; the
  effective pgx settings are checked, `PGSSLMODE` and fallback hosts included), unless
  `GOELAND_DB_INSECURE_TRANSPORT=true`. Token signing stays HS512 with the auth service's secret.
- Optimistic concurrency (GLD-106): the edits of a case, document, thing, actor, org unit and
  group take the `expected_version` the client read (`record_metadata.version`, now increased by
  every edit; `version` added to `SecurityGroup`); an edit based on a replaced version answers
  ABORTED (HTTP 409) and changes nothing. The SPA then reloads the record and merges the other
  person's changes when they touch other fields (saving again, with a notice), otherwise it names
  the conflicting fields and offers to reload (`useConcurrentEdit`, `StaleEditDialog`). Without
  `expected_version` an edit still applies.
- Complete audit of updates (GLD-105): `CASE_UPDATED`, `DOCUMENT_METADATA_UPDATED`,
  `THING_UPDATED`, `ACTOR_UPDATED`, `ORG_UNIT_UPDATED`, `GROUP_UPDATED`, `TASK_UPDATED` and
  `TIMELINE_ENTRY_UPDATED` record every field that changed, before and after
  (`core.ChangedStates`), where some recorded only the title or the name; a test per domain fails
  when an editable field is missing from its audit state. `THING_UPDATED` records the changed
  geometry instead of `geometry_changed`.

## [0.31.1] - 2026-12-09

Security patch for the Trivy findings on the v0.31.0 image. No migration, no API change.

### Security

- Go 1.27.5 (`go.mod`, builder image), fixing CVE-2026-97044 (IDNA CPU consumption), -97047
  (`ReverseProxy` trailers), -97048 (media type parsing allocations), -97049 (multipart
  `Content-Disposition` memory), -97050 (unused JSON decoding errors) and -97053 (HTTPS proxy
  HTTP/2 pooling), reported by Trivy on the 0.31.0 image; govulncheck finds none reachable.
- golang.org/x/net 0.64.0 (CVE-2026-97044, -97047), with x/crypto 0.60.0, x/sys 0.50.0,
  x/text 0.44.0 and x/sync 0.25.0.

### Changed

- SPA dependencies (Dependabot #24): vue-i18n 11.4.24, vue-router 5.5.3, vuetify 4.3.5,
  vite 8.4.0, vitest 5.1.2, eslint 10.16.0, eslint-plugin-sonarjs 4.2.3, @types/node 24.19.4.
- `aquasecurity/trivy-action` pinned to the commit shipping Trivy 0.77.0 (Dependabot #23).

## [0.31.0] - 2026-12-09

### Added

- Filing a request from the portal, backend (GLD-101, step 1): a case type can be opened to the
  portal with a responsible org unit, a citizen-facing label and help (`CaseType.portal_open`,
  `responsible_org_unit_id`, `portal_label`, `portal_help`, migration `0046`). `PortalService` lists
  the offered types (`GET /api/portal/case-types`), files a request (`POST /api/portal/requests`:
  an open case owned by the responsible unit, the citizen as requester, its attachments, the filing
  and an acknowledgement shared with it, and a « Prise en charge d'une demande » task of the new
  origin PORTAL for the unit) and withdraws it while that task is still open
  (`POST /api/portal/requests/{case_id}/withdraw`); `PortalRequest.withdrawable` tells which. A
  citizen files at most `GOELAND_PORTAL_MAX_FILINGS_PER_DAY` requests a day (default 5; beyond,
  RESOURCE_EXHAUSTED).
- Filing from the portal, staff side (GLD-101, step 2): Administration › Types d'affaire edits the
  responsible unit, « Guichet en ligne », and the label and help citizens see; a case filed online
  shows « Déposée en ligne », its timeline renders the acknowledgement in the interface language,
  and the triage task (origin PORTAL) is handled like a manual one. The portal names a request's
  type by its portal label.
- Filing from the portal, citizen side (GLD-101, step 3): « Nouvelle demande » in `/portail`
  (`/portail/nouvelle-demande`: the kinds of request offered with their help, subject, text, up to
  10 files), the acknowledgement rendered in the citizen's language (`PortalEntry.acknowledgement`,
  and `filing` for the citizen's own text, labelled « Votre demande »), and « Retirer ma demande »
  with a reason while nobody took the request in charge. The demo opens « Signaler un problème sur
  la voie publique » (Voirie) and « Autre demande » (Greffe) and M. Tutu files a report online the
  evening before the generation day (DEMO_SCRIPT §4.13), checked by `TestDemoSeed`.

## [0.30.0] - 2026-12-04

### Added

- Citizen view, backend (GLD-086, step 1): `PortalService` (`/api/portal/me`, `/api/portal/requests`,
  `/api/portal/requests/{case_id}` and its `/answers`) gives a citizen, authenticated with the
  `goeland:portal` scope only and mapped to its person actor by a portal account, its own requests,
  their status steps (without internal reasons) and only what employees shared with it; it answers a
  request for more information with a text and attachments (`POST /api/portal/uploads`), recorded as
  a locked timeline entry from the requester and incoming documents shared back. Shared documents
  download from `GET /api/portal/documents/{version_id}/content`; every read and download is in the
  access log (source REQUESTER). `PortalStaffService`: `POST`/`GET /api/cases/{case_id}/requester-shares`
  (CONTRIBUTE on the case; only a validated or locked participant entry, or a version of a document
  of the case) and the portal accounts of an actor (`/api/portal-accounts`, administrators).
  Migration `0045` (`portal_account`, append-only `requester_share`).
- Citizen view, staff side (GLD-086, step 2): on a case whose requester has a portal account, a
  validated « Demande de compléments » (the REQUEST entry type, renamed) or any other validated entry
  visible to the participants gets « Partager avec le requérant », which also offers the document
  versions it cites; the « Partagé avec le requérant » card lists what the citizen sees and shares a
  version of a document of the case. The citizen's answers are marked « Requérant (portail) » and
  cannot be corrected. Administrators open and disable a person's portal account on the actor page.
- Citizen view, the portal (GLD-086, step 3): the SPA's own `/portail` area and layout for a signed-in
  citizen (no module, search or employee menu; a citizen is kept on it and an employee off it): « Mes
  demandes » with their status in the citizen's words and the answers expected, and a request's page
  with its status steps, what the services shared (most recent first), its documents to download and
  the answer to a « Demande de compléments » (a text and up to 10 files). In the demo, Mme Keller and
  M. Tutu have portal accounts, public tokens (`GET /config` lists them as `demo.citizens`) and a
  « Citoyens » section of the user picker; Chloé shared Mme Keller's report and Félix asks M. Tutu
  where to put his bench, unanswered so the visitor answers it as him.

- German demo (GLD-083): the SPA in `de-CH` (a third interface language, every message checked
  against fr-CH with its placeholders and plural forms; dates and relationship headings in German)
  and the generator's `de` catalogue (`demo-seed -lang de`, `scripts/demo_seed.sh … de`,
  `install.sh -l de`): « Gemeinde Goéland-sur-Lac », the same territory, places and stories, the
  seeded catalogues relabelled, and background persons, companies and streets with
  German-speaking Swiss names. A demo opens in the language of its data.

### Changed

- Demo: the timeline entry of a letter, e-mail or form received is now a comment; the REQUEST type is
  kept for the « Demande de compléments » sent to the requester (GLD-086).

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- The demo's nightly reset (`goeland-demo-reset.timer`) runs at 03:30 Swiss time
  (`OnCalendar=... Europe/Zurich`), as the banner announces, also on a server whose clock is in UTC.

## [0.29.0] - 2026-12-03

AI proposals decided by a person (GLD-030, MCP-2). Upgrading: migration `0044` (new table
`ai_action`); optional `GOELAND_DEMO_RESET_AT` for a demo regenerated every night (the systemd
`config.env` sets it to the timer's `03:30`).

### Added

- AI proposals with human validation (GLD-030): the demo's agent proposes a task, a link between a
  case and a document, actor or thing, or the answer of a circulation step addressed to its user
  (MCP tools `propose_task`, `propose_link`, `propose_circulation_answer`, `proposal_catalogue`).
  Nothing changes until a person accepts the proposal, after editing it if needed, which runs the
  action in their name and with their rights, or rejects it with a reason. New `ProposalService`
  (`/api/cases/{case_id}/proposals`, `/api/proposals/mine`, `/api/proposals/{id}` with `/accept`
  and `/reject`); only an agent may propose.
- « Propositions de l'assistant »: a card on the case page and a tab of « Mon tableau de bord » with
  the proposals waiting for the user.
- Each proposal records the agent's channel, the client it connected with and the model it declares,
  its rationale, what was proposed and what was applied, audited on the case
  (`AI_PROPOSAL_CREATED`, `_ACCEPTED`, `_REJECTED`); closing a case expires its pending proposals,
  and an agent's timeline drafts leave the same trace, decided when the draft is validated or
  withdrawn. The elimination of a case blanks its proposals' texts.
- `GOELAND_DEMO_RESET_AT` (demo mode only): the time the deployment regenerates the demo. The demo
  banner then says everything is erased every night at that time, and the MCP
  instructions (and `whoami`) tell the agent that everything written in the demo is temporary.
- README « Working in the demo with an AI agent (MCP) »: how to connect claude.ai or Claude Code to
  a demo user and what the agent may do.

### Changed

- A task created from an accepted proposal (origin AI) is people-owned like a manual one: edited,
  assigned and moved through the usual rules.
- The v2 §50 steps 26-27 run through the MCP endpoint in `TestDemoSeed`.
- The demo banner keeps the municipality's name for wide screens only, so the notice fits a phone.

## [0.28.0] - 2026-12-03

Stable links to cases and clearer task rights. Upgrading: no migration, no new setting.

### Added

- Stable case address (GLD-100): `/cases/ref/OPC/2026-000087` opens the case carrying that business
  reference, if the user may read it, whatever its id; the agent's answers link cases this way, so
  its links survive the demo's nightly reset.

### Changed

- Who rewrites a task (GLD-099): its creator, while it still contributes to the case, or a manager
  of the case; its assignee starts and completes it but no longer sees an edit button it could not
  use. The edit dialog shows the case the task belongs to, with its link; « Mes tâches » offers
  reassigning and rewriting only where they are allowed.

## [0.27.1] - 2026-12-02

The agent's drafts stay inside the administration unless asked otherwise. Upgrading: no migration,
no new setting.

### Changed

- Agent drafts internal by default (GLD-098): a timeline entry written through the MCP endpoint
  without a visibility is INTERNAL (the administration only) instead of visible to the case's
  participants, on creation and when the agent rewrites it; the agent widens it only when the user
  asks, and a person can widen it before validating. Found trying the connector on the public demo.

## [0.27.0] - 2026-12-02

An AI agent in the demo, on Swiss maps. With `GOELAND_MCP_ENABLED=true`, only in demo mode, an
agent connected over the Model Context Protocol works in the synthetic demo as a demo user, reads
what that user may read and writes drafts a person validates (GLD-097); the object maps can use
swisstopo instead of the City of Lausanne (GLD-080); the things of the stories sit where the
product owner placed them (GLD-095). Upgrading: no migration; on a systemd demo server, add
`GOELAND_MAP_SOURCE=swisstopo`, `GOELAND_MCP_ENABLED=true` and `GOELAND_PUBLIC_URL` to
`/etc/goeland/config.env`, and the `/mcp/` location to nginx (`deployments/systemd/README.md`,
« Agent endpoint »).

### Added

- MCP server on the demo (GLD-097): with `GOELAND_MCP_ENABLED=true`, only in demo mode, an AI agent
  (a claude.ai connector, Claude Code or Desktop) works in the synthetic demo as a demo user at
  `/mcp/<user>`: 13 tools to search, read a case in full (roles, timeline, tasks, circulations),
  records, role groups, tasks, the dashboard and the audit, and to write draft timeline entries
  only. Its calls go through the API with the user's rights; its drafts and audit events carry an
  agent mark no HTTP client can forge, the SPA shows « Rédigé par l'assistant », a person validates,
  and the agent never rewrites a person's draft. `GOELAND_PUBLIC_URL` gives the links of its answers.
- Configurable map source (GLD-080): `GOELAND_MAP_SOURCE` picks the base maps of the object pages,
  `lausanne` (default, unchanged) or `swisstopo` (national maps in colour and grey, SWISSIMAGE aerial
  images and the CadastralWebMap of the cantons, covering the whole country, each with its
  producer's credit and a link to map.geo.admin.ch); the Content-Security-Policy allows the tiles
  of the configured source only. The systemd demo sample uses swisstopo.

### Changed

- Demo places (GLD-095): the 13 things of the stories in `pkg/demodata/geodata/things.geojson`
  are placed by the product owner in QGIS instead of provisional positions.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- The object map redraws when the geometry changes: after an in-app navigation from one object to
  another, it showed the previous object.

## [0.26.0] - 2026-11-27

The demo on a server of its own, and a demo that looks lived in. `deployments/systemd/` serves the
synthetic demo from the release binary with an idempotent installer, a reset unit and a nightly
timer; profile `demo` adds about 400 cases of background around the stories (GLD-094). Upgrading:
no migration; on a systemd demo server, add `GOELAND_DEMO_PROFILE=demo` to `/etc/goeland/seed.env`
and follow « Upgrade to a new release » in `deployments/systemd/README.md`.

### Added

- `deployments/systemd/`: the synthetic demo on a Linux server from the release binary, with a
  server unit, a one-shot reset unit (the equivalent of `scripts/demo_seed.sh -r`, without a
  PostgreSQL password for root) and an optional nightly timer, sample settings for the two database
  roles, an idempotent `install.sh` (roles created with generated passwords, never printed) and a
  README.
- Demo profile `demo` (GLD-094, DEMO_SCRIPT §5): the stories with a background of about 300
  actors, 400 cases over every case type, 1,500 documents and 200 things of the last four years,
  drawn from a fixed seed, so lists, filters, search and counts mean something; chosen with
  `GOELAND_DEMO_PROFILE` (`scripts/demo_seed.sh`, `deployments/systemd/seed.env`, where it is the
  default). It takes about two minutes; `small` stays the default of `demo-seed` and of the script.

## [0.25.0] - 2026-11-26

User administration and a lived-in demo. An administrator pre-registers a new employee before
their first sign-in and manages each user's units, security groups and roles (GLD-093, migration
`0043`); the app bar shows the org chart to everyone and the groups to administrators only. The
demo holds work in progress dated from the day it is generated, with security groups and English
labels for the seeded catalogues (GLD-092). Upgrading: migration `0043` makes `first_seen_at` and
`last_seen_at` of `app_user` nullable (NULL for a pre-registered user); regenerate a demo with
`scripts/demo_seed.sh -r` to get the new stories.

### Added

- User administration (GLD-093, migration `0043`): an administrator pre-registers a new employee
  before their first sign-in (`RegisterUser`, `POST /api/users`: the directory's id, name, e-mail
  and optionally a unit), and manages each user's units, security groups and roles on their page
  (Administration › Utilisateurs › a name). The first sign-in completes a pre-registered user from
  the token; the identity is never edited in Goéland.
- Demo work in progress (GLD-092, DEMO_SCRIPT §4.8 to §4.12): five open cases dated from the
  generation day, with tasks open, in progress, overdue, assigned to a unit, reassigned, cancelled
  and reopened, and a circulation waiting for its last opinions, so every demo user's dashboard
  holds today's work; two security groups with their grants; an English demo relabels the task,
  org unit, thing and relationship types the migrations seed in French.

### Changed

- The app bar shows « Organigramme » (the org units) to everyone and « Groupes » to administrators
  only (GLD-093).
- Task lists show the case reference with its namespace (« OPC 2026-000087 — … »).
- `demo-seed` keeps the deadlines (`due_at`) out of the re-dating: they are story dates.

## [0.24.0] - 2026-11-26

The public demo on synthetic data and what it showed was missing. `goeland-server demo-seed` and
`scripts/demo_seed.sh` generate the fictional « Commune de Goéland-sur-Lac » (GLD-079) in French or
English, served in a password-less demo mode that refuses any database it did not generate
(GLD-085, GLD-081); the document page previews its content (GLD-087); every read of a subject is
logged and shown to its readers (GLD-089); the home page is « Mon tableau de bord » (GLD-088);
org units and security groups are administered by administrators only (GLD-090) and the
administration lists the users (GLD-091). Migrations `0040` to `0042`. Upgrading: the access log
grows with every read (see PRODUCTION_READINESS, its retention and its visibility to colleagues
are to be validated before production); security groups created by non-administrators are kept,
only their further changes need an administrator.

### Added

- Administration › Utilisateurs (GLD-091), the first tab of the administration: the internal users
  with their roles, administrators marked, a search and an « administrators only » filter.

- Demo consultations (GLD-079, DEMO_SCRIPT §4.7): the demo stories now open the cases, documents
  and things their people would read before acting, at story times, and include two refusals
  (Félix's attempt to close the complaint, Bruno's attempt to open the confidential subsidy), so
  the « Consultations » cards and « Mon tableau de bord » show a lived-in history. `demo-seed`
  records every one of these reads (`core.WithEveryAccessLogged`, in-process only).

- « Mon tableau de bord » (GLD-088, migration `0042`), the new home page (`/home`, first in the app
  bar; `/` leads there): « Mes tâches » as its first tab (it leaves the app bar, `/tasks/mine`
  redirects), then the cases, documents, objects and actors the user changed or consulted, each
  in its usual list with all its filters and a « Mon activité » column (changed or consulted, and
  when), latest first. The four searches take `my_activity` (filter, `my_activity` sort, the
  caller's dates in the response).

- Access log of every subject (GLD-089, migration `0041`): as in the legacy Goéland, every opening
  of a subject's page and every document download is logged, allowed or refused, whatever the
  confidentiality, and so is a change refused for lack of rights (`WRITE_DENIED`); a repeated
  access within 15 minutes is noted once. Anyone who may read a subject sees its log in the
  « Consultations » card of its page (it replaces the « Journal des accès sensibles » reserved to
  FULL_CONTROL); `ListAccessAuditEvents` needs READ on the subject (or `goeland:admin` for the
  whole log). Each document of a case export is now logged as EXPORT, confidential or not.

- Document preview (GLD-087): the document page shows the content of the current version, or of
  the version picked in the versions list: an image, a PDF in the browser's viewer, a text. The
  bytes come through the governed download; a confidential document is previewed on request, since
  every read of its content is recorded, and a large file loads on request. The CSP allows `blob:`
  frames (`frame-src 'self' blob:`).

- `goeland-server demo-seed -profile small -lang fr|en` (GLD-079, in progress) generates the
  synthetic demo of docs/DEMO_SCRIPT.md in a brand-new database, through the API as its demo
  users: the catalogue, the org chart of the fictional « Commune de Goéland-sur-Lac », seven demo
  users and the first hero cases (building permit, opposition, citizen report), with generated PDF
  documents and photographs. `scripts/demo_seed.sh [-e <env-file>] [<database>] [fr|en]` creates
  the database if needed (owner from `.env`) and runs it, with `-r` after dropping the previous
  demo (only a database carrying the demo marker), or with `-s` serves the existing demo; a demo settings file
  (`.env_demo.sample`, Git-ignored copies) keeps the demo database and documents apart.
- Demo heroes §4.3 to §4.5 (GLD-079): M. Tutu's recurring complaint, answered by three services,
  closed then reopened, with a restricted police note; the confidential energy subsidy whose read
  is audited; two 2014 sign cases due for disposal, one under a legal hold.
- Demo story time (GLD-079): each step of a demo story has a realistic date; `demo-seed` re-dates
  the generated history to those dates as the schema owner (in the brand-new demo database only)
  and gives the cases references in their story year. The demo photographs are AI-generated
  images in the repository, the positions of its things an editable GeoJSON file.
- Demo mode: the browser remembers the demo user picked (its key, demo mode only), so a reload, a
  tab put to sleep by the browser or a new tab no longer bring back the user picker.
- The case list, pickers and detail pages show a business reference with its namespace
  (« SIG 2026-000014 »): each case type numbers in its own namespace.
- Demo mode (GLD-085, with the demo banner GLD-081): `GOELAND_AUTH_MODE=demo` replaces the token
  entry by a list of the demo users, one click signs in, « Changer d'utilisateur » switches, a
  banner marks every screen as fictional and the interface follows the demo language. The server
  refuses this password-less mode unless the database holds the marker `demo-seed` writes
  (migration `0040`, `demo_dataset`), so real data can never be served this way.

### Security

- Security groups and the members of org units and groups are managed by administrators only
  (GLD-090): every group change (create, rename, archive, add or remove a member) and the
  membership changes through `LinkSubjects`, `EndRelationship` and `UnlinkSubjects` require
  `goeland:admin`; before, any user could create a group, and a holder of MANAGE on a unit could
  manage its members. The SPA shows these actions to administrators only.

## [0.23.0] - 2026-11-25

Storage and integrity: orphan upload collection (GLD-045), probative content verification
(GLD-021) and S3 storage tested on Garage (GLD-020). Migrations `0038` and `0039`; a new RPC,
`VerifyDocumentContent`. Upgrading needs no action: `file` stays the default backend.

### Added

- The legacy import logs its progress on stderr as `slog` records: each stage and set-based step
  with its duration, each COPY with its rows and rate, and a heartbeat every 250,000 rows.
- `cmd/goeland-import/tables2replicate.yaml`: the legacy tables and columns the import reads,
  for the tool that replicates them from MSSQL.
- Orphan upload collection (GLD-045): the bytes of an upload no document version references are
  destroyed once they have waited `GOELAND_ORPHAN_UPLOAD_TTL_HOURS` (default 24, 1–720) since
  their last upload; every replica checks every `GOELAND_ORPHAN_SCAN_MINUTES` (default 60,
  1–1440). The blob row stays, marked destroyed (migration `0039`, `content_blob.uploaded_at`):
  creating a document or a version on it is refused (upload the file again), and an identical
  upload stores the bytes again. A blob being attached is never collected meanwhile, and the
  imported blobs, whose bytes stay in the legacy store, are never candidates.
- Probative content verification (GLD-021, spec v2 §49): `VerifyDocumentContent`
  (`POST /api/documents/{id}/verify-content`, `goeland:write` and READ on the document, current
  version or `version_id`) streams the stored bytes, recomputes their SHA-256 and size and compares
  them with the upload's. VERIFIED sets `content_blob.verified_at`; MISMATCH and MISSING clear it;
  each is audited on the document (`DOCUMENT_CONTENT_VERIFIED`,
  `DOCUMENT_CONTENT_VERIFICATION_FAILED`, with the computed digest on failure). NOT_HELD (no bytes
  held by Goéland, such as an imported document) writes nothing. The document page has a
  « Vérifier le contenu stocké » button showing the outcome; the former check is renamed
  « Comparer l'empreinte ».
- S3 storage (GLD-020): `GOELAND_BLOB_STORE=s3` writes the content bytes to a bucket of an
  S3-compatible store (`pkg/blobstore/s3store`, `s3://<bucket>/<key>` references), tested against
  Garage v2.3 and limited to the operations every S3-compatible store supports. Settings
  `GOELAND_S3_ENDPOINT` (https, or http to loopback unless `GOELAND_S3_ALLOW_PLAIN_HTTP=true`),
  `_REGION`, `_BUCKET` (checked at startup), `_PREFIX`, `_ACCESS_KEY_ID`, `_SECRET_ACCESS_KEY`
  (never logged). Content up to 16 MiB goes in one request, larger content in 16 MiB parts, so an
  upload holds at most 16 MiB in memory. The files stored before in `GOELAND_DOCUMENT_PATH` stay
  readable and disposable through a `blobstore.Chain`. `file` stays the default.
  The document page offers the download and the verification of content stored in S3 too.
- `scripts/garage_test_server.sh`: a disposable single-node Garage (docker or podman, image
  pinned by digest) for the S3 tests; CI starts it and requires them (`GOELAND_REQUIRE_S3_TESTS`),
  and with it the end-to-end scenario and the API surface test run on the `s3` backend.

### Changed

- `.env_sample` lists every variable the server reads (storage, S3, exports, orphan uploads,
  outbox, disposal, migration mode, metrics, traces), with its default and the section of
  `docs/PRODUCTION_READINESS.md` that explains it; placeholders replace the sample secrets, no value
  is quoted any more, and the JWT variables no longer read were removed. `make docs-assert` fails
  when the server reads a variable the sample does not list.
- Dependencies: pgx 5.13.0, Bun 1.4.5 for the frontend build stage, vue 3.5.46, vue-i18n 11.4.23,
  vuetify 4.3.4, vitest 5.1.1 (#20, #21, #22); minio-go 7.4.1 is new (S3 client), with
  klauspost/compress 1.20.2 (GO-2026-6865, not reachable from Goéland).
- The user menu shows the Goéland user id (the one grants, roles and `GOELAND_BOOTSTRAP_ADMINS`
  name) on its own line, and the Goéland roles held.
- Faster legacy import: the 52 secondary indexes of the bulk-loaded tables are dropped during the
  load and built again from their catalogue definition before the commit (unique indexes and
  primary keys stay), and the documents are written with their current version, whose reference
  is now deferrable (migration `0038`) and checked once the versions are written, instead of updating 2.37M
  documents afterwards (6 minutes of the 34-minute run).
- An upload identical to content Goéland knows only by its digest (an imported document) now keeps
  its bytes for that content instead of discarding them; a repeated upload restarts the orphan
  delay of the content.

### Security

- `.trivyignore` lists GO-2026-5932 until 2027-02-25: the advisory concerns the unmaintained
  `golang.org/x/crypto/openpgp` package, which the binary does not contain (minio-go brings only
  `argon2` and `blake2b` of `x/crypto` v0.58.0) and govulncheck finds no call to it; the only fix
  is an untagged commit.

## [0.22.1] - 2026-11-23

Security patch: Go, pgx and SPA dependency updates. No migration, no API change.

### Security

- Go 1.27.4 (`go.mod`, builder image), fixing GO-2026-6859 (HTTP/1 server crash through a
  `MaxBytesReader` header race in `net/http`), reachable from the server.
- pgx 5.12.0, fixing GHSA-j38q-h3ph-jjpq (SQL injection through `SendBatch` in the simple
  protocol; Goéland uses the extended protocol) and GHSA-95fj-3fxw-g62g (an impersonating server
  skipping authentication without `sslmode=verify-full`).
- Bun 1.4.4 for the frontend build stage of the image.
- SPA: vue-i18n 11.4.20 (security fixes of 11.4.18 and 11.4.19, shipped to the browser) with
  vue 3.5.45, vuetify 4.3.3 and vite 8.3.8; `bun audit fix` upgrades the build-time packages
  within their ranges (the critical `shell-quote` advisory among them), leaving one moderate
  `minimatch` advisory in the ESLint tree.

### Changed

- The SPA contract types are generated with protobuf-es 2.17.0, equal to `@bufbuild/protobuf`
  (GLD-072).
- CI actions: bufbuild/buf-action 1.7.0, trivy-action, docker/login-action 4.8.0 and
  softprops/action-gh-release 3.0.4 (third-party ones still pinned by commit SHA).

## [0.22.0] - 2026-10-29

Migrations separated from the runtime (GLD-046): the schema owner runs `goeland-server migrate`,
which also grants the server's role row privileges only; with `GOELAND_DB_MIGRATE=verify` the
server never migrates, so it can neither alter the schema nor drop the audit triggers. The default
(`auto`) is unchanged for local work. Deployment change: the k8s manifests add a `migrate` init
container and a runtime role `goeland_app` (Secret key `DB_APP_PASSWORD`); read
`docs/PRODUCTION_READINESS.md` §2.

### Security

- Migrations separated from the runtime (GLD-046): `goeland-server migrate` applies the
  migrations as the schema owner, then grants the runtime role named by `GOELAND_DB_APP_ROLE`
  only row privileges (`SELECT, INSERT, UPDATE`; `DELETE` on `case_type_default_grant` and
  `outbox_event` only). With `GOELAND_DB_MIGRATE=verify` the server never migrates, refuses to
  start while a migration is pending, and warns when its role owns the schema; `auto` (default)
  keeps migrating at startup for local work. The runtime role can no longer alter the schema nor
  drop or disable the immutability triggers. The k8s manifests run the migrations in an init
  container as `goeland` and the server as `goeland_app` (new Secret key `DB_APP_PASSWORD`); the
  end-to-end tests run their servers as such a role.

## [0.21.1] - 2026-10-29

Security patch: the JWT tokens are verified by Goéland itself (GLD-078), so the Echo framework,
flagged by two MEDIUM advisories without a fix, and `golang.org/x/crypto` leave the image. The
issuer of a token is now checked: `JWT_ISSUER_ID` must equal the auth service's.

### Security

- JWT verification without Echo (GLD-078): Goéland verifies the go-cloud-k8s-auth tokens itself
  (`pkg/authadapter/jwt_verifier.go`) instead of through `go-cloud-k8s-common-libs/pkg/goHttpEcho`,
  which linked the Echo framework flagged by CVE-2026-118651 and CVE-2026-118653 (unreachable here:
  no Echo server, proxy or rate limiter ran). The check is stricter: the issuer must be
  `JWT_ISSUER_ID` and an expiry is required; token content is never logged. `JWT_CONTEXT_KEY` and
  `JWT_DURATION_MINUTES` are no longer read. Echo, `golang.org/x/crypto` and the GO-2026-5932
  suppression are gone.

## [0.21.0] - 2026-10-29

Elimination of cases (GLD-077): an approved elimination bordereau keeps each case as a notice and
erases the rest, destroying the files only it held; a failed transfer package can be rebuilt. The
elimination is **off by default**: until operations set `GOELAND_DISPOSAL_ENABLED=true`, it can only
be simulated (what it would erase, nothing written). Migration `0037`. Read `docs/RETENTION.md`
§5b-5c before enabling it.

### Added

- Elimination of cases (GLD-077, migration `0037`): executing an approved elimination bordereau
  keeps each case as a notice (« Affaire éliminée <référence> », frozen, retention DISPOSED) and
  erases the rest: its texts, those of its timeline, tasks and circulations, the states and
  reasons of its audit events (who and when stay), its ordinary exports, and the documents only it
  held (blanked and logically deleted); their files are destroyed when no other document version
  references them. The audit, timeline and document version guards accept this erasure only inside
  the elimination transaction. The page asks for an explicit confirmation. A failed or expired
  transfer package is rebuilt from the bordereau page. See `docs/RETENTION.md` §5b.
- Elimination is off by default (GLD-077): only `GOELAND_DISPOSAL_ENABLED=true` (exactly) lets an
  elimination bordereau be executed; any other non-empty value except `false` stops the server,
  which logs its mode at startup. Otherwise an elimination can only be simulated: « Simuler
  l'élimination » (`SimulateElimination`, `POST /api/disposition-bordereaux/{id}/simulate`) runs it
  in a rolled-back transaction and lists, per case, the documents eliminated and kept, the files
  destroyed and the exports removed. `GET /config` exposes `disposalEnabled`. See
  `docs/RETENTION.md` §5c.

## [0.20.0] - 2026-10-28

Retention of closed cases and their transfer to the archives (GLD-076): a retention schedule
with a policy per case type, the retention computed at closing, legal holds, the deadlines, and
disposition bordereaux approved by the owning units, whose execution builds the complete
transfer package, freezes the case and keeps a verifiable proof. Nothing is destroyed yet
(that is the next task); the policies shipped are examples. Migrations `0035` and `0036`; new application role
Archiviste (`RECORDS_MANAGER`). Read `docs/RETENTION.md` before any use on real cases.

### Added

- Retention of closed cases (GLD-076, migration `0035`): a `RetentionService` with the
  retention schedule (`retention_policy`, administered like the other catalogues; three example
  policies until the City archives give the real one), a default policy per case type, the
  retention computed when a case is closed (a snapshot: start on the closing day in Europe/Zurich,
  end the policy's duration later, its final disposition) and ended when it is reopened, legal
  holds that keep a case off the due list, the due list and the application of a type's policy to
  its already closed cases (1000 per call, each audited). A new application role, RECORDS_MANAGER
  (Archiviste), gives the `goeland:records` scope; the SPA shows the retention on the case page
  (Gouvernance) and a Conservation page with the deadlines.
- Disposition bordereaux (GLD-076, migration `0036`): a records manager gathers due cases
  (not on hold) of one final disposition in a bordereau; each case is approved or rejected by a
  holder of MANAGE on its owning unit, or on the case without one, never by the preparer (the
  approvals appear on "Mes tâches"); executing a transfer bordereau builds each approved case's
  complete package (the export format of GLD-029, built by the system without read filter,
  downloadable by records managers for 90 days, every download logged), records it as EXPORT,
  freezes the case and keeps the bordereau's manifest and its SHA-256 as proof. Executing an
  elimination comes next. Reference for archivists, data protection and operators:
  `docs/RETENTION.md`.

### Changed

- The end-to-end scenario counts only its own operators' audit events when it checks their outbox
  events: another test package sharing the database purges its own events meanwhile.

## [0.19.0] - 2026-10-28

Observability and front-end quality: Prometheus metrics on a separate listener and OpenTelemetry
traces (both off by default), the SPA's API types checked against the protos, the icons bundled
one by one, and a dependency security update. `/health` no longer shows the database pool
statistics. No migration, no API change.

### Security

- `golang.org/x/net` 0.62.0 fixes GO-2026-6866 and GO-2026-6860 (govulncheck found them in a
  module the server requires, unreached by its code). GO-2026-5932 (`x/crypto/openpgp`, no fix
  upstream) stays suppressed, re-verified unreachable.

### Added

- Prometheus metrics (GLD-010, first step): `GOELAND_METRICS_ADDRESS` opens a separate listener
  serving `GET /metrics` with the requests and their durations per RPC or route pattern, the
  database pool, the outbox and case export backlogs, the build and the Go runtime. Off by
  default; the k8s smoke manifests serve it on port 9464, outside the Service.
- OpenTelemetry traces (GLD-010, second step): with `OTEL_EXPORTER_OTLP_ENDPOINT` set, each
  request becomes a span named after its RPC (continuing an incoming `traceparent`), each of its
  SQL queries a child span (statement only, never the arguments), exported over OTLP/HTTP; the
  logs written for a request carry its `trace_id`. Off by default.

### Changed

- `/health` answers `{"status":"ok"}` only: the database pool statistics it showed publicly are
  now metrics.

- The interface draws its icons as inline SVG and bundles only the 102 it uses instead of the
  whole Material Design Icons font (GLD-073): the built assets shrink from 8.9 to 5.2 MB and the
  main stylesheet from 696 to 373 KB.
- The SPA's hand-written API types are checked against the protos at compile time (GLD-072):
  `buf generate` also writes proto3-JSON TypeScript types (protobuf-es 2.16.0, type-only) that
  `make check` compares with `src/api/types.ts`, and `make generated-check` keeps them
  reproducible. The check tightened the `Struct` fields to JSON objects and gave the group,
  membership and "my tasks" answers their own types.

## [0.18.1] - 2026-10-27

The app bar works on phones and tablets, plus quick fixes (dates in the interface language, list
hints and links) and quality clean-ups. No migration, no API change.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- The app bar works on a phone or a tablet: below the large breakpoint the modules move to a
  drawer behind a menu button and the global search opens on a second row of the bar (it was
  hidden, and the module buttons too). On a large screen the secondary modules show their icon
  only, so the title no longer ends in an ellipsis.
- Dates follow the interface language (FR/EN switch) instead of the browser's, day first in English
  too.
- « 1 actives » on the relationship groups: the count takes the singular.
- The search hints of the case and object lists (reference, parcel number, EGRID, EGID) show again
  under the field; GLD-074 had reduced them to a tooltip.

### Changed

- The name in a list row is a real link (keyboard, middle click, new tab) rather than a row with a
  link role.
- Quality: SonarCloud no longer applies the cognitive complexity rule to Go tests (the local gate
  never did), plus small clean-ups; the k8s smoke manifests set ephemeral storage requests and
  limits, and the PostGIS pod no longer mounts a service account token.

## [0.18.0] - 2026-10-27

Transactional outbox (GLD-028): every audit event is announced to the outbox consumers, with an
administration view and replay. Migration `0034`; new RPCs `CoreService.GetOutboxStatus` and
`ReplayOutboxEvents`; new settings `GOELAND_OUTBOX_RETENTION_DAYS`, `GOELAND_OUTBOX_POLL_SECONDS`,
`GOELAND_OUTBOX_LOG`.

### Added

- **GLD-028** — Transactional outbox: every audit event writes an outbox event in the same
  transaction (`core.InsertAuditEventTx`), so a committed change is always announced and a
  rolled-back one never is. A worker on every replica delivers the events to the registered
  consumers at least once (woken by `pg_notify`, polling every `GOELAND_OUTBOX_POLL_SECONDS`), retries
  a refusal with a growing delay, gives up after 10 attempts and deletes the delivered events after
  `GOELAND_OUTBOX_RETENTION_DAYS` (default 7). Administration gets an « Outbox » tab: pending, given-up
  and kept events, the consumers, the latest failures and « Rejouer » (new RPCs
  `CoreService.GetOutboxStatus`, `GET /api/outbox`, and `ReplayOutboxEvents`,
  `POST /api/outbox:replay`). Migration `0034`. `GOELAND_OUTBOX_LOG=true` logs every event; the
  search indexer and the notifiers will be the first business consumers.

## [0.17.1] - 2026-10-27

The document page follows the information hierarchy of the other detail pages (GLD-075). No
migration, no API change.

### Changed

- **GLD-075** — The document page follows the information hierarchy of the actor, case and object
  pages: a header with the state, the key facts (official date, version, file, language, external
  system, creation and creator) and the download as the main action, jump links with counts, then
  the cases, actors and objects the document belongs to, grouped by role, beside its versions; the
  technical panels (identity, access, integrity, governance, audit, raw relationships) move to a
  « Gouvernance et historique » tab.

## [0.17.0] - 2026-10-27

Global search over every kind of subject (GLD-064) and list filters by period and creator, shown in
the search results by kind (GLD-074). Migrations `0032` (subject search index, about a minute on the
imported data) and `0033` (creator indexes); new RPC `CoreService.SearchSubjects`; new optional
filter fields on the case, document, actor and thing searches.

### Added

- **GLD-064** — Global search: a field in the app bar (« / » focuses it) searches cases, actors,
  documents and things at once by title, name and business reference, accent-insensitive, from the
  start of every word; suggestions are grouped by kind with their count (capped at 500), Enter opens
  every result (`/search`) and each group links to its list filtered by the query (the list pages
  read `?q=`). Only what the caller may read is found or counted. New RPC
  `CoreService.SearchSubjects` (`GET /api/subjects:search`) over `subject_ref`, indexed per kind by
  migration `0032` (about a minute on 3.1M subjects; it replaces an unused label index).
- **GLD-074** — List filters by period and creator: the search results page shows one tab per kind
  (cases, actors, documents, things) with its count and the kind's full list, filters included. The
  case, document, actor and thing searches take `created_from`, `created_to` (days in
  Europe/Zurich) and `created_by`; cases also `opened_from` / `opened_to`, documents
  `official_from` / `official_to`. The lists show them behind « Plus de filtres » and keep every
  filter in the URL (shareable, back button). Migration `0033` indexes `created_by` (a creator's
  list in a few milliseconds on the imported data).

### Changed

- **GLD-064** — The case, document, actor, thing and org unit searches match the start of every word
  (« rhod » finds « Rhodanie »), through the shared `core.PrefixTSQuery`.

## [0.16.2] - 2026-10-27

Security patch for the Trivy findings on the v0.16.1 image. No migration, no API change.

### Security

- Echo 4.16.2 (indirect, via `go-cloud-k8s-common-libs`), fixing GHSA-cxf3-9h37-7rr8 (rejected
  WebSocket upgrades bypassing route-level access controls), GHSA-9969-6676-49h5 (WebSocket proxy
  retaining connections), GHSA-f48p-c9v4-h7xv (unbounded BodyDump) and GHSA-h7wr-284f-5qvc
  (unbounded gzip expansion in Decompress). `make vuln-check` reports no reachable vulnerability.

## [0.16.1] - 2026-10-20

Security patch: labels of subjects the caller may not read are no longer shown (GLD-070); Go 1.27.3
and the dependency updates of 2026-10-20. No migration, no API shape change.

### Security

- **GLD-070** — Labels of unreadable subjects: a document cited by a timeline entry keeps its
  citation but not its title for a caller who may not read it (the SPA shows « Document
  restreint »); on an org unit page an unreadable ancestor keeps its place in the path without its
  name and unreadable sub-units are left out, as in the tree (`core.Authorizer.Unreadable`). No
  migration; the API now leaves `document_label` and an ancestor's `label` empty in that case.

### Changed

- Dependency updates of 2026-10-20: Go 1.27.3 (`go.mod` and the digest-pinned `golang` builder
  image), Connect 1.21.1, googleapis (`buf.lock`; the regenerated descriptors encode
  `field_behavior` packed, the OpenAPI is unchanged), the modules linked into the binary (Echo
  4.16, puddle 2.2.3, `x/time`, `x/exp`, isatty, colorable) and the `gocognit` 1.3 / `govulncheck`
  1.9 tools; Vue 3.5.44, Vuetify 4.3, vue-i18n 11.4.16, OpenLayers 10.11 and proj4 2.22 (still
  pinned exactly; two stricter typings adapted, the City's map checked in a browser), ESLint 10.13,
  Vitest 5.0.5, npm-run-all2 9 and unplugin-fonts 2 (same build output). Still left out:
  Vanguard 0.5 / validate 0.9 (they need Connect v2, planned in the roadmap), TypeScript 7 and
  @types/node 26; the `bun` and `postgis` images were already current.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- **GLD-071** — The SPA type-check no longer warns about typed routes: the unused vue-router Volar
  plugins (file-based routing, which the SPA does not use) were removed.

## [0.16.0] - 2026-10-15

The case and object pages follow the actor page's information hierarchy (GLD-068, GLD-069); the object
page shows the object on the City of Lausanne's maps. No migration, no API change.

### Added

- **GLD-068** — The case page follows the actor page's model: a header (reference, status, type,
  dates, what is ongoing, a status menu, jump links) and three tabs, « Déroulement » (timeline,
  tasks, circulations), « Intervenants et pièces » (roles by kind then role) and « Gouvernance et
  historique » (access, export, governance, audit, raw relationship table). Section titles of the
  roles panel depend on the subject on screen ("Intervenants", "Pièces du dossier" on a case).
- **GLD-069** — The object page takes the same header and tabs and shows the object on the City of
  Lausanne's maps (plan, cadastral background, 2024 and 2016 orthophotos in LV95, OpenLayers 10.6.1
  and proj4 2.19.10, adapted from the City's carte_mn95 application), with a link to the City's map
  application; the SVG outline remains outside the City's tiles. The CSP allows
  `https://tilesmn95.lausanne.ch` for images and connections.

## [0.15.0] - 2026-10-15

Information hierarchy piloted on the actor page (GLD-063) and import fixes found with it (GLD-066, GLD-067);
strict JSON on path-parameter routes (GLD-065). Migration `0031`; new RPC `CoreService.SummarizeRelationships`.
The import fixes take effect on a re-import.

### Added

- **GLD-063** — Actor page pilot (information hierarchy): relationship types name the role one end
  plays (migration `0031`: `role_label`, `role_label_plural`, `role_end`, `role_preposition`; seeded
  types filled, imported roles from their legacy name; editable in Administration), and groups are
  titled from the subject on screen ("Client des affaires suivantes", "Clients").
  `CoreService.SummarizeRelationships` (`GET /api/subjects/{subject_id}/relationship-summary`)
  counts the groups as the caller may read them, with the open cases and the split by case or
  document type; `ListRelationships` filters on the other end (`other_case_status`,
  `other_type_code`, `other_year_from`/`to`, `other_query`: text in the label or business reference)
  and describes it (`include_details`). The actor page
  has a header (IDE linked to the Swiss register, ABACUS debtor linked, main contacts with the
  Swiss phone directory, jump links with counts), its roles by kind then role (alphabetical; past 10
  edges a text filter, a period for cases and documents and a type filter; documents unfold by
  family and objects by type) and a "Gouvernance et historique" tab; the app bar shows
  the server version and the user menu reaches tasks, groups, administration and the version.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- **GLD-067** — The legacy import types each document by its family (`doc_family`, 114 families:
  "Photo (objet)", "Plan d'objet", ...) as document types `LEG_DOC_<IdDocFamily>`, instead of one
  generic "Document Goéland" type for all 2.3M documents. Takes effect on the next re-import.
- **GLD-066** — The legacy import keeps a phone or fax number followed by a note
  ("021 315 22 22 (secrétariat)", about 1,460 values left out until now): the number is imported and
  the note becomes the contact label. Takes effect on the next re-import.
- **GLD-065** — A request body with an unknown field answers 400 INVALID_ARGUMENT on routes with path
  parameters too (`PATCH /api/cases/{id}`, `POST /api/cases/{id}/transition`, ...), not HTTP 500.

### Changed

- `scripts/import_rebuild.sh` reads the replica and superuser connections from the environment or
  from `.env.import` (Git-ignored, `.env.import.sample`), never from `.env`, which the Makefile
  exports to the server; a placeholder password left in place is refused.
- `go-cloud-k8s-common-libs` v0.6.4, relicensed by its author from GPL-3.0 to MIT, so every
  dependency of the binary and the image is now under a permissive license (the GPL-3.0 entry
  found by the GLD-059 license inventory is gone).

## [0.14.1] - 2026-10-14

Reproducible generated code (GLD-008) and the triaged dependency updates. No migration, no API change.

### Added

- **GLD-008** — Generated-code reproducibility gate: `protoc-gen-go` and `protoc-gen-connect-go`
  run as `go.mod` tools at the module versions, the remote OpenAPI plugin is pinned (v2.31.0), and
  `make generated-check` (part of `make release-check`, hence CI) regenerates into a temporary
  directory and fails when the committed `gen/` or `api/openapi/` differ. The generated Go files
  were regenerated (only their `protoc-gen-go` version stamp changes).

### Changed

- Dependency updates (Dependabot triage of 2026-10-14): pgx 5.11, Connect 1.21, protovalidate;
  Vue 3.5.43, Vuetify 4.2, vue-router 5.4, vue-i18n 11.4, Pinia 4, Vite 8.3, ESLint 10 and the
  other SPA minors; GitHub's own actions (checkout 7, setup-go 7, codeql 4) and the pinned
  third-party ones at release tags (setup-trivy 0.3.1, docker actions, action-gh-release 3).
  Left out: Vanguard 0.5 / validate 0.9 (Connect v2, a planned roadmap task), TypeScript 7 (not supported by
  vue-tsc), @types/node 26 (the SPA targets Node 22) and an hours-old untagged trivy-action
  commit; Dependabot now ignores the first three.

## [0.14.0] - 2026-10-14

Case export (GLD-029) and immutable build inputs with SBOM (GLD-059). Migration `0030` (`case_export`);
new `CaseExportService`.

### Added

- **GLD-029** — Case export (v2 §51): a holder of MANAGE asks for a ZIP of a case
  (`CaseExportService.RequestCaseExport`, `POST /api/cases/{case_id}/exports`); a background
  worker (every replica, `FOR UPDATE SKIP LOCKED`, migration `0030` `case_export`) builds it as the
  requester: `manifest.json` (`CaseExportManifest`: case and governance, timeline, tasks,
  circulations, relationships, documents with all their versions, audit, provenance, withheld
  counts) and each content blob once under `blobs/<sha256>`, digests checked. Only what the
  requester may read is exported. Every request is recorded as EXPORT in the sensitive read audit,
  granted or refused, and so is each confidential document included. The requester downloads it
  from `GET /api/case-exports/{id}/content` until it expires (`GOELAND_EXPORT_TTL_HOURS`, default
  24; `GOELAND_EXPORT_POLL_SECONDS`, default 5). SPA: "Export de l'affaire" panel on the case page.
  The §50 scenario now plays step 31.

- **GLD-059** — Immutable build inputs and SBOM: the Dockerfile base images (`oven/bun:1.4.3`,
  `golang:1.27.2`) and the `postgis/postgis:17-3.5` image of CI and the smoke manifests are pinned
  by digest; `make build-inputs-check` (in `make check`) refuses an image without digest, a
  third-party action without commit SHA and a Go builder older than `go.mod`. Dependabot
  (`.github/dependabot.yml`) proposes weekly grouped updates. Each GitHub release carries a
  CycloneDX SBOM with licenses and a license inventory (`scripts/sbom.sh`, `make sbom`, Trivy), and
  the published image SBOM and provenance attestations.

## [0.13.1] - 2026-10-14

Actor correctness batch. Migration `0029` (contact history, relationship kind trigger); no new RPC.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- **GLD-004** — `UpdateActor` with details of the other kind (person details on an organization,
  organization details on a person) answers `INVALID_ARGUMENT` instead of `INTERNAL`.
- **GLD-005** — `UpdateActorRequest.display_name` is truly optional: empty keeps the current name
  (it was required by validation, so the "unchanged" case was unreachable).
- **GLD-007** — Replacing an actor's contacts no longer deletes them: the contacts that left the
  list are ended (`actor_contact.ended_at`, `ended_by`, migration `0029`) and kept. Contacts and
  address links identical to the new list stay untouched, so saving an actor without touching
  them writes nothing; `ACTOR_UPDATED` records `contacts_ended` / `contacts_added` and
  `addresses_ended` / `addresses_added` when they change (replacing `contacts_replaced` and
  `addresses_replaced`).

### Added

- **GLD-060** — The database checks that a relationship's source and target kinds match its type
  (trigger `trg_subject_relationship_kinds`, migration `0029`), so the legacy import and future
  workers that write edges directly cannot create an invalid one.

## [0.13.0] - 2026-10-14

Sensitive read audit (GLD-033). Migration `0028` (new append-only table); new RPC
`CoreService.ListAccessAuditEvents`.

### Added

- **GLD-033** — Sensitive read audit: reading a confidential subject (its detail, or a
  confidential case's timeline) or downloading a confidential document, and every refusal of
  either, writes an `access_audit_event` row (migration `0028`, append-only) before the answer; the
  read fails when the row cannot be written. Ordinary reads and list results are not logged.
  `CoreService.ListAccessAuditEvents` (`GET /api/access-audit-events`, filters by subject, reader,
  action, outcome and period) serves administrators, and holders of FULL_CONTROL for their
  subject; a subject's label is shown only to who may read it. SPA: Administration → Accès
  sensibles, and "Journal des accès sensibles" in each subject's Accès panel.

### Changed

- The `AccessSource` enum moved from `access.proto` to `core.proto` (same package and values, no
  wire change) so the audit rows reuse it.

## [0.12.2] - 2026-10-13

Security patch: Go 1.27.2 and the `golang.org/x/*` updates fix the Trivy findings on the v0.12.1
image. No migration, no API change.

### Security

- **Go 1.27.2** (`go.mod`; the `golang:1.27-alpine` builder sets `GOTOOLCHAIN=local`, so an older
  image now fails the build instead of shipping 1.27.1): standard library fixes for the Trivy
  findings on the v0.12.1 image (CVE-2026-78667, CVE-2026-78669, CVE-2026-97031, CVE-2026-56866,
  CVE-2026-78663, CVE-2026-94439, CVE-2026-94448, CVE-2026-97032, CVE-2026-56857, CVE-2026-78659,
  CVE-2026-78660, CVE-2026-94440, CVE-2026-97030: `net/http`, HTTP/2, `crypto/tls`,
  `html/template`, `mime/multipart`, `os`).
- `golang.org/x/net` v0.59.0 → v0.61.0 (CVE-2026-78669, HIGH, and CVE-2026-78663, CVE-2026-97032,
  CVE-2026-78659, CVE-2026-78660: `x/net/http2`); `x/crypto` v0.58.0, `x/sys`, `x/text`, `x/sync`,
  `x/tools` and `x/telemetry` follow. `.trivyignore` `GO-2026-5932` re-verified against
  x/crypto v0.58.0 (still no openpgp package linked).

## [0.12.1] - 2026-10-08

A maintenance release after the review of 2026-10-05: `GetDocument` lists the cases holding a
document (**GLD-006**), and the operator and contributor documentation matches the code again,
with new checks that keep it so (**GLD-058**). No migration and no breaking change.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- **GLD-006** — `GetDocument` with `includeRelationships` returns the document's relationships
  in both directions, including the `CASE_HAS_DOCUMENT` edges of every case holding it (outgoing
  edges only before).

### Changed

- **GLD-058** — Follow-ups of the 2026-10-05 review: the production readiness limitations, the
  README, the implementation status and several package docs match the code again, and
  `make docs-check` now fails when the latest migration or the download route drifts from the
  documents, or when the removed raw download returns to them.

## [0.12.0] - 2026-10-08

This release shows the POC on production data: a one-shot local import of the legacy Goéland
data (**GLD-051**, **GLD-052**, **GLD-054**; real data never leaves the machine), searches and
relationship lists that hold at that volume (**GLD-053**), and the UI remarks made on it —
sortable lists and detail tables (**GLD-055**, **GLD-056**) and type pickers ordered by label
and searchable (**GLD-057**). Migrations `0025` to `0027` apply automatically at startup.
Search and relationship totals are now counted up to 10 000 (`totalSizeCapped` tells a client
that the real total is higher).

### Added

- **GLD-051** — Legacy data import framework: `cmd/goeland-import` loads a brand-new local
  database from the read-only legacy replica in one transaction (dry run by default, the full
  run rolled back), set-based (COPY), with deterministic UUIDv5 ids, provenance and one import
  marker per run (migration `0025`: `import_batch`, `subject_provenance`; GLD-027), counts-only
  reports, and `scripts/import_rebuild.sh` to rebuild and rerun. Rules and runbook in
  `docs/IMPORT_MAPPING.md`.
- **GLD-052** — Import wave 1: employees as users with their unit, security groups and
  members, case types (default confidentiality), cases (status, confidentiality, legacy number
  as business reference `GOELAND`), grants, actors with checked contacts and a correspondence
  address, and the actor, employee and unit roles on cases.

- **GLD-053** — Production volume: search and relationship totals are counted up to 10 000
  (`totalSizeCapped` on `SearchCases`, `SearchDocuments`, `SearchActors`, `SearchThings` and
  `ListRelationships`; the SPA shows "10 000+"), indexes on the sort keys (migration `0026`), and
  detail pages load relationships page by page ("Charger plus"). Document searches scoped to a
  case or a thing start from its links, and the unscoped one counts within the newest 20 000
  documents.
- **GLD-054** — Import wave 2: things (approximate LV95 location, parcel and building
  details), their actor roles and cases, links between cases (parent, related), documents as
  metadata with their current content known by its SHA-256 (the bytes stay in the legacy store),
  the readers of the confidential documents, their cases, things and actors, and the case
  follow-ups as timeline entries with their cited documents and final status.
- **GLD-055** — Sortable lists: a click on a column header sorts the case, document, actor,
  thing, task and group lists (`orderBy` on `SearchCases`, `SearchDocuments`, `SearchActors`,
  `SearchThings`, `ListMyTasks` and `ListCaseTasks`: `"<field>"` or `"<field> desc"`, an unknown
  field answers 400); indexes on the sorted columns (migration `0027`).
- **GLD-056** — Sortable detail tables: the relationship table of the detail pages is one list
  in both directions sorted by its headers (`bothDirections` and `orderBy` on
  `ListRelationships`), the reference change log sorts on the server (`orderBy` on
  `ListReferenceChanges`), and the group members, document versions, reference catalogues and
  role holders sort in the browser; unit members are listed by name.
- **GLD-057** — Ordered type pickers: the catalogues (case, document, thing, task, org unit and
  relationship types, organization categories) come ordered by label, code as tie-break, and the
  case, document, thing, relationship type and organization category pickers filter as you
  type, ignoring accents and case.

### Changed

- Searches read their matches in index order and stop at the count limit, the server turns JIT
  off and forces custom plans on its connections: on ~512k cases the unfiltered case search went
  from 2.7 s to 0.04 s (GLD-053).
- `cmd/goeland-import-orgunits` shares its unit mapping with the new import (`pkg/legacyimport`).

## [0.11.0] - 2026-10-01

This release completes real authorization (**GLD-017**): searches, lists, downloads and the
timeline follow read rights (**GLD-049**), and case types carry default access (**GLD-050**).
Migration `0024` applies automatically at startup. **Breaking:** document bytes are downloaded
through `GET /api/documents/{id}/content` (the raw `?ref=` endpoint is removed), and request
bodies with an unknown field answer 400. The identity provider fixes go with it
(go-cloud-k8s-auth `0a829b5`: e-mail linking only when verified, user directory for
administrators).

### Added

- **GLD-049** — Searches and lists show only what the caller may read: cases, documents, actors,
  things, org units (search and tree), groups, business-reference lookups and relationship lists
  (an edge whose other end is unreadable is left out, also in `includeRelationships`). The filter
  runs inside the SQL query (`core.ReadableSQL`, `core.Viewer`), so pages and totals stay exact.
  Timeline entries follow their visibility: participants with READ on the case, internal with
  CONTRIBUTE, restricted with MANAGE, and always their author; writing for an audience needs the
  same level.
- **GLD-050** — Default access per case type: a minimum confidentiality
  (`defaultConfidentialityLevel` on `CreateCaseType` / `UpdateCaseType`) and default grants
  (`SetCaseTypeDefaultGrants`, `POST /api/case-types/{code}/default-grants`; users, groups, units
  and `GRANTEE_KIND_CREATOR_UNITS`, the creator's direct units), copied once onto every new case
  of the type; migration `0024`. SPA: Administration → Types d'affaire → "Accès par défaut".

### Changed

- **Breaking:** document bytes are downloaded with `GET /api/documents/{id}/content`
  (`?versionId=` for another version than the current one), which needs READ on the document;
  `GET /api/documents/download?ref=` is removed. The SPA uses the new endpoint.
- The automatic reuse of a document with identical content only picks a document the caller may
  read; otherwise a new document is created on the same content.
- **Breaking:** a request body naming an unknown field now answers 400 INVALID_ARGUMENT, on the
  REST bindings and on the Connect path, instead of being applied without it.

## [0.10.0] - 2026-10-01

This release makes authorization real (Phase 6, first two steps): application roles stored in
Goéland (**GLD-047**) and grants with security groups enforced on every subject (**GLD-048**).
Migrations `0022` and `0023` apply automatically at startup; current administrators keep their
role and every subject's creator gets FULL_CONTROL. **Breaking:** `goeland:admin` no longer comes
from the token, and a mutation now needs a level on its subject. Searches and lists are not
filtered yet.

### Added

- **GLD-047** — Application roles stored in Goéland, the first step of real
  authorization : migration `0022` (`app_role` with ADMIN, `app_user_role` history),
  `CoreService.ListAppRoles`, `ListRoleHolders`, `ListUserRoles`, `GrantUserRole` and
  `RevokeUserRole` (REST under `/api/app-roles` and `/api/users/{user_id}/roles`); grants and
  revocations need a reason, are audited on the user (`USER_ROLE_GRANTED` / `USER_ROLE_REVOKED`)
  and kept as history; the last administrator cannot be revoked. SPA: Administration → Rôles.
- **GLD-048** — Grants and security groups: `AccessService` (`GetMyAccess`,
  `ListGrants`, `SetGrant`, `RevokeGrant`, `ListGroups`, `GetGroup`, `CreateGroup`, `UpdateGroup`,
  `ArchiveGroup`, `AddGroupMember`, `RemoveGroupMember`) over migration `0023` (`access_grant` with
  history, `security_group`, `USER_MEMBER_OF_GROUP`, kind-wide roles ACTOR_MANAGER and
  THING_MANAGER). The effective level is the most specific grant (personal, groups, nearest unit,
  role, baseline READ) and confidential subjects (`confidentiality_level` >= 2) need an explicit
  grant, with no administrator bypass. It is enforced on every mutation and single read of
  cases, documents, actors, things, org units and groups, on timeline entries, tasks,
  circulations and relationships (memberships managed from the group or unit); creators get
  FULL_CONTROL, owning units MANAGE (backfilled for existing subjects); a document deposited from
  a case copies its grants and confidentiality once. SPA: "Accès" panel on every detail page
  (actions hidden by level) and the "Groupes" pages.

### Changed

- **Breaking:** mutations now need a level on the subject: a caller who is neither its creator,
  nor granted, nor an administrator only reads non-confidential subjects (403 otherwise).
- **Breaking:** `goeland:admin` now comes from the ADMIN role stored in Goéland; the auth server's
  `IsAdmin` flag is ignored. Current administrators keep the role (migrated from the last recorded
  flag); new ones come from `GOELAND_BOOTSTRAP_ADMINS` (user ids) or an administrator.
  `GOELAND_DEV_USER_ADMIN=true` bootstraps the dev user. `User.roles` lists a user's roles.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- The embedded SPA dropped the build chunks whose names start with `_` (Vite's
  `_plugin-vue_export-helper`): `//go:embed all:goeland-front/dist` keeps them, and a test checks
  that every built file is embedded.
- The SPA ignored the numeric error code of REST errors, so refusals showed the server's English
  text; 401, 403 and 404 now show a translated message.

## [0.9.2] - 2026-09-30

This release applies the second review of 2026-09-30 (**GLD-044**): the database integration and
end-to-end tests now run in CI, and the audit trail is append-only in the database. Migration
`0021` applies automatically at startup. **Breaking for deployments:** `AUTH_SERVER_URL` must use
HTTPS unless its host is loopback or `GOELAND_ALLOW_INSECURE_AUTH_URL=true` is set.

### Added

- **GLD-044** — Second review hardening: the database integration tests, the §50
  scenario and the API surface test run in CI against a PostGIS service (`GOELAND_REQUIRE_DB_TESTS`
  makes a missing database fail instead of skip); migration `0021` makes `audit_event` and
  `reference_change` refuse UPDATE, DELETE and TRUNCATE; the PAT cache is bounded (1024 entries,
  expired ones swept); `AUTH_SERVER_URL` must use HTTPS outside loopback unless
  `GOELAND_ALLOW_INSECURE_AUTH_URL=true`; a client `X-Request-ID` is kept only when short and made
  of safe characters; server configuration tests; `make test` and `make lint` build the frontend
  on a clean checkout; stale README, PRODUCTION_READINESS and IMPLEMENTATION_STATUS passages
  corrected.

## [0.9.1] - 2026-09-30

This release applies the post-audit hardening of 2026-09-29 (**GLD-042**, **GLD-043**): browser
security headers, batched search hydration, shared database plumbing, an API surface test
reaching every RPC, the first SPA unit tests, a local Kubernetes smoke deployment, and a server
that waits for its database at startup. No migration and no API change; REST calls with an
unknown query parameter now answer 400 instead of 500.

### Added

- End-to-end test of the spec v2 §50 scenario over HTTP against the real server
  (`cmd/goeland-server/scenario_test.go`: authentication, scopes, validation, error codes).
- Local Kubernetes smoke deployment: `deployments/k8s/` manifests (disposable PostGIS, hardened
  Deployment with probes) and `scripts/k8s_smoke_test.sh`, documented in `deployments/k8s/README.md`
  (dev token, browsing, reset, troubleshooting) and a README section.
- **GLD-042** — Post-audit hardening: browser security headers on every response
  (CSP with the auth server origin in `jwt` mode, nosniff, no framing, referrer, opener and
  permissions policies); a shared `core.InTx` and `core.MapDBError` base (SQLSTATE constants,
  `PgErrorWithCode`) replacing the per-domain copies while each domain keeps its messages;
  the case, actor, document, thing and org unit searches hydrate a page in a fixed number of
  queries (`core` batch loaders) instead of three to five per row; an API surface test calls
  every RPC the §50 scenario does not reach over REST (Connect adapters from 13-56 % to
  72-79 % covered, 74.8 % overall); Vitest unit tests of the SPA's pure modules in
  `make front-check`, the contact rules checked against the server's own cases
  (`pkg/actor/testdata/contact_values.json`, the first frontend tests);
  `AGENTS.md` frontend entry brought up to date.

### Changed

- At startup the server waits for the database, retrying with a growing delay for
  `GOELAND_DB_CONNECT_TIMEOUT_SECONDS` (default 60), instead of exiting on the first failure: a
  pod started before its database no longer crash-loops. The startup budget is that wait plus
  60 s for migrations (it was a fixed 15 s), and SIGTERM now also stops a startup in progress.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- **GLD-043** — A REST call with a query parameter that names no request field (a typo such as
  `?querry=`) answered 500 `UNKNOWN` from the Vanguard transcoder; it now answers 400
  `INVALID_ARGUMENT` naming the parameter (`cmd/goeland-server/queryparams.go`).
- The published container image reported `revision` and `build` as `unknown`: the
  docker-publish workflow now passes `APP_REVISION` and `BUILD_STAMP` like the local build script.

## [0.9.0] - 2026-09-29

This release completes the case spine of spec v2 (Phases 3 to 5): the case timeline
(**GLD-012**), organizational units (**GLD-041**), tasks (**GLD-026**) and circulations
(**GLD-013**). The 16-step demo scenario of the spec now runs end to end. Migrations `0017` to
`0020` apply automatically at startup. **Breaking:** `RecordMetadata.owner_org_id` becomes a
typed reference to an org unit (earlier free-text values are dropped).

### Added

- **GLD-012** — Case timeline ("suivis", spec v2 §26-27): `TimelineService` (`goeland.v1`,
  REST under `/api/cases/{case_id}/timeline` and `/api/timeline-entries`) over migration
  `0017`: `case_timeline_entry` (COMMENT, OPINION, DECISION, REQUEST, RESPONSE, VALIDATION,
  SYSTEM, AI_PROPOSAL) with a business date, an intended visibility (not enforced before
  real authorization) and the DRAFT → VALIDATED / LOCKED / WITHDRAWN lifecycle; only drafts change
  (also enforced by database triggers) and a correction is a new entry naming the corrected
  one. `timeline_document_link` cites logical documents, links them to the case when needed
  and pins the current version on validation. Every timeline mutation is audited on the case.
  SPA "Suivis" panel in the case detail: filters, create / edit / validate / lock / withdraw /
  correct, cited documents with their pinned version.

- **GLD-041** — Organizational units: `OrgUnitService` (`goeland.v1`, REST under
  `/api/org-units` and `/api/org-unit-types`) over migration `0018`: administrable
  `org_unit_type` (seven production types) and `org_unit`, an ORG_UNIT subject in one tree
  without cycles, with a non-unique abbreviation, a label unique among live siblings, an
  immutable external reference and dissolution instead of deletion. Mutations require
  `goeland:admin`. Relationship types `CASE_HAS_ORG_UNIT_LEADER`, `_MANAGER` and
  `_PARTICIPANT`. `cmd/goeland-import-orgunits` optionally imports the real tree (structure
  only) from a read-only replica. SPA "Unités" tree and detail pages, org units in the
  subject picker and the unit type catalogue in the administration page.

- **GLD-026** — Case tasks: `TaskService` (`goeland.v1`, REST under `/api/cases/{case_id}/tasks`,
  `/api/tasks` and `/api/task-types`) over migration `0019`: administrable `task_type`,
  `case_task` (OPEN → IN_PROGRESS → DONE / CANCELLED, reopen with a reason, deadline, origin)
  assigned to one internal user or org unit with a `case_task_assignment` history, "my tasks"
  (mine and my units' through the new `USER_MEMBER_OF_ORG_UNIT` relationship), SYSTEM timeline
  entries on completion and cancellation. `CoreService.SearchUsers` (`/api/users/search`).
  SPA: tasks panel in the case, "Mes tâches" page, unit members, users in the subject picker.

- **GLD-013** — Case circulations: `CirculationService` (`goeland.v1`, REST under
  `/api/cases/{case_id}/circulations`, `/api/circulations` and `/api/circulation-recipients`)
  over migration `0020`: a circulation sends a case to users and org units in ordered steps;
  each recipient gets a task managed by the circulation, answers (FAVORABLE, UNFAVORABLE,
  COMMENT, NOT_CONCERNED, NEED_MORE_INFO) are recorded as locked RESPONSE timeline entries, the
  next step opens once a step has fully answered and the last answer completes the circulation
  with a summary. SPA: circulations panel in the case, answering from "Mes tâches".

### Changed

- Tasks created by a circulation can only be started directly (`task.MoveTx` with
  `MoveOptions`); `timeline.RecordSystemEntryTx` can also write other locked entry types.
- A case with an open circulation can no longer be closed.
- A case with open tasks can no longer be closed (FAILED_PRECONDITION; the SPA explains why);
  the "is this case open" guard is shared as `core.EnsureOpenCaseTx`.
- SPA: a SYSTEM timeline entry no longer offers a correction.
- **Breaking:** `RecordMetadata.owner_org_id` is now a typed reference to an existing, not
  dissolved org unit (UUID); earlier free-text values are dropped by migration `0018`. The
  governance panel shows the owning unit by name. A dissolved unit can no longer be linked.
- E-mail normalization moved to `core.NormalizeEmail` (shared by actor contacts and units).
- A case status change now also records a locked SYSTEM timeline entry, and a case with
  draft timeline entries can no longer be closed (FAILED_PRECONDITION; the SPA explains why).
- The subject picker emits the picked subject so callers can show its label.

## [0.8.0] - 2026-09-24

This release adds the Thing slice (**GLD-016**, spec v2 Phase 2): parcels, buildings and other
business objects with an EPSG:2056 (LV95) PostGIS geometry, linked to cases, documents and
actors. Migration `0016` applies automatically at startup; no breaking change for existing
`goeland.v1` clients. It also fixes the size of small buttons in card titles across the SPA.

### Added

- **GLD-016** — Thing slice: `ThingService` (`goeland.v1`, REST under `/api/things` and
  `/api/thing-types`) over migration `0016`: `thing_type` (generic, parcel or building
  specialization; seeded PARCEL, BUILDING, STREET, TREE, INFRASTRUCTURE, ADVERTISEMENT,
  SPORT_ZONE; administrable), `thing` with an EPSG:2056 (LV95) geometry — GIST-indexed, checked
  valid, inside Switzerland (WGS84 degrees are refused) and of a type fitting the
  specialization — exchanged as GeoJSON with its computed area and an anchor point,
  `thing_parcel` (commune OFS number + unique parcel number, EGRID) and `thing_building`
  (unique EGID, ECA number, construction year, RegBL status). Search by text, parcel number,
  EGRID, EGID, type and LV95 extent (`bbox`). Land-rights relationship types
  `THING_HAS_ACTOR_OWNER`, `_TENANT`, `_SURFACE_RIGHT_HOLDER`, `_FARMER`, `_EASEMENT_HOLDER`.
  SPA things list, creation and detail pages with an SVG geometry preview and a
  map.geo.admin.ch link; the subject picker now finds things (e.g. "case concerns thing").

### Changed

- `core.ApplyInitialGovernance` replaces the governance-copy block of each Connect adapter, and
  the server wires the actor, case and thing modules through one helper.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- SPA: small buttons in card titles (e.g. "Link to a subject") rendered at the title's size:
  lazily loaded component CSS could precede the main stylesheet and invert the Vuetify cascade
  layers; `index.html` now declares the layer order before any stylesheet.

## [0.7.0] - 2026-09-24

This release completes Phase 1b, "usable Actor and Case", from the review of v0.6.0: local SSO
documentation and sign-in hints (**GLD-035**), navigable relationships (**GLD-036**), a subject
picker instead of UUIDs (**GLD-037**), internal users shown by name with a visible admin flag
(**GLD-025**), typed and validated actor complements (**GLD-038**), a person's minimal identity
(**GLD-039**), typed addresses with branches and contact persons (**GLD-014**) and reference data
administration (**GLD-040**). Migrations `0012`–`0015` apply automatically at startup.
**Behavior change** for API clients: malformed actor complements, a person without last name
and a Swiss postal code without four digits are now rejected with INVALID_ARGUMENT.

### Added

- **GLD-035** — README "Running locally with SSO (jwt auth)": go-cloud-k8s-auth redirect
  allowlist and CORS origins, shared JWT settings, and why the SPA must be opened on
  `localhost` rather than `127.0.0.1`; the sign-in panel detects that loopback mismatch and
  offers the right link, and names the origin the auth service must allow.
- **GLD-036** — Relationship rows link to the related case, document or actor page (real
  links: keyboard and middle-click work); detail pages reload when following such a link.
- **GLD-037** — The link dialog searches the subjects of the chosen relationship type's
  target kind (actors, cases, documents; accent-insensitive, by name, title or reference)
  instead of asking for a UUID.

- **GLD-025** — Internal users: every verified caller is recorded in `app_user` (migration
  `0012`) as a USER subject — created on first sight (`USER_REGISTERED`), updated when its name
  or admin flag changes (`USER_PROFILE_UPDATED`) — by a `core.RecordingVerifier` wrapping the
  token verifier (best effort, never fails authentication). New `CoreService.GetCurrentUser`
  (`GET /api/me`) and `BatchGetUsers` (`GET /api/users:batchGet`). The SPA shows names instead
  of numeric ids in governance and audit, and the signed-in user's e-mail, rights and an
  administrator badge. `GOELAND_DEV_USER_ADMIN=true` makes the dev user an administrator.

- **GLD-038** — Actor complements ("contacts") are validated and stored normalized per type,
  in the API and mirrored in the SPA: phones and fax in E.164 (`021 315 22 22` →
  `+41213152222`), bare e-mail addresses, http(s) websites, `Case postale <n>`, IDE with its
  modulo-11 check digit (`CHE-123.456.788`), VAT (IDE + MWST/TVA/IVA), ABACUS debtor digits,
  commercial register identifier or URL; OTHER needs a label. The actor form explains usual
  name versus legal name (RC) and the name complement, calls the list "Complements (phone,
  e-mail, identifiers)" with a per-type placeholder, note field and message, and the detail
  page shows formatted values with tel:/mailto:/web links. Editing an actor now validates the
  form before saving. **Behavior change:** malformed complement values are rejected with
  INVALID_ARGUMENT (no production data yet).

- **GLD-039** — Person minimal identity: `PersonDetails` gains `salutation` (new `Salutation`
  enum: Madame, Monsieur, neutral, unspecified), `last_name` (required when creating or editing
  a person) and `first_name` (migration `0013`, person-only by a CHECK constraint). A person's
  `display_name` may be omitted and is then derived as "<first> <last>"; search also matches
  first and last names (accent-insensitive); actor audit events record the identity. The SPA
  person form has salutation, first and last name, and proposes the usual name from them.
  No birth date, AVS number or civil-registry data is stored.

- **GLD-014** — Actor addresses: `ActorAddress` in `Actor`, `CreateActorRequest.addresses` and
  `UpdateActorRequest.replace_addresses` + `addresses` (migration `0014`: `address` rows linked M:N
  by `actor_address` with a role — head office, branch, correspondence, billing, residence,
  other — and at most one principal; the first becomes principal when none is; a Swiss postal
  code has four digits). Replacing addresses ends the previous links instead of deleting them,
  and is audited. New relationship types `ACTOR_BRANCH_OF_ACTOR` and
  `ACTOR_CONTACT_PERSON_OF_ACTOR`; `GetActor` now returns relationships in both directions. The
  SPA edits addresses (principal star, per-role fields, CH postal code check), shows them as
  cards with a map.geo.admin.ch link, and the actor page can link, end and unlink subjects.

- **GLD-040** — Reference data administration for `goeland:admin` users: `CreateCaseType` /
  `UpdateCaseType`, `CreateRelationshipType` / `UpdateRelationshipType`,
  `CreateOrganizationCategory` / `UpdateOrganizationCategory`, `CreateDocumentType` /
  `UpdateDocumentType` (REST `POST` / `PATCH` on the existing collections) and
  `CoreService.ListReferenceChanges` (`GET /api/reference-changes`). Codes are immutable
  (`^[A-Z][A-Z0-9_]{1,99}$`), relationship kinds and direction too, entries are deactivated
  rather than deleted, and every change is written with its before/after state, operator and
  reason to the append-only `reference_change` log (migration `0015`) in the same transaction.
  The SPA has an Administration page (admins only) with one tab per catalogue and the log.

### Changed

- The SPA opens on the case list (`/`) instead of the document list.
- The audit timeline labels the operator "By" (fr-CH "Par") instead of "Actor", which
  suggested an external ACTOR.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- SPA dev mode: a wrong dev token was accepted by the SPA, which then failed every call;
  the token is now checked with `GET /api/me` before signing in and a rejection is shown.

## [0.6.0] - 2026-09-24

This release opens spec v2 Phase 1: the Case slice (**GLD-011**) and ending a relationship as
distinct from unlinking it (**GLD-034**), both usable from the embedded SPA. Migrations `0010`
and `0011` apply automatically at startup; no breaking change for existing `goeland.v1` clients.

### Added

- **GLD-011** — Case slice: `CaseService` (`goeland.v1`, 7 RPCs with REST bindings under
  `/api/cases` and `/api/case-types`) over migration `0010` (`case_type` with a reference
  namespace, `case_file` with its status lifecycle and search vector). A case gets a business
  reference allocated in its type namespace; statuses OPEN / IN_PROGRESS / SUSPENDED / CLOSED
  follow an explicit transition table, closing and reopening require a reason, and a closed
  case rejects edits until reopened. New relationship types `CASE_HAS_ACTOR_OWNER`,
  `_ARCHITECT`, `_CONTRACTOR` and `CASE_RELATED_TO_CASE`. SPA case list, creation and detail
  pages (edit, transitions, links, audit), and a `pkg/integration` lifecycle test.
- **GLD-034** — `CoreService.EndRelationship` (`POST /api/relationships/{id}/end`): records
  that a relationship ended by setting `valid_to` (server time by default, a future date
  schedules the end, never before `valid_from`) with a `RELATIONSHIP_ENDED` audit event; the
  edge stays listed as history, distinct from `UnlinkSubjects` for a mistaken edge. Migration
  `0011` limits uniqueness to open edges, so an ended role can be given again, and adds a
  validity-order check. The SPA relationship tables show validity and an "end" action.

### Changed

- `core.ErrInvalidState` maps to `FAILED_PRECONDITION` for operations the current state
  forbids; wire helpers (`core.ParseUUID`, `StructFromMap`, `ToConnectError`, …) and the
  `coretest` stub repository replace per-domain copies in the Connect adapters and tests.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- SPA sign-in: in `jwt` mode the app bar "Sign in" button was invisible (primary on the primary
  app bar), leaving only "Sign in to access the application." with no way forward. The signed-out
  screen now explains how to sign in for the configured mode (SSO button and retry, or the dev
  token field) and reports an unreachable authentication service; navigation is hidden until
  signed in.
- SPA: the case search field showed a raw i18n key, the link dialog title always said
  "document", and the subject identity card used the document icon for every kind.

### Security

- `make vuln-check` (govulncheck, pinned as a `go.mod` tool) joins `make release-check`: a
  vulnerability the code can actually reach now fails CI and the release, before the image scan.
- `.trivyignore`: `GO-2026-5932` re-verified against x/crypto v0.57.0 (not linked, not reachable
  per govulncheck) and given an `exp:2026-12-31` date so the suppression lapses and must be
  re-reviewed; every entry now needs an expiry.

## [0.5.0] - 2026-09-24

This release closes the spec v2 Phase 0 alignment: spec v2 adopted (**GLD-002**), a business
reference on every subject (**GLD-022**), the Document / DocumentVersion / ContentBlob split with
global deduplication and automatic document reuse (**GLD-023**), and a domain-neutral BlobStore
interface (**GLD-024**). It also clears the SonarQube dashboard with local parity gates and moves
to Go 1.27.1. **Breaking** for `goeland.v1` document clients (no production client yet);
migrations `0007`–`0009` apply automatically at startup.

### Added

- **GLD-024** — `pkg/blobstore`: domain-neutral, context-aware content-bytes contract (`Store`
  with `Put` / `Get` / `Delete`, `ErrNotFound`, `ErrInvalidRef`; spec v2 §23). The local store
  moves to `pkg/blobstore/filestore` and implements it (cancellation-aware writes, no partial
  file on failure); `pkg/blobstore/blobstoretest` is the conformance suite any implementation
  (e.g. the future S3 store) must pass. The document service and the download
  endpoint depend only on the interface; downloads keep range support for seekable objects.
- **GLD-023** — Document / DocumentVersion / ContentBlob split (spec v2 §15-22). Migration `0008`
  adds `content_blob` (SHA-256 unique: identical content stored once) and `document_version`
  (append-only, explicit `document.current_version_id`; final and record versions immutable and
  versions never deleted, enforced by a trigger) with a lossless backfill; `0009` drops the
  superseded document columns. The upload endpoint ingests content through
  `document.Service.IngestContent` (server-side digest, global deduplication, duplicate bytes
  removed) and returns a `contentBlobId`; `CreateDocument` takes it and **automatically reuses**
  the live document already holding that content (`reused`, `DOCUMENT_REUSED`, case link). New
  `AddDocumentVersion` / `ListDocumentVersions` RPCs; finalize validates the current version. SPA:
  versions panel, reuse notice, integrity on the current version. Integration tests cover
  deduplication (incl. concurrent uploads), reuse across cases, shared blobs, immutability.
- **GLD-022** — Business reference on every subject (v2 §8): migration `0007` adds
  `subject_ref.business_ref` + `business_ref_namespace` (unique per namespace, free and
  non-unique without one) and a `business_ref_counter` allocator producing `YYYY-NNNNNN` per
  namespace and Europe/Zurich year, serialized by a row lock and gap-free on rollback.
  `CoreService.CreateSubjectRef` accepts an optional `business_ref` (explicit value or
  allocation); new `AssignBusinessRef` (`POST /api/subjects/{subject_id}/business-ref`, audited
  as `BUSINESS_REF_ASSIGNED`, one reference per subject) and `LookupSubjects`
  (`GET /api/subjects:lookup`). The SPA identity card shows the reference. Covered by unit tests
  and PostgreSQL integration tests, including concurrent allocation.

### Changed

- **Breaking (goeland.v1, no production client yet):** `Document` loses `storage_ref`,
  `mime_type`, `file_size_bytes`, `sha256`, `sha256_verified_at`, `version`,
  `previous_version_id`, `is_final`, `is_record`, `page_count` (now on `current_version` /
  its `content`); `CreateDocumentRequest` loses the file fields and `previous_version_id` in
  favour of `content_blob_id`. Removed field numbers and names are reserved.
- **Go 1.27.1** (`go.mod`, `golang:1.27-alpine` builder, README); `go fix` modernizers applied
  (`errors.AsType`, `sync.WaitGroup.Go`).
- SonarQube maintainability/reliability/security findings of the full dashboard: production Go
  functions refactored to cognitive complexity <= 15 (doccheck, document create, config, migrator,
  actor update), SPA error mapping and API client split, clickable list rows keyboard-accessible,
  `String(unknown)` removed from validation rules, deprecated `word-break: break-word`, error
  output to stderr and positional-parameter locals in scripts, `get_jwt_token.sh` refuses to send
  credentials in clear text to a non-loopback host. False positives are handled at the source:
  `.sonarcloud.properties` declares the tests as tests and excludes generated code and the
  PostgreSQL migrations (analysed by Sonar's Oracle PL/SQL rules).
- Local Sonar-parity gates so these findings do not come back: `make cognitive-check`
  (`gocognit`, pinned as a `go.mod` tool) inside `make check`; the SPA ESLint config enables
  `sonarjs/cognitive-complexity`, `vuejs-accessibility` keyboard rules and a clickable-`<tr>` rule.
- SonarQube findings: table headers carry `scope="col"` (21 × Web:TableHeaderHasIdOrScopeCheck);
  CI/release/docker-publish install buf through `bufbuild/buf-action` pinned by SHA with the
  binary's sha256 verified instead of `go install` (githubactions:S8545); the graceful shutdown
  derives its timeout from `context.WithoutCancel(ctx)` (godre:S8239).
- `POST /api/documents/upload` now requires `goeland:write` and `GET /api/documents/download`
  `goeland:read` (previously any valid token).
- Helper scripts (`buf_generate.sh`, `create_k8s_configmap_from_env.sh`, `execWithEnv.sh`,
  `get_jwt_token.sh`) use bash `[[ … ]]` tests instead of `[ … ]` (SonarQube shell rule).
- **GLD-002** — **Spec v2 adopted** as the active statement of intent:
  `requirements/goeland_poc_domain_model_agent_v2.md` (renamed from its review draft); the v1
  spec stays as immutable history. `IMPLEMENTATION_STATUS.md` gains the v2 alignment table
  (§0, v2 §57) and the reconciliation decisions (§3g): automatic document reuse on identical
  content (confidentiality risk accepted until real authorization), API evolved in place in
  `goeland.v1`, Document alignment before Case, explicit current version, lifecycle mapping,
  outbox from Phase 7, minimal USER/ORG_UNIT before Task, business_ref allocation, EPSG:2056.
- `docs/ROADMAP.md` re-ordered on the v2 phases (Phase 0 alignment, Case, Thing, Timeline,
  Task, Circulation, Security, Provenance/Outbox/Export, AI, Workflow) with new tasks for
  business_ref, the Document/Version/Blob split, the BlobStore interface, USER/ORG_UNIT, Task,
  provenance, outbox, export, retention, sensitive read audit, AI proposals, workflow and
  relationship ending; `[-]` marks a superseded task.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- `core.LinkSubjectsTx` mapped the active-edge unique violation only on `Query`, but pgx reports
  it when rows are read: a duplicate link surfaced as `INTERNAL` instead of `ALREADY_EXISTS`.

## [0.4.3] - 2026-09-23

Maintenance patch clearing the remaining fixable MEDIUM findings of the v0.4.2 image scan.

### Security

- `golang.org/x/crypto` v0.55.0 → v0.57.0 (CVE-2026-56855, CVE-2026-78662: `x/crypto/ssh`
  denial of service).
- CEL engine `github.com/google/cel-go` v0.26.1 (GHSA-gcjh-h69q-9w9g) replaced by
  `cel.dev/cel-go` v0.32.0, through `connectrpc.com/validate` v0.6.0 → v0.7.0 and
  `buf.build/go/protovalidate` v1.0.0 → v1.4.0 (request validation behavior re-checked).
  Transitive `x/net`, `x/sync`, `x/sys`, `x/text`, `x/exp`, `genproto` and `protobuf`
  v1.36.12 follow. The rebuilt binary scans clean for every fixable finding.

## [0.4.2] - 2026-09-23

Security patch: the v0.4.1 image was blocked by the Trivy publication gate, so no v0.4.1
image exists; use v0.4.2.

### Security

- `github.com/labstack/echo/v4` v4.14.0 → v4.15.3 (CVE-2026-55677, HIGH: information disclosure
  via URL path decoding discrepancy).
- `golang.org/x/crypto` v0.54.0 → v0.55.0 (CVE-2026-56854, HIGH: `x/crypto/ssh` authentication
  bypass). Both are indirect dependencies (via go-cloud-k8s-common-libs); `go mod tidy` also
  raised `labstack/gommon`, `mattn/go-isatty`, `x/text` and `x/time`. The rebuilt binary scans
  clean for fixable HIGH/CRITICAL findings.

## [0.4.1] - 2026-09-23

This release makes documentation part of the build: **GLD-001** adopts the go-pdf-forge
documentation quality contract, and one gate (`make release-check`) now runs identically
locally, in CI and before any publication. No API, wire or schema change.

### Added

- **GLD-001** — **Documentation quality contract** (`docs/DOCUMENTATION.md`, slice 1 of 5): the normative
  contract for human and agent contributors, ported from `go-pdf-forge` and referenced from
  `AGENTS.md` and the README.
- `cmd/doccheck`: parameterized port of the go-pdf-forge checker (`--version-file`,
  `--version-name`, `--banner-prefix`) with accepted/rejected-case tests; it refuses a
  `Version` declared as a variable.
- `scripts/check_documentation_claims.sh`: executable claims tying stable defaults and security
  facts (upload limit, blob dir, jwt default, scopes, server-side operator identity, migration
  lock key) to their sources; reports every failing claim.
- Make gates `godoc-check`, `atlas-check`, `docs-assert`, `docs-check`, `fmt-check`,
  `front-check`, `check`, `version-check`, `changelog-check`, `scripts-check`, `binary` and
  `release-check`; new `.github/workflows/ci.yml` runs `make release-check` on every push/PR.
- `docs/atlas.md` (slice 2 of 5): one responsibility line for each of the ~190 non-ignored files,
  grouped by area, checked in both directions by `make atlas-check`.
- `requirements/goeland_poc_domain_model_agent_v2_from_ChatGPT_20260923.md`: proposed v2 revision
  of the spec, versioned for review (not yet normative).

- GoDoc contracts (slice 3 of 5) for every package and exported API, including all `db`-tagged
  model fields: nullability, units, bounds, enum values, generated columns, operator-vs-actor
  identity, transaction and audit responsibilities, and the errors each tx helper returns.

- Protobuf contract comments (slice 4 of 5): `buf.yaml` enables the `COMMENTS` lint category;
  every service, RPC (with its required scope, audit event and error codes), message, field,
  enum and enum value in `core.proto`, `document.proto` and `actor.proto` is documented. The
  regenerated Go bindings differ only in comments and the OpenAPI gains field and operation
  descriptions on unchanged routes; `buf breaking` against the previous commit is clean.

- Roadmap and guarded release (slice 5 of 5): `docs/ROADMAP.md` owns implementation order with
  stable `GLD-NNN` task IDs (backlog migrated from the local scratch notes, plus five API-honesty
  fixes found while documenting the contracts, now open roadmap tasks).
  `scripts/check_release_traceability.sh` (with self-tests) enforces done tasks ↔ dated changelog
  sections in both directions; `make roadmap-check` and `make release-traceability-check` join
  `make release-check`, which also requires `goeland-server --version` to report `Version`.
- `goeland-server --version` prints `<app> v<Version> (revision …, built …)` and exits.
- `scripts/check_release_tag.sh` and `scripts/changelog_section.sh`: tag = `v` + `Version`
  guard and changelog-backed release notes for the publication workflows.

### Changed

- `make release` / `scripts/02_tag_new_release_github.sh` is now a guarded release:
  `CONFIRM_RELEASE=vX.Y.Z`, clean `main`, tag absent locally and on origin, `make release-check`,
  annotated tag, atomic push of `main` and the tag (previously a lightweight tag and
  `git push --tags`).
- `release.yml` and `docker-publish.yml` verify the tag against `Version` and run
  `make release-check` before building or publishing anything (the release workflow previously
  ran no check; docker-publish ran only the unit tests). Release notes come from the changelog.
- `requirements/IMPLEMENTATION_STATUS.md` §5 now points to the roadmap instead of duplicating
  the slice order.
- `pkg/core` list scans embed `SubjectRelationship` / `AuditEvent` in their row structs (the pattern
  the document and actor domains already use) instead of duplicating every column field.
- `pkg/version`: identity values and `Version` are now constants; only `Revision` and
  `BuildStamp` stay variables injected with `-ldflags -X`.
- README announces `Current version: **v0.4.0**` (checked by `make version-check`).

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- `Makefile`: the no-`.env` branch was tab-indented before the first target, so every `make`
  invocation on a checkout without `.env` (CI, release runners) stopped with "recipe commences
  before first target". Found by the first CI run of the new gate; nothing had been published.
- Frontend `bun.lock` regenerated: it predated the `overrides` block of `package.json`, so
  `bun install --frozen-lockfile` failed with current bun (no package version changed).
- Pre-existing ESLint (`unicorn/numeric-separators-style`) and `gofmt` (`pkg/actor/model.go`)
  violations, surfaced by the new gates.

## [0.4.0] - 2026-07-10

### Added

- **Actor component** (`pkg/actor`, spec §6.4) — the external-party domain: physical
  **persons** and moral **organizations**, modelled from the real production Goéland
  `Acteur` schema. New `ActorService` (proto-first, `proto/goeland/v1/actor.proto`) with
  6 RPCs (`CreateActor`, `GetActor`, `UpdateActor`, `SearchActors`, `DeleteActor`,
  `ListOrganizationCategories`), REST-annotated under `/api/actors`.
  - Migration `0006_actor.sql`: `actor` (1:1 with an ACTOR `subject_ref`, `actor_kind`
    PERSON/ORGANIZATION discriminator, accent-insensitive `search_vector`), `actor_contact`
    (typed contact channels + business identifiers IDE/VAT/ABACUS/registre du commerce), and
    `organization_category` seeded with the **33 real production categories**. DB CHECK
    constraints keep person-only and organization-only columns from crossing over.
  - **Roles stay out of the entity**: actors attach to cases/documents/things only through
    typed `CoreService` relationships (`CASE_HAS_ACTOR_*`, `DOCUMENT_*_ACTOR`), so the
    production 46-role vocabulary maps onto `relationship_type` in the later Case/Thing slices.
  - **No personal data**: the PERSON specialization carries only an `is_ch_register` flag +
    an opaque `ch_register_ref` — civil-registry identity stays in the source system.
  - Reuses the core primitives (subject_ref + record_metadata + audit_event) so an actor and
    its governance are created atomically; every mutation is non-destructive and audited.
  - **Embedded web UI**: full Actor panel in the Vue 3 + Vuetify 4 SPA (list/search, create
    with typed contacts, detail/edit, activate/deactivate, soft-delete, read-only governance/
    audit and incoming relationships), bilingual fr-CH/en.
  - **Tests**: new `pkg/integration` actor lifecycle + specialization coverage (org create with
    contacts → search → update/label-sync → case→actor link → soft-delete → audit; person
    PII-free; organization `legal_name` required), verified against a real PostGIS database.

## [0.3.3] - 2026-07-10

### Security

- **CI vulnerability gate**: `docker-publish` and `cve-trivy-scan` now fail on fixable
  HIGH/CRITICAL Trivy findings. In `docker-publish` the gate runs before the push step,
  so a vulnerable image is never published; both jobs still upload SARIF to the Security
  tab (the gate runs after the upload and reuses the cached DB).
- **Weekly re-scan**: `cve-trivy-scan` now also runs on a schedule (Mondays 06:00 UTC)
  to catch CVE drift against an already-shipped image, since new advisories can turn a
  previously clean image red with no code change.
- **`.trivyignore`**: documents and suppresses `GO-2026-5932` (`x/crypto/openpgp` is
  unmaintained but not linked into the binary — it is pulled transitively via Echo's
  `acme/autocert`, and the advisory is matched only from the module version in build
  metadata). Scoped to that one advisory so real CVEs still surface and still trip the gate.

## [0.3.2] - 2026-07-09

### Security

- **Dependency & toolchain bump to clear CVEs in the published image** (Trivy
  `gobinary` scan of `ghcr.io/.../go-cloud-k8s-poc-2026` went from 22 findings —
  13 HIGH / 7 MEDIUM — to 1 informational advisory). All findings were in
  transitive `golang.org/x/*` modules and the Go stdlib; the app imports none of
  the vulnerable SSH/OpenPGP code paths, but the modules were flagged by version.
  - `golang.org/x/crypto` v0.46.0 → v0.54.0 (clears the `x/crypto/ssh` disclosure
    batch, CVE-2026-39827…46598).
  - `golang.org/x/net` v0.48.0 → v0.57.0 (clears `x/net/html`, `http2`, `idna`).
  - `golang.org/x/sys` v0.39.0 → v0.47.0.
  - Go directive `1.26.4` → `1.26.5` (clears stdlib CVE-2026-39822, CVE-2026-42505).
  - Remaining `GO-2026-5932` (`x/crypto/openpgp` unmaintained) has no fix and is
    not imported; it is `UNKNOWN` severity and outside the CI Trivy scope.

## [0.3.1] - 2026-07-09

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- **CI (`docker-publish`)**: the `Run Unit Tests` step compiled `cmd/goeland-server`,
  whose `//go:embed goeland-front/dist/*` requires the built SPA, but `dist/` is
  git-ignored and had not been produced yet on a clean checkout — the job failed with
  `pattern goeland-front/dist/*: no matching files found`. A Bun setup + frontend build
  step (mirroring the Dockerfile, with `oven-sh/setup-bun` pinned to a commit SHA) now
  runs before the tests so the embed resolves.

## [0.3.0] - 2026-07-09

CI, reproducible container builds, and the first automated database integration
tests, from the technical review (`reports/report_20260709_gpt-5.md`, quick wins
1, 2, 3, 4, 5, 7, 8; #6 metrics/tracing deferred). Verified against PostgreSQL
(Go build/vet/tests green; integration tests green against a PostGIS database).

### Added

- **Database integration tests** (`pkg/integration`): the embedded migrations are
  applied to a real PostgreSQL, then a document is walked through its whole lifecycle
  — create, full-text search, metadata update, link to an ACTOR subject, finalize+lock,
  locked-update rejection (`ErrLocked`), soft delete, deleted-mutation rejection
  (`ErrDeleted`), and audit-trail assertions — plus a migrations idempotency + seed-data
  check. Gated on `GOELAND_TEST_DATABASE_URL` and skipped when unset, so `go test ./...`
  stays green without a database. The target DB needs the PostGIS/pgcrypto/pg_trgm/unaccent
  extensions.
- **CI** (`.github/workflows`): `cve-trivy-scan` (Trivy image CVE scan on push/PR to
  `main`), `docker-publish` (unit tests + build/scan/publish the image on version tags),
  and `release` (cross-compiled `linux/amd64` + `linux/arm64` binaries on version tags).
  The Go version is sourced from `go.mod` (`go-version-file`) and third-party actions are
  pinned to commit SHAs; Trivy uses a post-incident-safe pinned version.
- **`docs/PRODUCTION_READINESS.md`**: deployment contract covering required PostgreSQL
  extensions, startup-migration behavior, blob-storage persistence, auth settings, health/
  readiness probes, secrets, and the known POC limitations (coarse authz, node-local blobs).

### Changed

- **Self-contained Docker build**: the image now builds the embedded Vue/Vuetify frontend
  in a dedicated `oven/bun` stage before the Go build, so `docker build` is reproducible
  from a clean checkout. Previously `//go:embed goeland-front/dist/*` required a pre-built,
  git-ignored `dist/` to already be present in the build context. `.dockerignore` now
  excludes `node_modules`/`dist` to keep the context lean.
- **Deterministic Go package discovery**: `make test` and `make lint` exclude packages under
  the frontend `node_modules` tree, so `bun install` no longer pollutes `go list ./...`
  (previously a `flatted/golang` package leaked into `./...`).
- **Admin scope naming**: the wildcard admin scope is now `goeland:admin` (was the stale
  cross-project `notes:admin`) across the auth adapter and its tests. This is internal
  naming only — the scope is assigned from the verified `IsAdmin` claim, not read from
  client-supplied token scopes — so no external token depends on the old string.

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- **Frontend token remint** (`src/stores/auth.ts`): JWTs are re-minted at ~80% of their
  lifetime and never scheduled past expiry. The previous 30-second floor could schedule a
  remint *after* a short-lived token had already expired, causing an avoidable auth lapse.

## [0.2.1] - 2026-07-08

Internal readability refactor with no behavior change. Verified against PostgreSQL
(Go build, vet, and tests green).

### Changed

- Repository queries now use pgx v5 **named parameters** (`@name` bound through
  `pgx.NamedArgs`) instead of positional `$1, $2, …` placeholders. The SQL and the
  Go call sites read against each other by name, so the 21-column document insert and
  the multi-filter search/list queries are no longer position-fragile. Column-to-`db`-tag
  scanning is unchanged. The single-parameter migration bookkeeping queries in
  `pkg/core/module/migrate.go` stay positional.

## [0.2.0] - 2026-07-07

First embedded web UI for the POC plus document file upload. The document
component is now exercisable end-to-end from the browser by an authenticated
user (dev-token or JWT via `go-cloud-k8s-auth`). Verified against PostgreSQL
(Go build/vet/tests green; frontend type-check, lint, and build green).

### Added

- **Embedded web UI** (`cmd/goeland-server/goeland-front`): a Vue 3 + Vuetify 4
  SPA (Vite/bun, vue-i18n, Pinia, vue-router) embedded via `//go:embed` and served
  at `/` with SPA fallback to `index.html`. First vertical slice of the **Document**
  module — search/list, create (with file upload), detail, edit metadata, finalize,
  verify integrity, link/unlink subjects, soft-delete — plus read-only **governance**
  and **audit** panels and the transversal **Core** components (subject identity,
  record metadata, audit timeline, relationship table). Bilingual (fr-CH default, en)
  with strict codes-to-API / labels-via-i18n discipline and state rules
  (locked/final/deleted disable mutations; audit is read-only; critical actions are
  dialog-confirmed). Typed REST-fetch client with humanized/translated errors.
- **Document file upload** (metadata-first): out-of-proto `POST /api/documents/upload`
  (multipart) streams bytes to a local blob store, computes sha256/size/mime
  server-side, and returns an `internal://…` `storage_ref` that the client passes to
  `CreateDocument` (so validation/governance/audit still flow through the proto path).
  `GET /api/documents/download?ref=…` streams a blob back. Both endpoints carry their
  own bearer check (they bypass the Connect interceptor) and a larger body cap. New
  `pkg/document/filestore` package with unit tests and a path-traversal guard.
- **`GET /config`** endpoint exposing `{authMode, authBaseUrl}` so the SPA drives
  either dev-token or JWT (silent-mint from the `go-cloud-k8s-auth` SSO session) auth.
- **Makefile `front-build`** target (`bun install && bun run build`), wired as a
  prerequisite of `run` and `build` so the embedded `dist/` is current before
  `go build`/`go test` (required by `go:embed`).
- Config: `GOELAND_DOCUMENT_PATH` (default `./go_documents`, gitignored) and
  `GOELAND_MAX_UPLOAD_BYTES` (default 100 MiB).

### Changed

- The Vanguard transcoder is now mounted on explicit prefixes (`/api/` and each RPC
  service path) instead of the root catch-all, letting the embedded SPA own `/`.

## [0.1.0] - 2026-07-07

Hardening pass from the technical review (`reports/report_20260707_codex.md`, all 10
quick wins) plus a first-class REST surface. Verified end-to-end against PostgreSQL
(build, vet, `buf lint`, and tests green).

### ⚠ BREAKING CHANGES

- Removed the client-supplied `actor_user_id` field from every request message.
  The acting **operator** is now always derived server-side from the authenticated
  principal (`core.OperatorID`), so audit attribution can no longer be forged.
  This is distinct from a domain **ACTOR** (an external person/organization, e.g. a
  document's author) which is never authenticated and is recorded as an `ACTOR`
  subject linked by a typed relationship (`DOCUMENT_AUTHORED_BY_ACTOR`, …).

### Added

- **REST/JSON surface** via `google.api.http` annotations on every `CoreService`
  (spec §13.6) and `DocumentService` (spec §13.3) RPC. Vanguard serves these
  alongside Connect/gRPC (`/api/subjects`, `/api/relationships`,
  `/api/relationship-types`, `/api/documents`, `/api/document-types`, …). The REST
  paths need no `Connect-Protocol-Version` header.
- Regenerated **OpenAPI** (`api/openapi/goeland.swagger.yaml`) now documents the
  real REST paths (previously empty).
- Atomic lifecycle guard `core.EnsureMutableTx` (`SELECT … FOR UPDATE`) and a
  request-id context (`X-Request-ID` → `audit_event.request_id`).
- Unit tests: operator identity, error mapping, request-id context, document
  validation, lock propagation, and hash comparison.

### Changed

- `VerifyDocumentIntegrity` is now **non-mutating and non-probative**: it reads no
  storage bytes, writes nothing (read-scoped), and a blank expected hash is never
  reported as verified. Proto/docs no longer overclaim "strong integrity".
- Title updates keep `subject_ref.display_label` in sync with `document.title`.
- Access logs record HTTP status + response bytes; the server mounts the shared
  Vanguard transcoder as the catch-all route.
- Dockerfile: ships CA roots, injects version ldflags via build args, and pins the
  builder to `golang:1.26-alpine`.
- `scripts/create_k8s_configmap_from_env.sh` renders only non-secret keys and never
  prints secret values (Secret creation is handled separately).

- The HTTP plumbing of the server left `cmd/goeland-server` for `internal/platform/httpserver`
  (GLD-115, step 1): the request id, request log, panic recovery, tracing and request metrics
  middlewares, the security headers and the CSP builder (the origins of a configuration stay with
  the server), the bearer check of the routes outside the transcoder, the REST routes with the
  unknown query parameter guard and the transcoder mount, and the SPA handler. The traces moved to
  `internal/platform/observability` (their instrumentation scope is now the module path), the
  request id context from `core` to `internal/platform/requestid`. No behaviour change.
- The routes outside the proto contract are mounted by their modules (GLD-115, step 2):
  `MountHTTP` of the document module (upload, content), of the portal module (the citizen's
  upload and download, which reuse the document module's `IngestUpload` and `ServeStoredContent`)
  and of the case export module (archive download). The upload limit is now part of the document
  and portal module configurations, which refuse to mount an upload without it. Same paths,
  scopes and answers.

### Fixed

- Granting the runtime role (`goeland-server migrate`, and every test building such a role)
  could fail with `tuple concurrently updated` when two grants or role cleanups ran at once on
  one database, as test packages running in parallel do: `GRANT ... ON ALL TABLES` and
  `DROP OWNED BY` rewrite the access lists of every table. They now take the migrations' advisory
  lock for their transaction (`coremodule.LockSchemaTx`), so schema and privilege changes run one
  at a time; `TestRuntimeRoleGrantsConcurrently` reproduced the failure on every run before.
- Lifecycle invariants are now enforced: `UpdateDocumentMetadata`, `FinalizeDocument`,
  `DeleteDocument`, and relationship links reject **locked** or **soft-deleted**
  records (`failed_precondition`).
- `previous_version_id` now also creates the `DOCUMENT_PREVIOUS_VERSION` graph edge
  atomically; inactive document/relationship types are rejected on use.
- Ambiguous `id` column reference in the relationships JOIN query (now `sr`-qualified).
- Dockerfile `make mod-download` ran before the Makefile was copied; now uses
  `go mod download` directly.

### Security

- Trustworthy audit attribution (operator derived from the authenticated principal;
  see BREAKING CHANGES).
- Honest, non-mutating integrity verification (no false assurance).
- Container image includes CA roots so outbound TLS (PAT introspection,
  certificate-verifying PostgreSQL) works.

## [0.0.2] - 2026-07-06

### Added

- Accent-insensitive full-text search for documents (migration `0005`,
  `immutable_unaccent`): "chateau" matches "château".
- `requirements/IMPLEMENTATION_STATUS.md` living tracker (spec vs. implementation).

## [0.0.1] - 2026-07-06

### Added

- Initial Goéland POC scaffold: proto-first (buf), ConnectRPC + Vanguard, pgx raw
  SQL, PostgreSQL with embedded dbmate migrations, PostGIS-ready.
- **Transversal core** (`pkg/core`): `subject_ref`, `record_metadata`, `audit_event`,
  `relationship_type`, `subject_relationship` → `CoreService`.
- **Document** component (`pkg/document`, modern GED slice) → `DocumentService`.
- Bundleable `pkg/<domain>/module` pattern; `cmd/goeland-server` composes both
  modules on one shared pool/transcoder/auth verifier.

[0.3.2]: #032---2026-07-09
[0.3.1]: #031---2026-07-09
[0.3.0]: #030---2026-07-09
[0.2.1]: #021---2026-07-08
[0.2.0]: #020---2026-07-07
[0.1.0]: #010---2026-07-07
[0.0.2]: #002---2026-07-06
[0.0.1]: #001---2026-07-06
