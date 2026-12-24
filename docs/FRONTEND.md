# Frontend (embedded SPA)

Level 2 of the [documentation index](README.md). How the Vue 3 + Vuetify 4 interface is built, embedded and wired to the API, including the metadata-first upload. What it offers to its users is [FEATURES.md](FEATURES.md).

`cmd/goeland-server/goeland-front` is a **Vue 3 + Vuetify 4** SPA (Vite, bun,
Pinia, vue-router, vue-i18n; fr-CH default, de-CH, en: every key in every locale, checked by
`utils/__tests__/locales.test.ts`). `make front-build` produces
`dist/`, which the server embeds with `//go:embed all:goeland-front/dist` (`all:` keeps the
chunks whose names start with `_`, such as Vite's `_plugin-vue_export-helper`) and serves
at `/` with an SPA fallback to `index.html` (client-side routing). `dist/` is a
**gitignored build artifact** — never hand-edit it; edit `src/` and rebuild.

- **API layer:** plain REST `fetch` against the Vanguard `/api/...` bindings — **no**
  connect-es at runtime. Types are hand-maintained in `src/api/types.ts`; `src/api/typesContract.ts`
  checks them at compile time against the proto3-JSON types `buf generate` writes into
  `src/api/gen/` (GLD-072, never hand-edited, type-only): a field renamed or retyped or an enum
  value added in a proto fails `bun run type-check` until the SPA follows. A new exported type
  gets a contract line (or an `UNCHECKED_TYPES` reason). Mind the proto3-JSON quirks: `int64`
  fields serialize as **strings** (e.g. `fileSizeBytes:"38"`), enums as string names,
  timestamps as RFC3339, `Struct` as `JsonObject`.
- **Notifications (GLD-102):** a bell in the app bar, for an employee and for a citizen
  (`NotificationBell.vue`, each on its own API through `notificationApi(citizen)`): the unread
  count refreshed every minute, the latest ten notices, opening one marks it read and goes to its
  case **by reference** (`/cases/ref/<ns>/<ref>`, or `/portail/demandes/ref/<ns>/<ref>` resolved
  among the citizen's requests), like the e-mail's link, so a link survives the demo's nightly
  reset. When the server mails the notifications (`notificationEmail` of
  `GET /config`), its menu also opens the mail preferences per category. Administrators see the failed e-mails
  (Administration › Failed e-mails); a unit page shows its dispatchers beside its members.
- **Letter templates (GLD-120):** `/letter-templates`, for a holder of `goeland:templates`
  or an administrator (`isTemplateManager`). The editor draws the outline sent by the server (text and positions, never
  HTML) and sends back placements `(part, paragraph, from, to)` counted in **code points**, not
  JavaScript indices. The rules live in `utils/letterOutline.ts` and mirror
  `internal/lettertemplate/document.go` and `internal/platform/ooxml`, which check again (the limit of 300
  fields is the server's alone); the mouse, the drag and the keyboard all
  end in `useLetterEditor`. `utils/letterChecks.ts` reports the values left as fixed text, those of
  a floating text box apart since it holds no field; a name
  standing alone is not detected, so saving always asks to confirm the letter was read again.
- **Subscriptions (GLD-111):** an employee follows a case from its page (« Suivre »,
  `CaseFollowButton.vue`) or a case type, ticking its events in `SubscriptionDialog.vue` (the
  defaults of `utils/subscriptions.ts` mirror the server's). « Mes abonnements » (`/subscriptions`,
  from the bell's menu, the link of every digest mail) sets the digest's frequency (1 h to a week)
  and hour and lists the types and cases followed. Only oneself: no screen subscribes someone else.
- **Auth (dynamic):** the SPA calls `GET /config` → `{authMode, authBaseUrl, disposalEnabled, pdfConversion,
  mapSource, notificationEmail, demo?}` and branches — `dev` uses a manual static token; `jwt` silently mints from
  `${authBaseUrl}/auth/token` (SSO cookie) and re-mints at ~80% of token lifetime; `demo` lists the
  public demo users to sign in as (GLD-085).
  The token is held **in memory only** and mirrored into the fetch client.
- **Upload is metadata-first (out-of-proto).** The `DocumentService` proto contract
  deliberately has **no upload RPC**. Binary bytes go through two plain-HTTP endpoints,
  mounted by the document module (`internal/document/module/http.go`, `MountHTTP`), that
  **bypass the Connect interceptor** and carry their own bearer + scope check
  (`httpserver.BearerAuth`): `POST /api/documents/upload` (multipart, field `file`,
  `goeland:write`) calls `document.Service.IngestContent`, which stores the bytes via
  the configured `blobstore.Store` (`internal/blobstore/filestore` by default, `internal/blobstore/s3store`
  with `GOELAND_BLOB_STORE=s3`), computes SHA-256/size
  server-side and registers a globally
  deduplicated `content_blob` (identical content → existing blob, new bytes removed); it
  returns a `contentBlobId` that the SPA passes to `CreateDocument` / `AddDocumentVersion`
  (so validation/governance/audit still flow through the proto path). Never accept a
  client-supplied digest as content identity: automatic document reuse keys on the
  server-registered blob. Bytes never attached are destroyed after
  `GOELAND_ORPHAN_UPLOAD_TTL_HOURS` (default 24) by `document.OrphanCollector` (GLD-045, run by
  `serve`); a new version locks its blob `FOR SHARE` (`lockBlobForVersion`) so the collector skips
  it, and a destroyed blob is refused: keep that lock in any new code attaching a blob. It also
  refuses (as not found) a blob its operator neither uploaded (`content_upload`, one row per
  uploader, written with the blob, migration `0047`) nor may read in a live document (GLD-104):
  a blob id alone never gives content. The upload body is read as a stream
  (`uploadPart`, never `r.FormFile`): the image has no temporary directory.
  `VerifyDocumentContent` (GLD-021, `internal/document/verification.go`) rereads a version's bytes
  through the `blobstore.Store`, sets or clears `content_blob.verified_at` and audits the outcome on
  the document; a new store implementation must stream `Get` so this never loads a file in memory.
  `GOELAND_BLOB_STORE` picks the backend (`file` default, `s3`: `internal/blobstore/s3store`, GLD-020,
  built in `internal/app/blobstore.go`); the `s3` backend sits in a `blobstore.Chain` in front
  of the filestore, so `internal://` bytes stored before the move stay readable. A store owns its
  reference scheme and answers `ErrInvalidRef` for any other: the chain routes on it.
  `GET /api/documents/{id}/content[?versionId=]` (`goeland:read` + READ on the document) streams a version's bytes back (GLD-049).
- **Document model (spec v2):** `document` (logical object) → `document_version`
  (append-only; `document.current_version_id` is explicit; final/record versions are
  immutable and versions are never deleted — DB trigger) → `content_blob` (unique SHA-256).
- Config: `GOELAND_DOCUMENT_PATH` (blob dir, default `./go_documents`, gitignored)
  and `GOELAND_MAX_UPLOAD_BYTES` (default 100 MiB).

When you add or change an RPC the SPA uses, update `src/api/types.ts` and the
relevant `src/api/*` client + component, then `bun run type-check && bun run lint && bun run test`
(Vitest unit tests live in a `__tests__` folder beside the code, most of them in `src/utils/__tests__/`).

Dev workflow: run the Vite dev server with `cd cmd/goeland-server/goeland-front &&
bun run dev` (HMR) while the Go server runs separately, or `make run` to rebuild the
embedded bundle and serve it from the binary.
