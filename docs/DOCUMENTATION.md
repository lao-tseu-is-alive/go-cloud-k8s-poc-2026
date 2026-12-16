# Documentation quality contract

This document is the normative documentation contract for
`go-cloud-k8s-poc-2026` (Goéland POC). It applies equally to human contributors
and coding agents. Its purpose is to keep the repository understandable without
relying on conversational memory and to turn detectable documentation drift
into a build or release failure.

The words **MUST**, **MUST NOT**, **SHOULD** and **MAY** express requirement
levels. Automated checks prove structure, coverage and selected factual links;
review remains responsible for clarity and semantic accuracy.

The model is ported from `go-pdf-forge`; the local conventions it depends on
are listed in [Local conventions](#local-conventions).

## Outcomes

A compliant change leaves a future reader able to answer four questions:

1. What contract does each package, exported Go API and RPC provide?
2. Which file owns each behavior, decision, generated artifact or operation?
3. Which documented operational and security claims are enforced by code?
4. Which controls ran before the change could become a release?

Documentation is part of the implementation. It MUST be updated in the same
change as the behavior, file inventory or release state it describes.

## Sources of truth and responsibilities

| Component | Responsibility | Enforcement |
| --- | --- | --- |
| `docs/DOCUMENTATION.md` | Defines this normative contract. | Durable references from `AGENTS.md` and `README.md`; executable assertions. |
| Go source | Documents package purpose and exported contracts beside the implementation. | `cmd/doccheck --scope go`, exposed as `make godoc-check`. |
| `proto/goeland/v1/*.proto` | Defines the authoritative network contracts (Go, ConnectRPC and OpenAPI are generated from it). | `buf lint`, including the `COMMENTS` category configured in `buf.yaml`. |
| `docs/atlas.md` | Gives every repository file one discoverable responsibility and authority note. | `cmd/doccheck --scope atlas`, exposed as `make atlas-check`. |
| `scripts/check_documentation_claims.sh` | Connects selected stable prose claims to source and automation. | `make docs-assert`. |
| `requirements/goeland_poc_domain_model_agent_v2.md` | Active, immutable statement of intent (spec v2); cited, never rewritten to match reality. The v1 file stays as history. | Review; reconciliations recorded in `IMPLEMENTATION_STATUS.md` §3g. |
| `requirements/IMPLEMENTATION_STATUS.md` | Living state against the spec: what is built, decided enhancements (🚀), deviations and known gaps. | Review; updated at the end of each slice. |
| `docs/ROADMAP.md` | Owns implementation order, scope and the state of the open `GLD-NNN` tasks. | `scripts/check_roadmap.sh` and the release-traceability guard. |
| `docs/ROADMAP_ARCHIVE.md` | Keeps the closed tasks (done or dropped) and the release history, under their roadmap sections. | `scripts/check_roadmap.sh` (closed tasks only, IDs unique with the roadmap) and the release-traceability guard. |
| `CHANGELOG.md` | Records what a released version actually delivered. | Version, changelog and bidirectional task traceability guards. |
| `Makefile` | Composes local documentation, quality and release gates. | `make docs-check`, `make check`, `make release-check`. |
| `.github/workflows/*.yml` | Runs the same repository-owned gates in CI and during publication. | `ci.yml` runs `make release-check`; no separate reduced CI policy. |
| `AGENTS.md` | Makes this contract mandatory for any coding agent entering the repository; keeps the rules, commands and conventions, and points to the subject page to read before a change. | Repository instruction loading plus executable reference assertions. |
| `README.md`, `README.fr.md` | Level 0: the short first read for colleagues and decision makers, in English and in French, each linking the other and the index. | Executable assertions (version, links between them and to the index). |
| `docs/README.md` | Level 1: the index of the documentation by subject, a short summary and a link per page. | `cmd/doccheck --scope links`, exposed as `make links-check`. |

No summary in another file supersedes this document. Short references SHOULD
point here instead of copying rules that could later diverge.

The roadmap owns *order and task state*; `IMPLEMENTATION_STATUS.md` owns *how
the built system relates to the spec*. A fact belongs to exactly one of them.
Untracked scratch notes MUST NOT be the only record of planned work: anything
worth doing later is a roadmap task.

## Documentation hierarchy

The documentation reads in three levels, so that a first read stays short without losing any
detail (GLD-109):

1. **Level 0, `README.md` and its French twin `README.fr.md`:** what the product does and why it
   can be trusted, for colleagues and decision makers, in a product tone; every claim links the
   page that substantiates it. They MUST stay short (about a page) and agree with each other.
2. **Level 1, [`docs/README.md`](README.md):** one entry per subject, a summary of a few lines and
   a link. Every Markdown page of `docs/` MUST be linked from it.
3. **Level 2, one page per subject** (`docs/FEATURES.md`, `DOMAINS.md`, `SECURITY_MODEL.md`,
   `ARCHITECTURE.md`, `API.md`, `FRONTEND.md`, `DEVELOPMENT.md`, `DEMO.md`, and the older
   `RETENTION.md`, `PRODUCTION_READINESS.md`, `DEMO_SCRIPT.md`, `IMPORT_MAPPING.md`): the detail,
   each fact in one place.

`AGENTS.md` sits beside them: it keeps the rules a change must respect, the commands and the
conventions, and its table « Where the detail lives » names the page to read before touching each
area. A detail moves from level 0 or from `AGENTS.md` to the level-2 page of its subject; it is
never dropped. Detailed pages and level-1 summaries are written in English; only level 0 is also
in French.

Every relative link of a Markdown file MUST lead to a repository file or directory, and to an
existing heading when it names an anchor; `cmd/doccheck --scope links` checks it, together with
the index rule above.

## Go source contract

### Package documentation

Every non-generated Go package MUST contain at least one package comment:

- a library package comment begins with `Package <package-name> `;
- a `main` package comment begins with `Command ` or `Package main `.

The comment explains the package boundary and responsibility, not its
directory name. The domain packages keep it in `doc.go`; a smaller package MAY
put it in its natural main file.

```go
// Package core implements the transversal Goéland primitives: subject
// identity, governance metadata, typed relationships and the audit trail.
package core
```

### Exported API documentation

Every exported type, function, constant and variable MUST have a GoDoc comment
whose first word is its exact identifier. Exported methods on exported receiver
types follow the same rule. Every named exported struct field MUST have a field
or trailing comment beginning with its exact field name.

```go
// Document is the GED entity row; its identity and governance live in the
// core subject_ref and record_metadata rows sharing its ID.
type Document struct {
	// FileSizeBytes is the stored blob size in bytes; nil until bytes exist.
	FileSizeBytes *int64 `db:"file_size_bytes"`
}
```

A useful contract comment states the facts callers need that the Go type
system cannot express. Depending on the API, that includes:

- units, bounds, default values and whether deadlines are inclusive;
- nullability (pointer fields), the column or enum values a field maps to, and
  whether Postgres computes it (e.g. a `GENERATED ALWAYS` column);
- ownership, secret handling and authorization boundaries (operator vs domain
  actor, required scope);
- transaction scope, audit side effects, idempotence and partial failure;
- concurrency safety, ordering, locking and retry semantics;
- resource lifecycle, cancellation and cleanup responsibilities;
- sentinel errors and meaningful failure conditions;
- whether data is streamed or may be retained in memory.

Comments MUST NOT merely restate the declaration. Private helpers SHOULD be
commented when they carry a non-obvious invariant, security decision or
algorithmic constraint. Otherwise, clear naming and small functions are
preferred.

Source comments are written in English to match Go identifiers, Go tooling and
the public API. Domain identifiers keep their established names.

### Mechanical scope and review scope

`cmd/doccheck` examines every non-ignored `.go` file known to Git, including
new untracked files. It mechanically excludes `_test.go` files and files that
Go identifies as generated (`gen/`). It also excludes exported-looking methods
on private receiver types because those methods are not a public package API.
Git-ignored trees such as `node_modules/` are outside the inventory.

These exclusions only remove a mechanical GoDoc requirement. Tests MUST remain
readable, generated files MUST identify their generator, and complex private
behavior still requires human review. Generated files MUST be changed through
their authoritative source and generator, never by hand.

## Protobuf contract

`proto/goeland/v1/*.proto` is authoritative. `gen/goeland/v1/` (Go and
ConnectRPC) and `api/openapi/goeland.swagger.yaml` are derived artifacts and
MUST NOT be edited manually.

`buf.yaml` enables `STANDARD` and `COMMENTS`. Services, RPCs, messages, enums,
enum values, oneofs and fields therefore require comments. Those comments MUST
describe relevant units, optionality, required scope, audit and idempotence
semantics, ownership and error conditions; they also become the OpenAPI
descriptions. Every RPC also carries a `google.api.http` annotation so it has a
REST binding. Regenerate with `make generate` after a contract change and
commit the source plus generated result together.

## Frontend contract

The embedded SPA (`cmd/goeland-server/goeland-front`) is a first-class part of
the repository:

- every non-ignored frontend file has an atlas entry; `dist/` and
  `node_modules/` are git-ignored build outputs;
- `src/api/types.ts` is hand-maintained against the proto contract and MUST be
  updated in the same change as any RPC the SPA uses;
- `src/api/typesContract.ts` checks those types at compile time against the
  proto3-JSON types generated into `src/api/gen/` (never edited by hand,
  reproduced by `make generated-check`); every export of `types.ts` is either
  checked there or listed in `UNCHECKED_TYPES` with its reason;
- `make front-check` (frozen install, `vue-tsc` type-check, ESLint, Vitest unit
  tests, build) is part of `make check`.

## Repository atlas contract

[`atlas.md`](atlas.md) is a controlled, file-by-file index. It MUST contain
exactly one entry for every tracked or new non-ignored repository file,
including documentation, migrations, generated bindings, frontend sources and
automation.

The canonical inventory is the NUL-delimited result of:

```bash
git ls-files -z --cached --others --exclude-standard
```

Each entry uses this machine-readable form and a canonical path relative to the
repository root:

```text
- `path/from/repository/root` — One-line responsibility and authority note.
```

Descriptions SHOULD distinguish an authoritative input from a generated
artifact, test, example or operational wrapper. `doccheck` compares paths in
both directions and rejects missing, stale, duplicated or non-canonical
entries. It also requires the `Tracked version: **vX.Y.Z**.` banner to match
the `Version` constant in `internal/version/version.go`.

When a file is added, add its atlas entry in the same change. When a file is
removed, remove its entry. When a file is renamed, update its path and review
its description rather than treating the operation as a blind text rename.

## Executable documentation claims

Some prose is load-bearing: a stale default, security boundary or release rule
could mislead an operator even when compilation succeeds.
`scripts/check_documentation_claims.sh` uses explicit literal assertions to
link selected claims across their authoritative implementation, agent
instructions and operator-facing documentation. It reports every failing
claim, not only the first.

Add or update an assertion when all of these conditions hold:

- the fact is stable and operationally or security relevant;
- two or more repository surfaces must agree;
- silent drift would be worse than an explicit maintenance failure;
- a deterministic assertion can identify the expected source text.

An assertion may also forbid a literal that once described a removed contract
(an endpoint, a limitation that no longer holds), or derive its expected text
from the repository itself (the latest migration), so the documents that quote
it fail as soon as it changes.

Literal assertions are intentionally simple and visible. They SHOULD NOT cover
every sentence, and MUST NOT replace unit, integration or security tests. If a
refactor intentionally changes asserted text (including a `gofmt` realignment),
update the implementation, prose and assertion together after verifying that
the underlying contract still holds.

## Roadmap, changelog and version traceability

Documentation quality also covers the claim that work has shipped:

- `docs/ROADMAP.md` is authoritative for `GLD-NNN` task IDs, scope, order and
  status; it keeps the open tasks, and a closed one moves with its text to
  `docs/ROADMAP_ARCHIVE.md`, at the latest in the release commit that marks it
  `[x]`; IDs are unique across the two pages, which the traceability rules
  below read together;
- a completed `GLD-*` task MUST appear in a dated, versioned changelog section;
- a task named by a released changelog section MUST be marked complete in the
  roadmap;
- the `Version` constant in `internal/version/version.go`, the README
  `Current version:` banner, the roadmap and atlas `Tracked version:` banners
  and the release changelog section MUST agree for a release.

`Version` is a Go constant, not a variable, so `-ldflags -X` cannot make a
binary report a version different from the audited source; only `Revision` and
`BuildStamp` are injected at build time. The `Unreleased` changelog section may
describe ongoing work but does not prove that a task was delivered.

## Control chain

The repository deliberately composes one set of controls rather than defining
different local, CI and release standards:

```text
make docs-check
  ├─ make godoc-check  -> cmd/doccheck --scope go
  ├─ make atlas-check  -> cmd/doccheck --scope atlas
  ├─ make links-check  -> cmd/doccheck --scope links
  └─ make docs-assert  -> scripts/check_documentation_claims.sh

make check
  ├─ make front-check  (frozen bun install, type-check, lint, Vitest, build dist/)
  ├─ make fmt-check    (gofmt, buf format)
  ├─ make lint         (go vet, staticcheck, buf lint incl. COMMENTS)
  ├─ make cognitive-check     (gocognit, cognitive complexity <= 15)
  ├─ make build-inputs-check  (images by digest, actions by SHA, Go builder >= go.mod)
  ├─ make test         (race detector, coverage)
  ├─ make docs-check
  └─ git diff --check

make release-check
  ├─ make check
  ├─ make vuln-check                  (govulncheck, reachable vulnerabilities)
  ├─ make generated-check             (gen/, api/openapi/ = a fresh buf generate)
  ├─ make api-breaking-check          (buf breaking against the previous release tag)
  ├─ make version-check               (README banner = Version)
  ├─ make changelog-check             (one dated section for Version)
  ├─ make scripts-check               (bash -n + checker self-tests)
  ├─ make roadmap-check               (banner, next action, unique GLD-NNN, open/closed placement)
  ├─ make release-traceability-check  (done tasks <-> dated changelog, both ways)
  └─ binary build + `goeland-server --version` reports Version

make release  -> scripts/02_tag_new_release_github.sh: CONFIRM_RELEASE=vX.Y.Z,
                 clean main, tag absent locally and on origin, make release-check,
                 annotated tag, atomic push of main + tag

GitHub CI (ci.yml)                 -> make release-check on every push to main and every PR
GitHub release / docker-publish    -> check_release_tag.sh (tag = v + Version), then
                                      make release-check, then build, wait_for_ci.sh (CI
                                      passed on the same commit), then publish
```

A contributor or agent MUST NOT bypass a failing documentation gate. Fix the
authoritative source, its documentation or the checker as appropriate. A
checker change requires tests demonstrating both the accepted and rejected
behavior.

## Semantic review of the written intent

The gates above prove presence and structure: an atlas line per file, a comment per exported
identifier, a target per link, selected literal claims. They cannot prove that what a description
or a comment *says* is still true. The `doc-drift-audit` skill
(`.claude/skills/doc-drift-audit/SKILL.md`, GLD-110) is the review aid for that: on demand, for the
files changed since the last release tag (default), a path or the whole repository, it compares
the atlas lines, Go and Protobuf comments, the level-2 pages and `AGENTS.md` with the code, and
reports each contradiction with its evidence on both sides. It changes nothing without approval,
and it is not a gate: an LLM review can be wrong, so its findings are verified before they are
fixed. Run it before a release; when it finds that the code, not the text, is wrong, the finding is
a bug to fix in the code.

## Change workflow

Before considering a change complete, apply every relevant row:

| Change | Required documentation work |
| --- | --- |
| Add or change a Go package/API | Update package and API contract comments; run `make godoc-check`. |
| Change a Protobuf API | Update `.proto` comments and the HTTP annotation, regenerate, update `src/api/types.ts` if the SPA uses it, run `make lint`. |
| Add, remove or rename any non-ignored file | Synchronize `docs/atlas.md`; run `make atlas-check`. |
| Add a documentation page or move a section | Put the detail on the level-2 page of its subject, link a new `docs/` page from `docs/README.md`, keep both READMEs in step; run `make links-check`. |
| Change a stable default or security/operational promise | Update all owning surfaces and the executable claim when appropriate. |
| Finish a slice | Update `requirements/IMPLEMENTATION_STATUS.md` (a few lines). |
| Start, complete, reorder or rescope a roadmap task | Update `docs/ROADMAP.md` in the same change. |
| Prepare a release | Run the `doc-drift-audit` skill on the changes since the last tag and fix what it confirms; bump `Version`, the README/roadmap/atlas banners and the dated changelog section, mark released tasks `[x]` and move them to `docs/ROADMAP_ARCHIVE.md`, run `make release-check`, commit, then `CONFIRM_RELEASE=vX.Y.Z make release`. |

For any documentation-sensitive change, the minimum local command is:

```bash
make docs-check
```

Before normal handoff, run `make check`. Before a release commit, run
`make release-check`; `make release` reruns it on the clean `main` before
tagging and pushing.

## Definition of done

Documentation work is complete only when:

- public contracts describe caller-relevant semantics and invariants;
- authoritative and generated files are clearly distinguished;
- the atlas matches the complete non-ignored file inventory;
- stable cross-file claims agree and have assertions where warranted;
- roadmap, changelog, status and version claims are honest for the current
  lifecycle;
- `make docs-check` and the broader gate appropriate to the change pass;
- the review confirms meaning and clarity beyond mechanical coverage.

## Local conventions

`cmd/doccheck` is a parameterized copy of the `go-pdf-forge` checker. This
repository uses its defaults:

| Convention | Value | `doccheck` flag |
| --- | --- | --- |
| Version source | `internal/version/version.go` | `--version-file` |
| Version constant | `Version` (a `const`) | `--version-name` |
| Atlas path | `docs/atlas.md` | `--atlas` |
| Atlas banner | `Tracked version: **vX.Y.Z**.` | `--banner-prefix` |
| Documentation index | `docs/README.md` | `--index` |
| Roadmap task IDs | `GLD-NNN` | (roadmap scripts) |
| Document language | English (level 0 also in French) | — |

Changing a convention MUST change the checker, its tests and this document
together. If a third repository adopts the checker, extract it into a shared
module used via a `go.mod` `tool` directive instead of copying it again.
