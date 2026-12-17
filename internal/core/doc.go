// Package core implements the transversal domain of the Goéland POC: the elements
// common to every business subject.
//
// It owns the canonical identity (SubjectRef), governance (RecordMetadata:
// ownership, confidentiality, non-destructive lifecycle, locking), the append-only
// audit log (AuditEvent), and the typed relationship graph (RelationshipType /
// SubjectRelationship). Sibling domains such as document reuse the exported
// transaction-scoped helpers (InsertSubjectRefTx, InsertRecordMetadataTx,
// InsertAuditEventTx, LinkSubjectsTx, ...) so that an entity and its identity,
// governance and audit trail are created atomically in a single transaction.
//
// Its toolkits are in internal/platform and the evaluation of rights in
// internal/rights (GLD-116, GLD-117). Two things stay here on purpose: the
// internal users and roles (the RecordingVerifier), whose RPCs belong to
// CoreService and which write USER subjects and their audit; and
// EnsureLiveOrgUnitTx, which core's own governance applies (the owning unit of a
// subject, a relationship end) before any domain does.
package core
