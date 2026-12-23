# Development

Level 2 of the [documentation index](README.md). Setting up, running and testing the server on a workstation, the migrations, the make targets, CI and the helper scripts. Deployment is [PRODUCTION_READINESS.md](PRODUCTION_READINESS.md); the demo is [DEMO.md](DEMO.md).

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
Once the server is up, open <http://127.0.0.1:8080/> for the web UI (`GOELAND_LISTEN_ADDRESS`, `127.0.0.1:8080` by default).

The server **migrates on startup** by default (embedded migrations, guarded by a PG advisory
lock), so `make db-up` is optional. Both paths share the same `schema_migrations`
version keys (`0001`…), so they are interchangeable. In production the schema owner runs
`goeland-server migrate` and the server, with `GOELAND_DB_MIGRATE=verify`, runs as a role limited
to rows (GLD-046, [docs/PRODUCTION_READINESS.md](PRODUCTION_READINESS.md) §2).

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
`GOELAND_DISPOSAL_ENABLED=true` is set (see [docs/RETENTION.md](RETENTION.md) §5c).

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
troubleshooting: [deployments/k8s/README.md](../deployments/k8s/README.md).

## Migrations

Numbered, commented dbmate files in `internal/core/module/db/migrations/`:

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
0049_elimination_reasons.sql    an elimination gives a withdrawn timeline entry the fixed text as its required reason (GLD-110)
0050_notification.sql           notification + notification_preference, dispatcher relationship USER_DISPATCHES_ORG_UNIT (GLD-102)
0051_notification_subscription.sql notification_subscription + notification_digest, SUBSCRIPTION category, digest rows (GLD-111)
0052_letter_template.sql       letter_template + immutable letter_template_version, role TEMPLATE_MANAGER (GLD-119)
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
make docs-check   GoDoc coverage + atlas inventory + relative links and index + executable doc claims
make check        front-check + fmt-check + lint + cognitive-check + build-inputs-check + test + docs-check (run before handoff)
make sbom         CycloneDX SBOM + license inventory in bin/sbom (needs trivy)
make vuln-check   govulncheck: fail on vulnerabilities the code can reach
make release-check  check + vuln-check + generated-check + api-breaking-check + version/changelog/roadmap traceability + binary --version (what CI runs)
make release      CONFIRM_RELEASE=vX.Y.Z: guarded annotated tag + atomic push of main and tag
make db-up        apply migrations (dbmate)
```

## Testing & CI

`make test` runs the unit tests. The database **integration tests** in `internal/integration`
(migrations idempotency + full document and actor lifecycles) are gated on `GOELAND_TEST_DATABASE_URL`
and skip when it is unset, so the default run needs no database. To run them against a
disposable PostGIS database:

```bash
GOELAND_TEST_DATABASE_URL='postgres://postgres@127.0.0.1:5432/goeland_test?sslmode=disable' \
    go test ./internal/integration/...
```

The same variable enables the end-to-end tests of `internal/app` (the spec v2 §50
scenario, the API surface test, the authorization matrix, the demo seed with its MCP checks and
the notification sender tests, over HTTP against the real handler). The SPA's pure modules
have Vitest unit tests (`bun run test` in `cmd/goeland-server/goeland-front`, part of
`make front-check`); the contact rules are checked against the same cases as the server
(`internal/actor/testdata/contact_values.json`).

CI lives in [`.github/workflows`](../.github/workflows): `ci` (runs `make release-check` on
every push/PR to `main`, the same gate as locally, with a PostGIS service so the database
integration and end-to-end tests run too), `cve-trivy-scan` (image CVE scan on
push/PR to `main` **and a weekly schedule**), `docker-publish` (`make release-check`, Trivy-gated image build,
published once CI passed on the commit, on version tags), and `release` (cross-compiled binaries, SBOM and license inventory on version tags).
Build inputs are pinned (images by digest, third-party actions by SHA) and Dependabot proposes
the updates. Both Trivy
jobs upload SARIF to the Security tab **and fail on fixable HIGH/CRITICAL findings** — in
`docker-publish` this gates the publish step, so a vulnerable image is never pushed. Documented
non-applicable advisories are suppressed in [`.trivyignore`](../.trivyignore). The Go version is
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
| `getAppInfo.sh`                  | Export `APP_NAME`/`APP_VERSION`/… from `internal/version/version.go` (sourced by other scripts)            |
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
| `check_roadmap.sh <version>`     | Roadmap banner, next action, unique IDs, open tasks in the roadmap and closed ones in the archive (`make roadmap-check`) |
| `check_roadmap_test.sh`          | Accepted/rejected cases for the roadmap checker (`make scripts-check`)                                 |
| `changelog_section.sh <version>` | Print one CHANGELOG section (GitHub release notes)                                                     |
| `create_k8s_configmap_from_env.sh` | Render a k8s ConfigMap from `.env` (dry-run)                                                          |
| `k8s_smoke_test.sh [--delete]`   | Deploy the published image + disposable PostGIS on a local cluster (`deployments/k8s`) and check it runs |
| `import_rebuild.sh <goeland_import…> [--dry-run]` | Recreate a local import database and load it from the legacy replica (`docs/IMPORT_MAPPING.md`) |
| `demo_seed.sh [-r \| -s] [-e <env-file>] [<database>] [fr\|en\|de]` | Create the database if missing (owner from `.env`, extensions as superuser) and generate the synthetic demo into it, with `-r` after dropping the previous demo (marker required), or with `-s` serve the existing demo; `-e` adds demo settings (`.env_demo.sample`, `docs/DEMO_SCRIPT.md` §7) |
| `garage_test_server.sh start <env-file> \| stop` | Disposable single-node Garage (docker or podman) for the S3 blob store tests; writes the generated test settings to the file |
| `check_build_inputs.sh`          | Images pinned by digest, third-party actions by SHA, Go builder >= `go.mod` (`make build-inputs-check`) |
| `sbom.sh [dir]`                  | CycloneDX SBOM + license inventory with Trivy (`make sbom`; attached to each GitHub release)          |
| `check_documentation_claims.sh`  | Executable doc claims: stable defaults/security facts must agree across sources (`make docs-assert`) |
