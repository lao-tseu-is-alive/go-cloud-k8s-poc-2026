# Security model

Level 2 of the [documentation index](README.md). How a caller is authenticated, what it may read and change, and what is logged. The deployment side (secrets, TLS, the two database roles) is [PRODUCTION_READINESS.md](PRODUCTION_READINESS.md); the operator and the domain ACTOR are two identities never to conflate ([`AGENTS.md`](../AGENTS.md)).

## Authentication

Reuses `internal/authadapter`. `GOELAND_AUTH_MODE`:

- `jwt` (default): non-`pat_` bearer tokens verified locally by `authadapter.JWTVerifier` (HS512,
  expiry required, issuer checked; needs `JWT_SECRET` and `JWT_ISSUER_ID`, at least 16 characters,
  the same values as the auth service; `JWT_AUDIENCE`, when set, must be in the token's `aud`,
  GLD-108; GLD-078 removed the Echo-based checker of
  `go-cloud-k8s-common-libs`); `pat_` tokens introspected against
  `<AUTH_SERVER_URL>/goapi/v1/auth/introspect` (cached ~60s).
- `dev`: accepts `GOELAND_DEV_TOKEN` (required in dev mode) for one user
  (`GOELAND_DEV_USER_ID` / `_EMAIL` / `_NAME`; `GOELAND_DEV_USER_ADMIN=true` bootstraps it as
  administrator).
- `demo` (GLD-085): the public tokens of the demo users (`demodata.PublicSession`), listed by
  `GET /config` for the SPA's user picker; `newApplication` refuses to start unless the database
  holds the `demo_dataset` row `demo-seed` writes (`demodata.RequireDataset`). Never weaken that guard:
  it is what keeps real data out of a password-less mode.

## Authorization, access log and read filtering

**Authorization (GLD-048, model GLD-017):** the effective level of a user on a subject is the
most specific grant — personal, then its groups (highest), then the nearest of its units or their
ancestors, then a kind-wide application role (ADMIN covers every kind), then the baseline READ;
a confidential subject (`confidentiality_level` >= 2) gets neither roles nor the baseline
(`rights.EffectiveAccessTx`, one SQL query). Where it is checked:

- RPCs addressing a subject: `rights.Authorizer.Caller(ctx, scope, id, level)` in the Connect
  adapter (READ for reads, MANAGE for edits and lifecycle, FULL_CONTROL for deletion and grants);
- case-owned entities: `rights.EnsureAccessTx` on the case inside their transaction (timeline:
  CONTRIBUTE, lock/withdraw MANAGE; tasks: MANAGE, start/complete by the assignee or CONTRIBUTE,
  content also by its creator with CONTRIBUTE (GLD-099);
  circulations: MANAGE, an answer by the recipient or MANAGE) — `rights.EnsureAssigneeOrAccessTx`;
- relationships: `core.LinkSubjectsTx` requires MANAGE on the source (CONTRIBUTE to attach a
  document to a case) and READ on the target, `EndRelationshipTx` and unlink MANAGE on the source; a membership needs MANAGE on
  the group or unit, never one's own subject, and its RPCs (`LinkSubjects`, `EndRelationship`,
  `UnlinkSubjects`) also require `goeland:admin` (GLD-090: org units and groups are administered
  by administrators only, `core.requireMembershipAdmin`); the same holds for a unit's dispatcher
  (`USER_DISPATCHES_ORG_UNIT`, GLD-102), which gives no access, only the unit's task notifications;
