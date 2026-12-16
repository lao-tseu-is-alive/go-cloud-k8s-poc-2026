---
name: doc-drift-audit
description: Audit whether the written intent still matches the code — atlas lines, GoDoc and Protobuf comments, the level-2 docs and AGENTS.md claims — for the files changed since the last release tag (default), a path, or the whole repository. Reports each drift with its evidence and a proposed fix; changes nothing without the user's approval. Use when asked to check documentation drift, comment accuracy, atlas accuracy, or before a release.
---

# Documentation drift audit

The mechanical gates (`make docs-check`) prove that every file has an atlas line, every exported
identifier a comment and every link a target. They cannot prove that what those texts *say* is
still true. This skill reads the intent and the code side by side and reports where they disagree.
It is a review aid, not a gate: it can be wrong, so every finding carries its evidence and is
verified before it is reported.

## 1. Scope

Pick the files to audit from the user's request:

- **default — since the last release:** `git describe --tags --abbrev=0` gives the tag;
  `git diff --name-only <tag>..HEAD` plus the uncommitted and untracked files
  (`git status --porcelain`). This is where drift is born and is the cheap, routine mode.
- **a path** (`internal/retention`, `docs/SECURITY_MODEL.md`, ...): every file under it.
- **all:** the whole inventory (`git ls-files --cached --others --exclude-standard`). Expensive:
  say so, give the file count and confirm before starting.

Leave out what has no intent of its own: generated files (`gen/`, `api/openapi/`, `src/api/gen/`),
lock files, binary assets, `CHANGELOG.md` and `docs/ROADMAP_ARCHIVE.md` (history, true when
written), and the specifications in `requirements/goeland_poc_domain_model_agent*.md` (immutable
intent, never rewritten).

## 2. What to compare

For every file in scope:

1. **Atlas line** (`docs/atlas.md`, `grep -F '`<path>`'`): does the description still say what
   the file is responsible for, and is its authority (authoritative source, generated artifact,
   test, example, wrapper) right? A description naming a function, a GLD task, a route or a
   behavior the file no longer has is a drift.
2. **Go comments** (package comment, every exported identifier, and private helpers whose comment
   states an invariant): check each factual claim against the body — nullability and the column a
   field maps to, units and bounds, defaults, returned sentinel errors, locking (`FOR UPDATE`,
   `FOR SHARE`, advisory locks), transaction scope, audit events written, required access level or
   scope, idempotence, streaming versus buffering. A comment that only restates the name is not a
   drift (the GoDoc gate covers presence, not depth); a claim the code contradicts is.
3. **Protobuf comments** (`proto/goeland/v1/*.proto`): the required scope and access level, the
   error codes, idempotence and audit promised by an RPC or field comment, against its adapter
   (`internal/<domain>/connect_server.go`) and service; the `buf.validate` rules against what the
   comment says is accepted.
4. **Claims about the file elsewhere:** `grep -rn` its path, its exported names and its GLD task in
   `AGENTS.md`, `README.md`, `README.fr.md` and `docs/*.md` (not the archive); each sentence must
   still hold. Level-0 READMEs make product claims: check that the page they link still backs them.
5. **For a documentation file in scope:** take its factual claims (defaults, routes, rules, counts,
   file and function names) and check each one against the code it describes.

Only report what can be shown. "Could be clearer" is not a drift; "says X, the code does Y" is.

## 3. How to run it

- Up to about 15 files: do it yourself, reading each file and its references.
- More: split the scope by area (`internal/core`, the other domains, `cmd/goeland-server`, the
  frontend, `docs/` and the root files, scripts and CI) and give each area to one agent in
  parallel. Brief each agent with this section 2, its file list, and the finding format below;
  ask for evidence with file and line for both sides, and for nothing it could not verify.
- Ask each agent to list separately what it saw drift **outside** its files: report those apart,
  as "seen out of scope", rather than dropping them.
- **Merge duplicates:** neighbouring areas often report the same sentence (a page describing a
  file of another area); keep one finding, citing every place it occurs.
- **Verify every finding** before reporting it: open both sides again and confirm the
  contradiction; drop it if the text can be read as true. When agents found it, verify with a
  fresh read rather than trusting their summary.

## 4. Report

One list, most misleading first (a wrong security or data claim before a stale file name):

```text
<file>:<line> — <what the text says>
  code: <file>:<line> — <what the code does>
  fix: <proposed wording, or the code to fix if the intent is right and the code drifted>
```

Then a short summary: files audited, findings by kind (atlas, Go comment, proto, docs), and what
was left out of scope. Say plainly when nothing drifted.

A pass is a sample, not a proof: on its first use (GLD-110) a second pass by fresh agents, on the
same scope after the fixes, found 25 more drifts, two of them bugs. Never present one pass as
"everything verified"; before a release, run a second pass with fresh agents that do not see the
first findings, and say how many passes ran.

## 5. After the report

Apply nothing until the user chooses which findings to fix. Then edit the sources (never generated
files; a proto comment change needs `make generate`), keep each fix in the same change as its file,
and run `make docs-check` (and `make lint` after a proto change). When the intent is right and the
code is wrong, it is a bug: report it as such instead of rewording the comment to match.
