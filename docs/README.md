# Documentation index

Level 1 of the documentation. The [README](../README.md) ([français](../README.fr.md)) is the short
first read; each subject below has a short summary and a link to its detailed page (level 2). The
rules for contributors and coding agents are in [`AGENTS.md`](../AGENTS.md), and the
[documentation contract](DOCUMENTATION.md) says how these pages are kept true.

## Understanding the product

- **[Features](FEATURES.md)**: what the web interface offers, domain by domain: cases with their
  timeline, tasks and circulations, documents, actors, things on a map, the dashboard, the global
  search, retention, the citizen portal and the AI assistant.
- **[Domains](DOMAINS.md)**: what each domain owns and the rules it keeps (a closed case is frozen,
  a validated timeline entry never changes, roles are typed relationships), and how lists, searches
  and relationship panels work.
- **[Retention and disposition](RETENTION.md)**: how long a closed case is kept, who approves its
  transfer to the archives or its destruction, and what is kept as proof.
- **[Demo](DEMO.md)** and **[demo script](DEMO_SCRIPT.md)**: the synthetic municipality, its users
  and stories, its three languages, and how to work in it with an AI agent.

## Trust: security and audit

- **[Security model](SECURITY_MODEL.md)**: authentication modes, the rights model (grants per
  subject, groups, units, roles, confidentiality), the access log of every read, and the filter
  that keeps unreadable records out of every list.
- **[Production readiness](PRODUCTION_READINESS.md)**: what a deployment needs (database roles,
  TLS, secrets, storage, probes) and the known limits of the POC.

## Building and running

- **[Architecture](ARCHITECTURE.md)**: the building blocks (proto-first API, modules, migrations,
  PostGIS), the core data model, the transactional outbox, the agent endpoint, metrics and traces.
- **[API](API.md)**: every RPC served as REST/JSON and as Connect/gRPC, the routes, and curl
  examples.
- **[Frontend](FRONTEND.md)**: the embedded Vue 3 + Vuetify 4 interface, its API layer and the
  metadata-first upload.
- **[Development](DEVELOPMENT.md)**: setup, running locally (dev, SSO, Kubernetes), migrations,
  make targets, tests and CI, helper scripts.
- **[Legacy data import](IMPORT_MAPPING.md)**: the one-shot import of the legacy Goéland data into
  a local database, its mapping rules and runbook.

## Plans, state and history

- **[Roadmap](ROADMAP.md)**: the work ahead, in order, with the state of every open `GLD-NNN`
  task; the closed tasks and the release history are in its [archive](ROADMAP_ARCHIVE.md).
- **[Implementation status](../requirements/IMPLEMENTATION_STATUS.md)**: what is built against the
  specification, the decided enhancements and the deviations; the active specification is
  [v2](../requirements/goeland_poc_domain_model_agent_v2.md), the
  [first version](../requirements/goeland_poc_domain_model_agent.md) is kept as history (both are
  intent, not updated as work proceeds).
- **[Changelog](../CHANGELOG.md)**: what each release delivered.
- **[Atlas](atlas.md)**: every file of the repository with its responsibility, one line each; the
  quickest way to find which file owns a behavior (`make atlas-check` keeps it exact).
- **[Documentation contract](DOCUMENTATION.md)**: the rules and automated checks that keep this
  documentation true. It applies to human and agent contributors alike: GoDoc and Protobuf
  contract comments, a file-by-file repository atlas and executable claims, all enforced by
  `make docs-check` inside `make check`, CI and the release gate.