- notifications (GLD-102): a person is notified only of a case it may READ, never of its own
  change (a citizen's acknowledgement of its own filing aside); it lists and marks only its own notifications (filtered again by READ when listed; a
  citizen's, through `PortalService`, by the requests it is still the requester of), and
  a mail says the kind of notice, the case's reference, title and link, never a content; the
  failed mails are shown to `goeland:admin` only.
- subscriptions (GLD-111): a person subscribes, lists, changes and ends only its own, and an
  administrator cannot subscribe anyone else (« each for themselves »); following a case needs
  READ on it; every event is checked like the notifications above, the list of one's
  subscriptions leaves out a case no longer readable, and a digest mail re-checks READ when it is
  sent, skipping a case whose access was withdrawn while it waited.

Every new subject gets its creator's FULL_CONTROL and its owning unit's MANAGE
(`core.InsertRecordMetadataTx`), except that what a citizen deposits or files on the portal gives
the citizen no grant (`NoCreatorGrant`, GLD-086, GLD-101: only the responsible unit manages it); a document deposited from a case copies the case's grants and
confidentiality once (`rights.CopyGrantsTx`), and attaching an existing document copies nothing.
New RPCs must add their check, and their class in `rpcMatrix` (GLD-107).

**Access log (GLD-033, GLD-089):** the detail read of a subject goes through
`rights.Authorizer.AuditedRead` (not `Caller`): whatever the confidentiality, it writes an
`access_audit_event` (READ, GRANTED or DENIED) before answering and fails the read when it cannot.
A case's timeline is logged the same way, a letter produced on a case logs a READ of the case and of
each actor and unit it takes values from, and of every readable thing of the case once it holds a
field of the things (GLD-119), the governed download records DOWNLOAD with the version
served (`rights.RequireAuditedTx` / `rights.RecordGrantedAccessTx`), a case export EXPORT (GLD-029),
and `Authorizer.Require` records a change refused in the adapter (need above READ) as
WRITE_DENIED. A repeated access within `rights.AccessLogWindow` (15 min; exports excepted) is
recorded once; refusals inside a domain transaction roll back with it and are not logged. Lists,
searches and secondary reads are not logged; READ_SENSITIVE is the former action, kept in the
history. `ListAccessAuditEvents` (`GET /api/access-audit-events`) needs `goeland:admin` for the
whole log, or READ on its `subject_id` (the « Consultations » card of every detail page, open to
every reader as in the legacy Goéland), and shows a label only for a readable subject. A new
primary read of a subject uses `AuditedRead`.

**Filtering (GLD-049):** a search or list returns only what the caller may read, inside the SQL
query so pagination and totals stay exact: the adapter resolves `rights.Viewer` (user id plus its
groups, units and their ancestors) with `Authorizer.Reader` / `ViewerOf`, the filter carries it,
and the query adds `rights.ReadableSQL(idExpr, rmAlias)` with `viewer.AddTo(args)` (a zero Viewer
sees only non-confidential subjects, `confidentiality_level` below `rights.ConfidentialLevel`). Relationship lists drop edges whose other end is unreadable; the label
of another subject shown inside an answer (a cited document, an org unit's ancestors and children)
is blanked or left out through `rights.Authorizer.Unreadable` (GLD-070). A
timeline entry's visibility needs READ (participants), CONTRIBUTE (internal) or MANAGE
(restricted) on the case, except for its author, to read or to write. Document bytes are
downloaded through `GET /api/documents/{id}/content[?versionId=]` (READ on the document) or, converted, `GET /api/documents/{id}/pdf` (same check), and the
automatic reuse of identical content only picks a document the caller may read. New lists must
apply the predicate.

**Default access per case type (GLD-050):** `case_type.default_confidentiality_level` is a minimum
for new cases and `case_type_default_grant` a template (users, groups, units, `CREATOR_UNITS`)
copied once by `rights.ApplyDefaultGrantsTx` in the case creation transaction (highest level kept
per grantee; archived groups and dissolved units skipped); `SetCaseTypeDefaultGrants` replaces a
template and logs it in `reference_change`. Existing cases never follow a template change.

**Strict JSON (GLD-050, GLD-065):** request bodies with an unknown field answer 400 on both surfaces
(REST routes with path parameters too: the strict REST codec reports its errors as INVALID_ARGUMENT): every
module adds `rpckit.StrictJSONOption()` to its Connect handler options and every transcoder is built
with `vanguard.WithCodec(rpckit.NewStrictJSONCodec)` (the bundle in `internal/app/server.go` too). Keep both when
adding a module; the SPA must send only fields of the request message.

**Application roles (GLD-047):** administrators are decided in Goéland, never by the token.
`core.RecordingVerifier` strips `goeland:admin` from what the token says and adds it back for a
holder of the ADMIN role (`app_role` / `app_user_role`, cached 30 s, forgotten at once on a change
made through the core service). `GOELAND_BOOTSTRAP_ADMINS` lists user ids granted ADMIN on their
next request (`system:bootstrap`); the last administrator cannot be revoked. Grants and
revocations need a reason and are audited on the user's USER subject (`USER_ROLE_GRANTED` /
`USER_ROLE_REVOKED`); a revocation keeps the row as history. The same mechanism gives
`goeland:records` to a holder of RECORDS_MANAGER (GLD-032, `core.roleScopes`) and
`goeland:templates` to a holder of TEMPLATE_MANAGER (GLD-119: prepares the letter templates, no right
on any case); a token claiming either is ignored. `goeland:admin` satisfies every scope check, so administrators pass records and
templates checks too.

**Reference data administration (GLD-040):** each domain administers its catalogue with
`Create*` / `Update*` RPCs that require `goeland:admin` (case types, relationship types,
organization categories, document types…); the letter templates, logged there too, need
`goeland:templates` (GLD-119). Codes are immutable, entries are never deleted
(deactivate them), and every change is logged in `reference_change` (catalogues are not
subjects, so not in `audit_event`) through `core.MutateReference` in the same transaction.

**Internal users (GLD-025):** `internal/app/server.go` wraps the verifier in `core.RecordingVerifier`, so
every verified caller is recorded in `app_user` (a USER subject; created on first sight,
`USER_PROFILE_UPDATED` on change, otherwise at most one `last_seen_at` write per 15 min;
best effort, never fails authentication). Governance/audit keep storing the operator id;
the SPA resolves ids to names through `BatchGetUsers` (`stores/users.ts`, `UserLabel.vue`)
and reads the caller, its effective scopes, roles and admin flag from `GetCurrentUser` (`GET /api/me`).
An administrator may pre-register an employee before their first sign-in (`RegisterUser`, GLD-093:
the directory's numeric id, `first_seen_at` NULL until the first sign-in completes the user, migration
`0043`) and manages a user's units, groups and roles on `/admin/users/:id`; the identity itself stays
the directory's (the next sign-in overwrites the name and e-mail).

## Scopes

Scopes: `goeland:read` (read RPCs), `goeland:write` (mutations). Every employee has both; roles given in Goéland
add `goeland:admin`, `goeland:records` (retention) and `goeland:templates` (letter templates);
`goeland:portal` is the citizen's, alone (above). Env vars are
`GOELAND_*`; DB vars are `DB_*` / `DATABASE_URL`.
