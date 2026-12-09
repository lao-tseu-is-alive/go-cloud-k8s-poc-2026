# go-cloud-k8s-poc-2026 — Goéland POC

[![Security Rating](https://sonarcloud.io/api/project_badges/measure?project=lao-tseu-is-alive_go-cloud-k8s-poc-2026&metric=security_rating)](https://sonarcloud.io/summary/new_code?id=lao-tseu-is-alive_go-cloud-k8s-poc-2026)
[![Reliability Rating](https://sonarcloud.io/api/project_badges/measure?project=lao-tseu-is-alive_go-cloud-k8s-poc-2026&metric=reliability_rating)](https://sonarcloud.io/summary/new_code?id=lao-tseu-is-alive_go-cloud-k8s-poc-2026)
[![Maintainability Rating](https://sonarcloud.io/api/project_badges/measure?project=lao-tseu-is-alive_go-cloud-k8s-poc-2026&metric=sqale_rating)](https://sonarcloud.io/summary/new_code?id=lao-tseu-is-alive_go-cloud-k8s-poc-2026)
[![Vulnerabilities](https://sonarcloud.io/api/project_badges/measure?project=lao-tseu-is-alive_go-cloud-k8s-poc-2026&metric=vulnerabilities)](https://sonarcloud.io/summary/new_code?id=lao-tseu-is-alive_go-cloud-k8s-poc-2026)
[![cve-trivy-scan](https://github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/actions/workflows/cve-trivy-scan.yml/badge.svg)](https://github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/actions/workflows/cve-trivy-scan.yml)
[![CI](https://github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/actions/workflows/ci.yml/badge.svg)](https://github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/actions/workflows/ci.yml)

Current version: **v0.32.0** — pre-1.0 POC. [Version française](README.fr.md).

Goéland is the case management system of a Swiss municipality: building permits, requests,
complaints and every other matter (« affaire ») the administration follows, with its documents,
the persons and companies involved, the parcels and buildings concerned, and the decisions taken.
This proof of concept rebuilds its core on a clean, durable model:

> a graph of durable business **subjects**, linked by **typed relationships**,
> animated by chronological history, protected by rights, and made trustworthy by
> **auditability**.

It is not a copy of the current application: it shows what a modern core could be, and it is
measured against a written specification ([v2](requirements/goeland_poc_domain_model_agent_v2.md);
what is built against it: [implementation status](requirements/IMPLEMENTATION_STATUS.md)).

## What it does

- **Cases from opening to archiving.** A case has a reference, a status, a timeline of dated
  entries, tasks, circulations for opinions, documents and linked persons, companies and places;
  closing it computes how long it is kept, then a records manager and the owning unit decide its
  transfer to the archives or its destruction ([features](docs/FEATURES.md),
  [retention](docs/RETENTION.md)).
- **Documents kept as evidence.** Each version is kept, its content is identified by its SHA-256
  digest and can be checked again at any time; a final version can no longer change
  ([domains](docs/DOMAINS.md)).
- **Citizens follow their requests.** A citizen portal shows a requester only what an employee
  shared with them, takes their answers and attachments, and lets them file a new request
  ([features](docs/FEATURES.md)).
- **An AI assistant that proposes, never decides.** In the demo, an agent connected through the
  Model Context Protocol drafts timeline entries and proposes tasks or links; a person accepts or
  rejects each proposal, and the trace says who did what ([demo](docs/DEMO.md)).
- **Three languages.** The interface speaks French, German and English, and the demo can be
  generated in each ([demo](docs/DEMO.md#languages)).

## Why it can be trusted

- **Every change is audited, in the same transaction.** Who changed what, when, why, and the
  values before and after; the database itself refuses to rewrite the audit, even for the
  application's own role ([architecture](docs/ARCHITECTURE.md),
  [security model](docs/SECURITY_MODEL.md)).
- **Every consultation is logged.** Opening a record, downloading a file or exporting a case leaves
  an entry, visible on the record's page ([security model](docs/SECURITY_MODEL.md)).
- **Rights per record, checked for every call.** Grants per person, group or unit, confidential
  records and application roles; lists never show what the caller may not read. Each of the 154
  API operations is classified, and a test checks that a reader is refused every change that
  needs more than reading, creating a new record aside (`cmd/goeland-server/authz_matrix_test.go`;
  three cases are tested in `pkg/integration`).
- **Nothing silently lost.** Records are never deleted, only marked; in the interface, two people
  editing the same record never overwrite each other; destruction happens only through an approved retention
  decision and is off unless a deployment enables it ([retention](docs/RETENTION.md)).
- **One quality gate everywhere.** The same `make release-check` runs locally and in CI: tests on a
  real PostgreSQL/PostGIS database, an end-to-end scenario of the specification, a scan of the
  vulnerabilities the code can reach (govulncheck), and the checks that keep this documentation true
  ([development](docs/DEVELOPMENT.md), [documentation quality contract](docs/DOCUMENTATION.md)); every
  published image is scanned by Trivy and never published with a fixable high or critical finding.

## How it is built

Go server with a contract-first API (Protocol Buffers, served as REST/JSON and as gRPC/Connect),
PostgreSQL with PostGIS, and a Vue 3 + Vuetify 4 interface embedded in the same binary, deployed
as one container image or one systemd service beside the database (and, in production, the
authentication service) ([architecture](docs/ARCHITECTURE.md), [API](docs/API.md),
[production readiness](docs/PRODUCTION_READINESS.md)).

## Try it

- **The demo** is a fictional municipality with its employees, cases and citizens, which a server
  can regenerate every night: `scripts/demo_seed.sh -e .env_demo_small_fr`, then
  `scripts/demo_seed.sh -s -e .env_demo_small_fr` ([demo](docs/DEMO.md),
  [what it contains](docs/DEMO_SCRIPT.md)).
- **From source:** `cp .env_sample .env`, then `make run`, and open <http://127.0.0.1:8080/>
  ([development](docs/DEVELOPMENT.md)).

## State and next steps

The POC covers the core, documents, actors, cases, things, timeline, organization units, tasks,
circulations, rights, exports, retention, AI proposals and the citizen portal. Next come the
notifications; a search engine and workflows are planned. The order and the state of every task are in
the [roadmap](docs/ROADMAP.md), the releases in the [changelog](CHANGELOG.md), and the known limits
in [production readiness](docs/PRODUCTION_READINESS.md).

**All the documentation, by subject: [docs/README.md](docs/README.md).**
