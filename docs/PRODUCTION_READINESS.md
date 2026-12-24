# Production Readiness

This page is the deployment contract for the Goéland POC server (`cmd/goeland-server`):
what the database must provide, how migrations behave, how blobs persist, how auth is
configured, which probes to wire, and which values are secrets.

> **Status: POC.** The server basics are production-shaped (timeouts, graceful shutdown,
> health/readiness, structured logs, request IDs, non-root scratch image) and access is
> enforced per subject, filtered in every search and list. What is **not** production-grade
> yet is called out explicitly below — chiefly **node-local blob storage**. Read
> [Known limitations](#known-limitations) before exposing this to real data.

## 1. Database

PostgreSQL is required. The schema is created by embedded migrations, applied by the schema
owner (see §2).

### Required extensions

Migration `0001_subject_core.sql` runs `CREATE EXTENSION IF NOT EXISTS` for:

| Extension  | Purpose                                              |
|------------|------------------------------------------------------|
| `pgcrypto` | `gen_random_uuid()` for subject/document identifiers |
| `pg_trgm`  | trigram indexing for search                          |
| `unaccent` | accent-insensitive full-text search (migration 0005) |
| `postgis`  | LV95 geometry of things (`thing.geometry`, GIST index) |

`CREATE EXTENSION` requires a role with sufficient privileges (superuser for PostGIS), so
**the extensions must be installable on the target instance** — use a PostGIS-enabled image
(e.g. `postgis/postgis`), not plain `postgres`. A managed instance must have these
extensions allow-listed. Once created, the schema owner needs no superuser privilege.

### Connection

Provide **either** a full DSN or the individual parts (the DSN wins):

- `DATABASE_URL` — e.g. `postgres://user:<db-password>@host:5432/goeland_poc_db?sslmode=verify-full`
- or `DB_HOST` / `DB_PORT` / `DB_NAME` / `DB_USER` / `DB_PASSWORD` / `DB_SSL_MODE`
  (`DB_PASSWORD` is required when `DATABASE_URL` is unset).

Outside the `dev` and `demo` modes, the server, `goeland-server migrate` and `goeland-server notify` refuse to start when a
remote database is reached without verifying its certificate and name (GLD-108): use
`sslmode=verify-full` (`DB_SSL_MODE=verify-full`, with `sslrootcert` when the server's CA is not
in the system store). A database on the same machine (loopback, Unix socket) needs no TLS. The
settings are read as pgx uses them, so `PGSSLMODE` and the fallback hosts count too. A deployment
whose database link is protected otherwise (a private network, a proxy) opts out explicitly with
`GOELAND_DB_INSECURE_TRANSPORT=true`.

Pool size is capped by `GOELAND_DB_MAX_CONNECTIONS` (default 10, range 1–1000). Size it
against `max_connections` × replica count.

The server sets two session parameters on its own connections (nothing to configure on the
instance), both measured at production volume (GLD-053): `jit=off` (JIT compilation added
100–150 ms to searches that run in tens of milliseconds) and `plan_cache_mode=force_custom_plan`
(a generic plan of the optional-filter searches took a text search from 0.2 s to 2.3 s). After a
bulk load (`cmd/goeland-import` does it), run `ANALYZE`: without statistics the planner picks very
poor plans. Search totals are counted up to 10 000 matches (`totalSizeCapped` beyond); the
unscoped document search counts within the 20 000 newest documents. The read filter's worst case
is a table where the caller can read very few rows (it must scan far to fill a page): measured at
~1.6 s on ~2.3M documents with 81% unreadable; an access-aware search index would remove it.

## 2. Migrations

Migrations are embedded (`internal/core/module/db/migrations`) and applied by `coremodule.Migrate`.

### Two roles (GLD-046)

In production the schema owner and the server's role are separate:

| Role | Does | Configured by |
|---|---|---|
| Schema owner (e.g. `goeland`) | Owns the tables; runs `goeland-server migrate` (a Kubernetes init container or job), which applies the pending migrations and grants the runtime role, then exits. | `DATABASE_URL` / `DB_*` of the migrate job, `GOELAND_DB_APP_ROLE` |
| Runtime role (e.g. `goeland_app`) | Runs the server: reads, inserts and updates rows, but only reads and appends to the logs `audit_event`, `access_audit_event` and `reference_change` and to the immutable `letter_template_version` (`coremodule.RuntimeAppendOnlyTables`); deletes only from `case_type_default_grant`, `outbox_event`, `notification` (the notifications purged after 90 days, GLD-102) and `notification_subscription` (the subscriptions a person ends, GLD-111) (`coremodule.RuntimeDeletableTables`); reads `schema_migrations`. | `DATABASE_URL` / `DB_*` of the server, `GOELAND_DB_MIGRATE=verify` |

Not owning the tables, the runtime role cannot alter the schema, nor drop or disable the
triggers that keep the audit, the validated timeline entries and the document versions
immutable, nor truncate a table, nor record a migration. The database administrator creates it
once, with nothing but `LOGIN`:

```sql
CREATE ROLE goeland_app LOGIN PASSWORD '<db-app-password>';
```

`goeland-server migrate` then grants it on every run (tables added by a new migration need the
grant again): `GRANT SELECT, INSERT, UPDATE` on every table but no `UPDATE` on the three logs nor on `letter_template_version`,
`DELETE` on the four tables above (`coremodule.RuntimeDeletableTables`),
`USAGE, SELECT` on the sequences. It refuses a role that does not exist or that is the owner
itself. With `GOELAND_DB_MIGRATE=verify` the server never migrates: it refuses to start while a
migration is pending (« database schema is behind this binary … run `goeland-server migrate` »),
and warns when its role owns the schema or is a superuser. `deployments/k8s/` shows the setup.

`GOELAND_DB_MIGRATE=auto` (the default) migrates at startup with the server's own role, which
must then own the schema: convenient on a workstation, not for production.

### Behaviour

- Applied under a **PostgreSQL advisory lock**, so rolling deployments and multiple
  replicas starting concurrently are safe — only one instance migrates at a time.
- Bookkeeping is in a `schema_migrations` table; already-applied versions are skipped,
  so re-running is a **no-op** (proven by `internal/integration.TestMigrationsIdempotentAndSeeded`).
- Migration `0004` seeds reference data (subject kinds, relationship types, document types);
  migration `0006` seeds the 33 organization categories used by the Actor component.

There is **no automated down-migration / rollback** path for data-bearing schema changes.
Treat schema changes as forward-only and take a backup before deploying a new version that
adds migrations.

## 3. Blob storage

Uploaded document bytes are registered as a `content_blob` (unique SHA-256, so identical content
is stored once) and written to the backend chosen by `GOELAND_BLOB_STORE`:

- `file` (default): a **local filesystem** directory, `GOELAND_DOCUMENT_PATH` (default
  `./go_documents`), referenced through `internal://…` storage refs;
- `s3` (GLD-020): a bucket of an S3-compatible store, referenced through
  `s3://<bucket>/<key>` storage refs. Tested against **Garage** (v2.3) and limited to the
  operations every S3-compatible store supports (single and multipart PutObject, ranged
  GetObject, HeadObject, DeleteObject, HeadBucket). Settings: `GOELAND_S3_ENDPOINT` (URL of the
  S3 API; https, or http to a loopback host, or anywhere with `GOELAND_S3_ALLOW_PLAIN_HTTP=true`),
  `GOELAND_S3_REGION` (the region the endpoint signs for, Garage's `s3_region`),
  `GOELAND_S3_BUCKET` (must exist: startup checks it), `GOELAND_S3_PREFIX` (optional key
  prefix, for a bucket shared by several deployments), `GOELAND_S3_ACCESS_KEY_ID` and
  `GOELAND_S3_SECRET_ACCESS_KEY` (secrets: keep them in a Secret, never in the ConfigMap; they
  are never logged). The key needs read, write and delete on the bucket, nothing more (in Garage, `--read --write`:
  its write includes delete). Content
  up to 16 MiB is sent in one request, larger content in 16 MiB parts (so one upload holds at
  most 16 MiB in memory); a failed multipart upload is aborted. The bytes stored before the move
  in `GOELAND_DOCUMENT_PATH` stay readable and disposable (the server reads an `internal://`
  reference there), so switching to `s3` needs no immediate copy; new bytes all go to the bucket.
- `GOELAND_MAX_UPLOAD_BYTES` — per-upload cap (default 100 MiB), whatever the backend. The upload
  is read as a stream, never through a temporary file, so it needs no writable `/tmp` (the image
  has none, GLD-104).

The case export archives (GLD-029) are written to the same store and removed when they expire
(`GOELAND_EXPORT_TTL_HOURS`, default 24, 1–720); the worker that builds them runs in every
replica (`GOELAND_EXPORT_POLL_SECONDS`, default 5, 1–3600), sharing the queue through the
database, so any replica may build an archive that another one serves: one more reason for a
shared volume.

An upload stores the bytes before `CreateDocument`, `AddDocumentVersion` or a letter template
attaches them, so a form abandoned after the upload leaves bytes nothing uses. Every replica runs a collector
(GLD-045) that destroys the bytes of a blob no version of a document or of a letter template references once it has waited
`GOELAND_ORPHAN_UPLOAD_TTL_HOURS` (default 24, 1–720) since its last upload, every
`GOELAND_ORPHAN_SCAN_MINUTES` (default 60, 1–1440). The `content_blob` row stays, marked
`disposed_at`: attaching it later is refused (upload the file again), and an identical upload
stores the bytes again and restarts the delay. A blob being attached is locked, so it is never
collected meanwhile; blobs whose bytes Goéland does not hold (the imported ones) are never
candidates. Set the delay longer than the longest time someone may spend between choosing a file
and saving the document.

The transactional outbox (GLD-028) needs no volume: its events live in `outbox_event`, and the
worker of every replica shares them through the database (`FOR UPDATE SKIP LOCKED` with a 5-minute
lease, so a replica that dies mid-delivery leaves its events to the others). Each worker keeps one
extra database connection, outside the pool, to `LISTEN` for new events. Watch the given-up events in
Administration › Outbox: they stay until replayed.

**The `file` backend is node-local.** For more than one replica, or on ephemeral containers,
its path **must** be a shared/persistent volume with a single writer, or the deployment must be
pinned to one replica. The `s3` backend lifts that limit: every replica reads and writes the same
bucket. Its durability and backups are those of the S3 store (Garage: its replication factor and
its own backups of the metadata and data directories).

## 4. Authentication

`GOELAND_AUTH_MODE` selects the verifier:

- `jwt` (default, production): validates short-lived JWTs from `go-cloud-k8s-auth` and
  accepts PATs introspected against `AUTH_SERVER_URL`. Requires `JWT_SECRET` and `JWT_ISSUER_ID`
  (at least 16 characters, the same values as the auth service; startup fails otherwise): a token
  is accepted only if signed in HS512 with that secret, issued by that issuer, unexpired and naming
  a user. With `JWT_AUDIENCE` set (GLD-108), its `aud` claim must also name that audience, so a
  token the auth service issued for another application is refused.
- `dev` (local only): accepts one static token. Requires `GOELAND_DEV_TOKEN` (startup
  fails without it) and the `GOELAND_DEV_USER_*` identity fields (`GOELAND_DEV_USER_ADMIN=true`
  bootstraps the dev user as administrator). **Never enable in production.**
- `demo` (synthetic demo only, GLD-085): the sign-in screen lists the demo users and anyone can
  sign in as any of them without a password (their tokens are public, `GET /config` lists them).
  The server **refuses to start** in this mode unless the database holds the `demo_dataset` row
  written by `goeland-server demo-seed`, which only writes into a brand-new database: a database
  holding real data can never be served this way. Needs no secret.

Every verified caller is recorded in `app_user` (operator id, display name, e-mail, first/last
seen) so governance and audit can show names: employee personal data, mirrored from the auth
service and never edited here; the audit log records name changes, not e-mail addresses.

**Citizens are a world apart (GLD-086).** A token carrying `goeland:portal` is a citizen's: the
verifier keeps that scope alone (never `goeland:read` / `goeland:write` / `goeland:admin`) and never
records the caller in `app_user`. It reaches only `/api/portal/*`, and only once an administrator
mapped its id to a person actor (`portal_account`); the auth service must issue that scope to
citizens only. No real citizen login provider is wired yet (AGOV is an open question).

**Administrators are decided in Goéland (GLD-047).** The token only authenticates: the
`goeland:admin` scope comes from the ADMIN application role (`app_user_role`, granted and revoked
with a reason, audited on the user, kept as history), and the auth server's `IsAdmin` flag is
ignored. The first administrators come from `GOELAND_BOOTSTRAP_ADMINS` (comma-separated user ids,
granted ADMIN on their next request as `system:bootstrap`); it is also the recovery path, since the
last administrator cannot be revoked. Role changes apply at once on the replica that made them and
within 30 s on the others (role cache).

`AUTH_SERVER_URL` must be a valid `http(s)` URL (PAT introspection + login redirect), and HTTPS
unless its host is loopback: personal access tokens would otherwise travel in clear.
`GOELAND_ALLOW_INSECURE_AUTH_URL=true` accepts plain http elsewhere (for example inside a cluster
whose service mesh encrypts the traffic). The auth service must list the SPA's public origin in
its redirect allowlist and CORS origins ([DEVELOPMENT.md](DEVELOPMENT.md#running-locally-with-sso-jwt-auth)).

Every response carries browser security headers (`internal/platform/httpserver/headers.go`, the origins chosen in `internal/app/headers.go`): a
Content-Security-Policy (`'self'` only, inline styles for Vuetify, the `AUTH_SERVER_URL` origin
added to `connect-src` in `jwt` mode, and the tiles of the map source of the object maps
(`GOELAND_MAP_SOURCE`, GLD-080, §6): the City of Lausanne's `https://tilesmn95.lausanne.ch` in
`img-src` and `connect-src` (the SPA reads its capabilities, GLD-069), or swisstopo's
`https://wmts.geo.admin.ch` in `img-src` only (the SPA builds the tile URLs itself);
`blob:` in `img-src` and `frame-src` for the document preview, GLD-087), `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`,
`Referrer-Policy`, `Cross-Origin-Opener-Policy` and `Permissions-Policy`. HSTS is left to the TLS
terminator (ingress); set it there.

## 5. Probes (Kubernetes)

| Probe      | Endpoint      | Behavior                                                        |
|------------|---------------|----------------------------------------------------------------|
| Liveness   | `GET /health` | Returns `{"status":"ok"}`; process is up (the pool statistics are metrics, §9). |
| Readiness  | `GET /readiness` | Pings the database; fails when the DB is unreachable.       |

The scratch image has no shell, so there is no container `HEALTHCHECK` — configure the
probes at the orchestration layer against the endpoints above. There is no separate
startup probe. With `GOELAND_DB_MIGRATE=auto` migrations run before the listener binds: size
the readiness `initialDelay`/`failureThreshold` to allow for migration time on first boot (with
`verify` the migrate init container takes that time, before the server starts). At startup the
server waits for the database (`GOELAND_DB_CONNECT_TIMEOUT_SECONDS`, §6) instead of exiting,
so a pod started before its database does not crash-loop.

## 6. Server tuning

| Variable                            | Default          | Notes                              |
|-------------------------------------|------------------|------------------------------------|
| `GOELAND_LISTEN_ADDRESS`            | `127.0.0.1:8080` | Use `0.0.0.0:8080` in a container. |
| `GOELAND_REQUEST_TIMEOUT_SECONDS`   | `10`             | Per-RPC timeout (1–300); the preview of a letter template has at least the time of a PDF conversion (§12). |
| `GOELAND_MCP_ENABLED`               | `false`          | Serves the Model Context Protocol endpoint `/mcp/<demo user>` (GLD-097): an agent (claude.ai connector, Claude Code) acts as a demo user through the API, writing draft timeline entries and making proposals (GLD-030) a person decides; it changes nothing by itself. Refused unless `GOELAND_AUTH_MODE=demo`, so an agent never reaches real data. Behind a proxy, keep the upstream `Host` (the endpoint refuses a public `Host` arriving on loopback) and rate-limit it. |
| `GOELAND_DEMO_RESET_AT`             | *(empty)*        | Time of day (`HH:MM`, Europe/Zurich) the deployment regenerates the demo (e.g. the `goeland-demo-reset.timer`); the demo banner and the MCP agent are told that everything written is then erased. Refused outside demo mode; empty, nothing is announced. |
| `GOELAND_PUBLIC_URL`                | *(empty)*        | Public address of the SPA (absolute http(s) URL), used for the links of the MCP answers and of the notification mails; empty, MCP links are paths, and mails cannot be sent (required with `GOELAND_SMTP_HOST`). |
| `GOELAND_SMTP_HOST`                 | *(empty)*        | SMTP relay of the notification mails (GLD-102); empty, notifications stay in the application. In demo mode only a loopback host is accepted (a local catcher such as Mailpit), so a demo never mails outside. Publish SPF and DKIM for the sender's domain, or the mails land in spam. |
| `GOELAND_SMTP_PORT`                 | `587`            | `465` speaks implicit TLS; any other port must offer STARTTLS, refused otherwise unless the host is loopback (1–65535). |
| `GOELAND_SMTP_USER` / `GOELAND_SMTP_PASSWORD` | *(empty)* | Relay credentials (PLAIN, only over TLS, or in clear to `localhost`, `127.0.0.1` or `::1`); keep the password in a secret, never in the repository. |
| `GOELAND_SMTP_FROM`                 | *(empty)*        | Sender address (`Name <address>`), required with a host. |
| `GOELAND_NOTIFY_LANG`               | `fr`             | Language of the mails: `fr`, `de` or `en`. |
| `GOELAND_NOTIFY_SENDER`             | `serve`          | Who mails the notifications (GLD-112): `serve` itself, or `worker`, then `goeland-server notify` mails them and the server refuses to start with any `GOELAND_SMTP_*` (§7). |
| `GOELAND_NOTIFY_WORKER_ADDRESS`     | `127.0.0.1:8090` | Read by `goeland-server notify -watch` only: `/health`, `/readiness` and `/metrics` for its probes (`0.0.0.0:8090` in a container). |
| `GOELAND_MAP_SOURCE`                | `lausanne`       | Base map of the object pages (GLD-080): `lausanne` (the City's plan, cadastre and orthophotos, covering the City only) or `swisstopo` (national maps, SWISSIMAGE, CadastralWebMap, the whole country; free open data shown with « © swisstopo »). The CSP follows it (§4); any other value stops the server. |
| `GOELAND_SHUTDOWN_TIMEOUT_SECONDS`  | `10`             | Graceful drain window (1–300).     |
| `GOELAND_DB_CONNECT_TIMEOUT_SECONDS` | `60`            | Startup retries an unreachable database this long (0–600; 0 = one attempt); migrations and wiring then get 60 s more. SIGTERM stops a waiting startup. |
| `LOG_LEVEL`                         | `info`           | `debug` / `info` / `warn` / `error`. |
| `GOELAND_ALLOW_INSECURE_AUTH_URL`   | `false`          | Accept a plain-http `AUTH_SERVER_URL` outside loopback (§4). |
| `GOELAND_BOOTSTRAP_ADMINS`          | —                | User ids granted the ADMIN role on their next request (§4); at most 20. |
| `GOELAND_PORTAL_MAX_FILINGS_PER_DAY` | `5`             | How many requests a citizen may file per day on the portal (1–1000, Europe/Zurich days, GLD-101); more answer RESOURCE_EXHAUSTED. |
| `GOELAND_EXPORT_TTL_HOURS`          | `24`             | How long a case export archive stays downloadable (1–720, §3). |
| `GOELAND_EXPORT_POLL_SECONDS`       | `5`              | How often the export worker looks for queued exports and expired archives (1–3600). |
| `GOELAND_ORPHAN_UPLOAD_TTL_HOURS`   | `24`             | How long uploaded bytes may wait to be attached to a document or a letter template before they are destroyed (1–720, §3, GLD-045). |
| `GOELAND_ORPHAN_SCAN_MINUTES`       | `60`             | How often the orphan upload collector runs (1–1440). |
| `GOELAND_BLOB_STORE`                | `file`           | Backend of new content bytes: `file` or `s3` (§3, GLD-020). |
| `GOELAND_S3_ENDPOINT`               | —                | URL of the S3 API, required with `s3` (§3). |
| `GOELAND_S3_REGION`                 | —                | Signing region, required with `s3` (Garage: its `s3_region`). |
| `GOELAND_S3_BUCKET`                 | —                | Existing bucket, required with `s3`. |
| `GOELAND_S3_PREFIX`                 | —                | Optional key prefix inside the bucket. |
| `GOELAND_S3_ACCESS_KEY_ID`          | —                | Access key, required with `s3`; a secret. |
| `GOELAND_S3_SECRET_ACCESS_KEY`      | —                | Secret key, required with `s3`; a secret. |
| `GOELAND_S3_ALLOW_PLAIN_HTTP`       | `false`          | Accept a plain-http `GOELAND_S3_ENDPOINT` outside loopback (§3). |
| `GOELAND_OUTBOX_RETENTION_DAYS`     | `7`              | How long delivered outbox events are kept before the purge (1–365, GLD-028). |
| `GOELAND_OUTBOX_POLL_SECONDS`       | `5`              | How often the outbox worker looks for due events when no `pg_notify` wakes it (1–3600). |
| `GOELAND_OUTBOX_LOG`                | `false`          | Log every delivered outbox event (references only), to watch the outbox work. |
| `GOELAND_DB_MIGRATE`                | `auto`           | `auto` migrates at startup (the server's role owns the schema); `verify` only checks that no migration is pending: run `goeland-server migrate` as the schema owner first (§2, GLD-046). |
| `GOELAND_DB_APP_ROLE`               | —                | Read by `goeland-server migrate` only: the runtime role granted after the migrations (§2). |
| `GOELAND_METRICS_ADDRESS`           | — (off)          | `host:port` of the Prometheus metrics listener (`GET /metrics`, GLD-010); never the public port. |
| `GOELAND_DISPOSAL_ENABLED`          | `false`          | Only the exact value `true` lets an approved elimination bordereau erase cases and destroy files (§11, GLD-077); otherwise eliminations are only simulated. Any other value stops the server. |
| `GOELAND_GOTENBERG_URL`             | — (no PDF)       | URL of the Gotenberg server converting letters to PDF (§12, GLD-119). |
| `GOELAND_GOTENBERG_ALLOW_PLAIN_HTTP` | `false`         | Accept a plain-http `GOELAND_GOTENBERG_URL` outside loopback (§12). |

## 7. Secrets

Never bake these into images or ConfigMaps — deliver them via a Kubernetes `Secret` (or
your secret manager):

- `DATABASE_URL` or `DB_PASSWORD`
- `JWT_SECRET`
- `GOELAND_DEV_TOKEN` (dev mode only)

- `GOELAND_SMTP_PASSWORD` (and the relay's other settings, see below)

Non-secret settings can go in a ConfigMap. `scripts/create_k8s_configmap_from_env.sh`
renders only non-secret keys and never prints secret values; Secret creation is handled
separately.

**The mail sender apart (GLD-112).** By default every server replica mails the notifications, so
each holds the SMTP credentials and may reach the relay. With `GOELAND_NOTIFY_SENDER=worker` the
servers only write the mails to send (and refuse to start if a `GOELAND_SMTP_*` reaches them),
and **`goeland-server notify`** sends them, the same binary run as a process of its own (its own
pod, systemd unit or cron entry) that alone receives the relay's settings (GLD-114; before
v0.36.0 a binary of its own, `goeland-notify`): only it holds the relay's secret, and a NetworkPolicy or
systemd's `IPAddressAllow=` can keep every other process from the relay. It reads the database
settings (with `GOELAND_DB_CONNECT_TIMEOUT_SECONDS`), `GOELAND_AUTH_MODE` (transport and relay rules),
`LOG_LEVEL`, `GOELAND_SMTP_*`, `GOELAND_PUBLIC_URL` and `GOELAND_NOTIFY_LANG`, runs as the runtime
role and only checks the schema (run `goeland-server migrate` first). Two ways to run it:

- **One pass and exit** (`goeland-server notify`): send the due mails, purge the old notifications;
  for cron or a systemd timer, at the interval the deployment chooses. Every state of a mail
  lives in the table, so passes may overlap. Exit status 1 on a configuration or database error,
  2 when the relay refused every mail of the pass.
- **`goeland-server notify -watch`**: a pass every 15 s until SIGTERM, with `/health`, `/readiness` and
  `/metrics` on `GOELAND_NOTIFY_WORKER_ADDRESS`; for a Kubernetes Deployment (several replicas
  lease distinct rows).

Without a daemon, watch the queue in the server's metrics (§9):
`notification_mail_oldest_due_age_seconds` grows when no pass runs. Examples:
[`deployments/k8s/30-goeland-notify.yaml`](../deployments/k8s/30-goeland-notify.yaml)
(Deployment, `goeland-smtp` Secret, egress policy) and the systemd timer
[`goeland-notify.timer`](../deployments/systemd/goeland-notify.timer) with its
[service](../deployments/systemd/goeland-notify.service) (README « Mail sender apart », cron too).

## 8. Supply chain

- **Pinned build inputs (GLD-059):** the Dockerfile base images (`oven/bun`, `golang`) and the
  `postgis/postgis` image of CI and the smoke manifests are pinned by digest, third-party actions
  by commit SHA; `make build-inputs-check` (part of `make check`) refuses a bare tag and a Go
  builder older than `go.mod`. Dependabot (`.github/dependabot.yml`) proposes weekly grouped
  updates of the base images, actions, Go modules and SPA packages; a new Go minor stays a
  deliberate change. The `postgis/postgis` digest is moved by hand: resolve it with
  `docker buildx imagetools inspect postgis/postgis:<tag>` and update `ci.yml` and
  `deployments/k8s/10-postgis.yaml` together.
- **SBOM and licenses:** each GitHub release carries `goeland-server-sbom.cdx.json` (CycloneDX,
  with licenses) and `goeland-server-licenses.txt`, made by `scripts/sbom.sh` (`make sbom`
  locally) from `go.mod` and the SPA's runtime packages; the published image carries BuildKit
  SBOM and provenance attestations
  (`docker buildx imagetools inspect <image> --format '{{ json .SBOM }}'`).
- **Vulnerabilities:** `make vuln-check` (govulncheck, reachable code) gates every release and
  docker-publish scans the image with Trivy before pushing it (fixable HIGH/CRITICAL fail).

## 9. Metrics (Prometheus)

`GOELAND_METRICS_ADDRESS` (e.g. `0.0.0.0:9464`) opens a second listener serving `GET /metrics`;
empty, the metrics are off. It must use another port than the public listener: scrape it from
inside the cluster (the smoke manifests name the container port `metrics` and keep it out of the
Service). Series, all prefixed `goeland_`:

- `http_requests_total` and `http_request_duration_seconds` by `handler` (the RPC, e.g.
  `goeland.v1.CaseService/GetCase`, whether reached over REST or Connect; otherwise the route
  pattern such as `GET /health` or `/` for the SPA; `unmatched` for anything else), `method` and
  `code`: the labels never carry a URL, an id or a user;
- `db_pool_*`: connections in use, idle, open and maximum, acquire counts and time;
- `outbox_events{state}`, `outbox_oldest_pending_age_seconds`, `outbox_consumer_failed_events`,
  `case_export_jobs{status}`, `notification_mails{state}` (mails pending or given up) and
  `notification_mail_oldest_due_age_seconds` (how long the oldest mail due has waited: alert when
  it keeps growing, no sender runs, GLD-112): read from the database at scrape time (2 s bound),
  the same on every replica; `backlog_scrape_error{backlog}` turns 1 when such a read fails;
- `build_info{version,revision}`, plus the Go runtime and process collectors.

## 10. Traces (OpenTelemetry)

Traces are off unless `OTEL_EXPORTER_OTLP_ENDPOINT` (or `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`)
names an OTLP/HTTP collector; `OTEL_SDK_DISABLED=true` turns them off again. The other standard
variables apply as the SDK reads them: `OTEL_SERVICE_NAME` (default `go-cloud-k8s-poc-2026`),
`OTEL_RESOURCE_ATTRIBUTES`, `OTEL_TRACES_SAMPLER` / `_ARG`, `OTEL_EXPORTER_OTLP_HEADERS`.

- Each request is a server span named like the metrics handler (`GET
  goeland.v1.CaseService/GetCase`, `GET /health`), continuing an incoming W3C `traceparent`; it
  carries the method, the route and the status code, never the URL (paths carry ids, queries
  carry search text).
- Each SQL query of a traced request is a child span `db.query` with the statement text, never
  its arguments. Background workers (outbox, exports) are not traced.
- Logs written with a request's context carry its `trace_id` and `span_id`.
- Spans still buffered are flushed at shutdown (5 s at most).

## 11. Retention and final disposition

Closed cases get the retention policy of their type; records managers (role `RECORDS_MANAGER`)
place legal holds, follow the deadlines and prepare disposition bordereaux that the owning units
approve; an executed transfer builds a complete package and freezes the case. Before any use on
real cases, replace the three **example** policies with the archives' schedule, give each case type
its policy, apply it to the already closed cases, and grant the role. Transfer packages hold the
whole case (confidential content included), are downloadable by records managers only, logged at
every download, and kept 90 days in the blob store. Executing an approved elimination is
irreversible: it erases the content of the cases and deletes from the blob store the files only
they held. It is therefore **disabled by default**: until `GOELAND_DISPOSAL_ENABLED=true` is set
(§6), an elimination is only simulated (what it would erase, nothing written). Enable it only after
the archives have validated the schedule and the simulations. Full reference:
[RETENTION.md](RETENTION.md) §5c.

## 12. PDF of the letters (optional)

`GET /api/documents/{id}/pdf` converts a Word document (DOCX) on request through a
[Gotenberg](https://gotenberg.dev) server (its LibreOffice route), set by `GOELAND_GOTENBERG_URL`
(GLD-119). Without it the letters are produced as DOCX only and the route answers 501. The PDF is
never stored; the read is logged as a download of the document.

- **The letters it receives hold personal data.** Run it next to Goéland, for Goéland only, never a
  public or shared instance; https is required outside loopback unless
  `GOELAND_GOTENBERG_ALLOW_PLAIN_HTTP=true` (a private container network).
- **Give it no outbound network** (a network policy, an internal container network): LibreOffice
  opens files employees made. Goéland refuses a document whose relationships load outside content (a linked image
  or object, a sub-document), but does not read the field codes of Word (`INCLUDEPICTURE`,
  `INCLUDETEXT`): this isolation is the real protection.
- Pin its image by digest and give it the fonts of the letters, otherwise the layout changes.
- At most two conversions run at once per replica, one minute each at most.

## Known limitations

These are the gaps that make this a POC rather than a production service:

- **Eliminations do not reach the backups** (GLD-077): align the backup retention of the
  database and the blob store with the elimination schedule. The retention policies shipped are
  examples.

- **The access log is visible to colleagues** (GLD-089): anyone who may read a subject sees who
  consulted it or was refused. The legacy Goéland worked this way, but logging employees' activity
  and showing it to others falls under data protection and the rules on monitoring employees'
  behaviour (OLT 3 art. 26): have its purpose (data security, not appraisal) validated with the
  data protection officer and human resources before production.
- **The access log has no retention policy.** Access is enforced on every mutation and
  read (GLD-048), searches and lists return only readable subjects, and document bytes are
  downloaded through `GET /api/documents/{id}/content` with READ on the document (GLD-049).
  Reading or downloading any subject, being refused it, and a refused change are recorded in the
  append-only `access_audit_event` (GLD-033, GLD-089; the legacy logged about 3,000 case reads a
  day), but the table grows without limit: its legal retention period (and partitioning to purge
  it) must be decided with the data protection officer and the archivist before production. List
  results are not logged.
  Every employee still holds `goeland:read` and `goeland:write` as scopes.
- **The immutability guards stop at the schema owner** (§2): the runtime role cannot touch them,
  but the schema owner (and any superuser) still can; keep its credentials to the migrate job.
- **Integrity is verified on demand only.** `VerifyDocumentContent` rereads the stored bytes of a
  version and audits the result (GLD-021), but nothing rereads the whole store periodically yet,
  and the imported documents, whose bytes stay in the legacy store, cannot be verified.
- **The default blob storage is node-local** (§3): the `file` backend is not safe for
  multi-replica or ephemeral deployments without a shared/persistent volume; use the `s3`
  backend there (GLD-020). The local files written before a move to `s3` are not copied to the
  bucket: keep `GOELAND_DOCUMENT_PATH` mounted until they are no longer needed.
- **No production chart.** `deployments/k8s/` holds smoke-test manifests only (disposable
  PostGIS, `dev` auth, one replica), exercised by `scripts/k8s_smoke_test.sh`.
- **No rate limiting in the server.** Uploads are bounded in size (`GOELAND_MAX_UPLOAD_BYTES`),
  but request rates are not limited: an in-process limiter would be per pod, so this belongs to
  the ingress or API gateway in front of the replicas.

See [requirements/IMPLEMENTATION_STATUS.md](../requirements/IMPLEMENTATION_STATUS.md) for
the full implemented-vs-pending tracker.

## Verifying a deployment

`scripts/k8s_smoke_test.sh` deploys the published image with a disposable PostGIS on a local
cluster (Rancher Desktop / k3s) and checks the rollout, both probes, the version, the SPA and a
few authenticated API calls (see [deployments/k8s/README.md](../deployments/k8s/README.md)).

Run the database integration tests against a disposable PostGIS database to prove the
schema and the full document and actor lifecycles work end-to-end:

```bash
GOELAND_TEST_DATABASE_URL='postgres://postgres@127.0.0.1:5432/goeland_test?sslmode=disable' \
    go test ./internal/integration/...
```

They are skipped when `GOELAND_TEST_DATABASE_URL` is unset, so the default `go test ./...`
run needs no database.

Run the S3 blob store tests against a disposable Garage (needs docker or podman; never your own
Garage or a shared store):

```bash
scripts/garage_test_server.sh start /tmp/garage-test.env   # generated key, file mode 600
set -a; . /tmp/garage-test.env; set +a
go test ./internal/blobstore/... ./internal/app -run 'TestConformance|TestMultipart|TestFailedPut|TestScenarioV2|TestAPISurface'
scripts/garage_test_server.sh stop
```

With `GOELAND_TEST_S3_*` set, the end-to-end scenario and the API surface test also run their
servers on the `s3` backend (a fresh prefix of the test bucket). CI starts that Garage and sets
`GOELAND_REQUIRE_S3_TESTS=true`.
