# Features

Level 2 of the [documentation index](README.md). What the web interface offers, domain by domain;
how it is built is [FRONTEND.md](FRONTEND.md), the rules behind each domain [DOMAINS.md](DOMAINS.md).

## Web UI

Open <http://127.0.0.1:8080/> (the default listen address) for the embedded **Vue 3 + Vuetify 4** SPA
(`cmd/goeland-server/goeland-front`). It exposes a vertical slice of every domain:

- **Cases** — search/list, open (reference allocated in the type namespace), detail, edit,
  status transitions with reasons, link/end/unlink subjects, soft-delete; in the detail, the
  **timeline** (entries, validation, lock, withdrawal, corrections, cited documents), the
  **tasks** (assignment to a user or a unit, lifecycle) and the **circulations** (recipients by
  step, answers).
- **Documents** — search/list, create (with file upload), detail, edit metadata, finalize,
  verify integrity, link/unlink subjects, soft-delete.
- **Actors** — search/list, create (person/organization with typed contacts), detail, edit,
  activate/deactivate, soft-delete, addresses and relationships in both directions.
- **Things** — search/list, create (parcel, building or generic, with an LV95 GeoJSON geometry
  and SVG preview), detail with computed area and a map.geo.admin.ch link, edit,
  link/end/unlink, soft-delete.
- **My tasks** (including those of the caller's units), the **org unit tree**, the **security
  groups** (members, archiving) and, for administrators, the administration page: reference data
  and the users' application roles.
- **Access** — every detail page shows the caller's level and where it comes from, and lists the
  grants; a FULL_CONTROL holder gives (to a user, a group or a unit), changes and revokes them.
  Actions the caller's level does not allow are hidden (the server refuses them anyway).
- **Case export** — a MANAGE holder asks for a ZIP of the case (manifest and every document
  version's bytes, only what the requester may read); it is built in the background and
  downloadable by its requester until it expires (GLD-029).
- **Letters** (GLD-119, GLD-120) — « Produce a letter » on a case whose type has a template: the
  letter is deposited as an editable Word draft filled with the case's data, the dialog names what is
  missing or to check, and it downloads as PDF when a converter is configured. A template manager
  turns an existing Word letter into a template on screen: fields placed with the mouse or the
  keyboard, preview with invented values, values left fixed reported, versions, edits in Word kept.
- **Retention** — a case type names a retention policy (duration after closing, final
  disposition: transfer to the archives, destruction or review); closing a case computes its
  retention, reopening ends it. The records manager (Archiviste role) places or releases legal
  holds and follows the deadlines (Conservation page), then gathers due cases in a bordereau: each
  case is approved by a manager of its owning unit, and executing a transfer bordereau builds the
  complete package, freezes the case and keeps a SHA-256 proof (GLD-076); executing an elimination
  keeps a notice of the case and erases the rest, destroying the files only it held (GLD-077). What it does, who decides and what is kept: [`docs/RETENTION.md`](RETENTION.md).
- **Mon tableau de bord** (`/home`, GLD-088) — the caller's tasks, the assistant's proposals
  awaiting its decision, and the cases, documents, things and actors it recently changed or
  consulted.
- **Global search** (GLD-064) — one field searching every kind by label and business reference,
  with one result tab per kind; the lists keep their filters in the URL (GLD-074).
- **Consultations** (GLD-089) — every detail page lists who read the subject (the access log), open
  to every reader as in the legacy Goéland.
- **Concurrent edits** (GLD-106) — an edit based on a version someone else replaced is refused; the
  interface merges the other person's changes when they touch other fields, otherwise names the
  conflicting fields and offers to reload.
- **Things on a map** (GLD-069, GLD-080) — the City of Lausanne's or swisstopo's tiles, chosen by
  the deployment; **document preview** in the page (GLD-087).
- **Citizen portal** (`/portail`, GLD-086, GLD-101) — a citizen follows its requests, sees only what
  an employee shared with it, answers with attachments, files a new request of a type open to the
  portal and withdraws it while it is untriaged.
- **AI assistant** (GLD-030, GLD-097, demo only) — an agent connected over MCP writes draft timeline
  entries and proposes tasks, links and circulation answers; a person validates, accepts or rejects
  them on the case page or in the dashboard ([DEMO.md](DEMO.md)).
- **User administration** (GLD-093) — administrators pre-register an employee and manage its units,
  groups and roles.

All add read-only governance and audit panels. Trilingual (fr-CH default, de-CH, en).

- The SPA reads `GET /config` → `{authMode, authBaseUrl, disposalEnabled, pdfConversion, mapSource, notificationEmail, demo?}`
  and drives `dev` (manual static token), `jwt` (silent-mint from the `go-cloud-k8s-auth` SSO
  session) or `demo` (one of the public demo users, picked from a list, GLD-085) auth.
- It talks to the server over the **REST/JSON** `/api/...` bindings (plain `fetch`,
  no generated client).
- **File upload is metadata-first.** Binary bytes never travel through the proto
  contract (the preview of a letter template aside, bytes the server just made): for the documents, two out-of-proto HTTP endpoints carry their own bearer **and scope** check.
  `POST /api/documents/upload` (multipart, field `file`, `goeland:write`) stores the bytes,
  computes SHA-256/size/mime server-side and registers a **deduplicated** `content_blob`
  (identical content returns the existing blob, `reused: true`, and the new bytes are
  discarded); the UI passes the returned `contentBlobId` to `CreateDocument` or
  `AddDocumentVersion`. `GET /api/documents/{id}/content[?versionId=]` (`goeland:read` + READ on the document) streams a version's bytes back (GLD-049). Blobs live under `GOELAND_DOCUMENT_PATH` (default
  `./go_documents`, gitignored), or in an S3-compatible bucket with `GOELAND_BLOB_STORE=s3`
  (GLD-020, tested on Garage; settings in [`docs/PRODUCTION_READINESS.md`](PRODUCTION_READINESS.md) §3);
  a single upload is capped by `GOELAND_MAX_UPLOAD_BYTES` (default 100 MiB).

